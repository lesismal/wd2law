package store

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// WorkspaceFile marks a workspace root inside .wd2law/: a directory whose
// repos are viewed and driven as one. A project has project.yaml instead.
const WorkspaceFile = "workspace.yaml"

// ErrNoWorkspace means no .wd2law/workspace.yaml was found in the parents.
var ErrNoWorkspace = errors.New("no workspace here or in any parent; run `wd2law workspace init` first")

// Workspace is the optional layer above projects. It lives in
// <workspace>/.wd2law/workspace.yaml, is committed with the workspace and is
// read by everyone who checks it out, so it holds no absolute paths.
type Workspace struct {
	SchemaVersion int             `yaml:"schema_version" json:"schema_version"`
	Name          string          `yaml:"name" json:"name"`
	Language      string          `yaml:"language,omitempty" json:"language,omitempty"` // output language, as for a project
	CreatedAt     string          `yaml:"created_at,omitempty" json:"created_at,omitempty"`
	CreatedBy     string          `yaml:"created_by,omitempty" json:"created_by,omitempty"`
	Members       []WorkspaceRepo `yaml:"members,omitempty" json:"members"`
}

// WorkspaceRepo is one member repo: a wd2law project, by its path relative to
// the workspace root (or ~/... for one under the home directory).
type WorkspaceRepo struct {
	Name  string `yaml:"name" json:"name"`
	Path  string `yaml:"path" json:"path"`
	Title string `yaml:"title,omitempty" json:"title,omitempty"`
}

// FindWorkspace walks up from start to the nearest .wd2law/workspace.yaml.
func FindWorkspace(start string) (string, error) {
	dir, err := filepath.Abs(start)
	if err != nil {
		return "", err
	}
	for {
		if fi, err := os.Stat(filepath.Join(dir, DirName, WorkspaceFile)); err == nil && !fi.IsDir() {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", ErrNoWorkspace
		}
		dir = parent
	}
}

// OpenWorkspace loads the workspace at root.
func OpenWorkspace(root string) (*Workspace, error) {
	w := &Workspace{}
	if err := readYAML(filepath.Join(root, DirName, WorkspaceFile), w); err != nil {
		return nil, err
	}
	if w.SchemaVersion > SchemaVersion {
		return nil, fmt.Errorf("workspace schema v%d is newer than this wd2law (v%d): run `wd2law update`", w.SchemaVersion, SchemaVersion)
	}
	return w, nil
}

// Save writes workspace.yaml, keeping paths portable.
func (w *Workspace) Save(root string) error {
	return writeYAML(filepath.Join(root, DirName, WorkspaceFile), w)
}

// Member returns the member with this name, or nil.
func (w *Workspace) Member(name string) *WorkspaceRepo {
	for i := range w.Members {
		if w.Members[i].Name == name {
			return &w.Members[i]
		}
	}
	return nil
}

// Root is a member's project root under this workspace root.
func (w *Workspace) Root(wsRoot string, m *WorkspaceRepo) string {
	p := m.Path
	if strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		return filepath.Join(Home(), filepath.FromSlash(p[2:]))
	}
	if filepath.IsAbs(p) {
		return filepath.Clean(p)
	}
	return filepath.Clean(filepath.Join(wsRoot, filepath.FromSlash(p)))
}

// MemberPath is how a member root is stored: relative to the workspace root.
// Two checkouts that keep the same layout therefore share the file unchanged.
func MemberPath(wsRoot, root string) string {
	rel, err := filepath.Rel(wsRoot, root)
	if err != nil {
		return filepath.ToSlash(root)
	}
	return filepath.ToSlash(rel)
}

// Find member by name or by a path that resolves to its root.
func (w *Workspace) Find(wsRoot, key string) *WorkspaceRepo {
	if m := w.Member(key); m != nil {
		return m
	}
	abs, err := filepath.Abs(key)
	if err != nil {
		return nil
	}
	for i := range w.Members {
		if sameDir(w.Root(wsRoot, &w.Members[i]), abs) {
			return &w.Members[i]
		}
	}
	return nil
}

func sameDir(a, b string) bool {
	ra, err := filepath.EvalSymlinks(a)
	if err != nil {
		ra = a
	}
	rb, err := filepath.EvalSymlinks(b)
	if err != nil {
		rb = b
	}
	return filepath.Clean(ra) == filepath.Clean(rb)
}

// Add adds a member, replacing the entry that has the same name or root.
func (w *Workspace) Add(wsRoot, name, root string) *WorkspaceRepo {
	m := &WorkspaceRepo{Name: name, Path: MemberPath(wsRoot, root)}
	for i := range w.Members {
		if w.Members[i].Name == name || sameDir(w.Root(wsRoot, &w.Members[i]), root) {
			w.Members[i] = *m
			return &w.Members[i]
		}
	}
	w.Members = append(w.Members, *m)
	return &w.Members[len(w.Members)-1]
}

// Remove drops the member with this name or root and returns it.
func (w *Workspace) Remove(wsRoot, key string) *WorkspaceRepo {
	m := w.Find(wsRoot, key)
	if m == nil {
		return nil
	}
	keep := w.Members[:0]
	for i := range w.Members {
		if w.Members[i].Name != m.Name || w.Members[i].Path != m.Path {
			keep = append(keep, w.Members[i])
		}
	}
	w.Members = keep
	return m
}
