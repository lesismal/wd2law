package store

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// DirName is the per-project data directory.
const DirName = ".wd2law"

// ErrNotFound means no .wd2law directory was found.
var ErrNotFound = errors.New("no .wd2law found here or in any parent; run `wd2law init` first")

// Store is an opened project.
type Store struct {
	Root    string // repository / project root
	Dir     string // Root/.wd2law
	Project *Project
	Who     Identity
	// Member is set in a team member's checkout: plans and project records are
	// written only by the team's lead, and this checkout's sessions, events and
	// usage go to local/ (git-ignored), from where the lead imports them.
	Member bool

	// depMembers caches the stores of workspace members resolved for
	// cross-repo dependencies, keyed by their root.
	depMembers map[string]*Store
}

// ErrMemberWrite refuses a record write in a team member's checkout.
var ErrMemberWrite = errors.New("this checkout is a team member: plans are written by the team lead (use `wd2law team msg lead \"...\"`)")

// dataDir is where this checkout keeps a kind of shared data: under local/ for a team member.
func (s *Store) dataDir(kind string) string {
	if s.Member {
		return s.Path("local", kind)
	}
	return s.Path(kind)
}

// EventsDir is where this checkout writes events.
func (s *Store) EventsDir() string { return s.dataDir("events") }

// UsageDir is where this checkout writes token usage.
func (s *Store) UsageDir() string { return s.dataDir("usage") }

// Find walks up from start looking for a .wd2law directory.
func Find(start string) (string, error) {
	dir, err := filepath.Abs(start)
	if err != nil {
		return "", err
	}
	for {
		if fi, err := os.Stat(filepath.Join(dir, DirName, "project.yaml")); err == nil && !fi.IsDir() {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", ErrNotFound
		}
		dir = parent
	}
}

// Open opens the project containing start.
func Open(start string, who Identity) (*Store, error) {
	root, err := Find(start)
	if err != nil {
		return nil, err
	}
	return OpenRoot(root, who)
}

// OpenRoot opens the project rooted exactly at root.
func OpenRoot(root string, who Identity) (*Store, error) {
	return openRoot(root, who, true)
}

// openRoot opens a project; setZone is false when another project is already
// being displayed with its own timezone (a workspace member's task states).
func openRoot(root string, who Identity, setZone bool) (*Store, error) {
	s := &Store{Root: root, Dir: filepath.Join(root, DirName)}
	p := &Project{}
	if err := readYAML(filepath.Join(s.Dir, "project.yaml"), p); err != nil {
		return nil, err
	}
	if p.SchemaVersion > SchemaVersion {
		return nil, fmt.Errorf("data schema v%d is newer than this wd2law (v%d): run `wd2law update`", p.SchemaVersion, SchemaVersion)
	}
	loc, err := LoadZone(p.Timezone, p.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("project.yaml timezone: %w", err)
	}
	if setZone {
		SetZone(loc)
	}
	s.Project = p
	s.Who = who
	if team, member := s.TeamCtx(); team != "" && member != "" && member != "lead" {
		s.Member = true
	}
	return s, nil
}

// Path joins elements under .wd2law.
func (s *Store) Path(elem ...string) string {
	return filepath.Join(append([]string{s.Dir}, elem...)...)
}

// SaveProject writes project.yaml (a team member's checkout leaves it to the lead).
func (s *Store) SaveProject() error {
	if s.Member {
		return nil
	}
	return writeYAML(s.Path("project.yaml"), s.Project)
}

func readYAML(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return yaml.Unmarshal(b, v)
}

func writeYAML(path string, v any) error {
	b, err := yaml.Marshal(v)
	if err != nil {
		return err
	}
	return WriteFile(path, b)
}

// WriteFile writes atomically, creating parent directories.
func WriteFile(path string, b []byte) error {
	return WriteFileRaw(path, portableFor(path, b))
}

// WriteFileRaw writes b atomically as is, creating parent directories. Each
// write goes through its own temporary file, so writers in different
// processes never write into one another's.
func WriteFileRaw(path string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	_, err = f.Write(b)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(tmp, 0o644)
	}
	if err == nil {
		// Windows refuses to replace a file another process is reading
		err = retryBusy(func() error { return os.Rename(tmp, path) })
	}
	if err != nil {
		_ = os.Remove(tmp)
	}
	return err
}

// readDoc parses a Markdown file with YAML frontmatter into v and returns the body.
func readDoc(path string, v any) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	body, err := ParseDoc(b, v)
	if err != nil {
		return "", fmt.Errorf("%s: %w", path, err)
	}
	return body, nil
}

// ParseDoc parses frontmatter from b into v and returns the body.
func ParseDoc(b []byte, v any) (string, error) {
	b = bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n"))
	if !bytes.HasPrefix(b, []byte("---\n")) {
		return "", errors.New("missing frontmatter")
	}
	rest := b[4:]
	end := bytes.Index(rest, []byte("\n---\n"))
	var fm, body []byte
	if end < 0 {
		if !bytes.HasSuffix(rest, []byte("\n---")) {
			return "", errors.New("unterminated frontmatter")
		}
		fm = rest[:len(rest)-4]
	} else {
		fm, body = rest[:end], rest[end+5:]
	}
	if err := yaml.Unmarshal(fm, v); err != nil {
		return "", err
	}
	return strings.TrimLeft(string(body), "\n"), nil
}

// WriteDoc writes v as frontmatter followed by body.
func WriteDoc(path string, v any, body string) error { return writeDoc(path, v, body) }

// MarshalYAML marshals v, panicking on impossible errors.
func MarshalYAML(v any) []byte {
	b, err := yaml.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}

func writeDoc(path string, v any, body string) error {
	fm, err := yaml.Marshal(v)
	if err != nil {
		return err
	}
	var buf bytes.Buffer
	buf.WriteString("---\n")
	buf.Write(fm)
	buf.WriteString("---\n")
	if body = strings.TrimSpace(body); body != "" {
		buf.WriteString("\n")
		buf.WriteString(body)
		buf.WriteString("\n")
	}
	return WriteFile(path, buf.Bytes())
}
