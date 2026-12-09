package cli

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"time"

	"github.com/lesismal/wd2law/internal/install"
	"github.com/lesismal/wd2law/internal/rules"
	"github.com/lesismal/wd2law/internal/store"
)

func init() {
	reg("update", "[--dry-run] [--version vX.Y.Z] [--self-only | --no-self] [--all] [--json]   upgrade wd2law, refresh agent installs, then update this project's data and rules (--all: every registered project)", cmdUpdate)
}

const (
	modulePath = "github.com/lesismal/wd2law"
	// firstUpdate is the first release that has `wd2law update`: a downgrade
	// below it could not finish the remaining steps.
	firstUpdate = "1.2.0"
)

// Seams for tests.
var (
	releaseBase = func() string {
		if v := os.Getenv("WD2LAW_RELEASES"); v != "" {
			return strings.TrimRight(v, "/")
		}
		return "https://" + modulePath + "/releases"
	}
	selfExe = func() (string, error) {
		p, err := os.Executable()
		if err != nil {
			return "", err
		}
		return filepath.EvalSymlinks(p)
	}
	installSource = detectSource
)

// detectSource tells how this binary was built: "release" (a release archive,
// version set by -ldflags), "go" (go install module@version) or "source"
// (built from a checkout: not replaced by update).
func detectSource() string {
	if versionFromLdflags {
		return "release"
	}
	bi, ok := debug.ReadBuildInfo()
	if !ok || !strings.HasPrefix(bi.Main.Version, "v") {
		return "source"
	}
	for _, s := range bi.Settings {
		if strings.HasPrefix(s.Key, "vcs.") {
			return "source" // stamped from a local checkout
		}
	}
	return "go"
}

// semver parses "v1.2.3" or "1.2.3".
func semver(v string) ([3]int, bool) {
	var x [3]int
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return x, false
	}
	for i, p := range parts {
		n := 0
		if p == "" {
			return x, false
		}
		for _, c := range p {
			if c < '0' || c > '9' {
				return x, false
			}
			n = n*10 + int(c-'0')
		}
		x[i] = n
	}
	return x, true
}

// cmpVer compares two versions by their X.Y.Z core, so a build ahead of a
// release (1.1.3-0.2026…+dirty, 0.1.0-dev) compares by the release it leads
// to; unparsable versions sort first.
func cmpVer(a, b string) int {
	core := func(v string) string {
		if i := strings.IndexAny(v, "-+"); i >= 0 {
			return v[:i]
		}
		return v
	}
	x, okx := semver(core(a))
	y, oky := semver(core(b))
	switch {
	case !okx && !oky:
		return 0
	case !okx:
		return -1
	case !oky:
		return 1
	}
	for i := range x {
		if x[i] != y[i] {
			if x[i] < y[i] {
				return -1
			}
			return 1
		}
	}
	return 0
}

var httpClient = &http.Client{Timeout: 60 * time.Second}

// latestRelease asks GitHub which release is marked Latest (the redirect of
// releases/latest; no token, no API), falling back to git's tag list.
func latestRelease() (string, error) {
	c := &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := c.Get(releaseBase() + "/latest")
	if err == nil {
		resp.Body.Close()
		loc := resp.Header.Get("Location")
		if i := strings.LastIndex(loc, "/tag/"); i >= 0 {
			if v := loc[i+len("/tag/"):]; func() bool { _, ok := semver(v); return ok }() {
				return strings.TrimPrefix(v, "v"), nil
			}
		}
		err = fmt.Errorf("%s/latest: %s", releaseBase(), resp.Status)
	}
	if os.Getenv("WD2LAW_RELEASES") == "" {
		out, gerr := exec.Command("git", "ls-remote", "--tags", "--refs", "https://"+modulePath, "v*").Output()
		if gerr == nil {
			best := ""
			for _, line := range strings.Split(string(out), "\n") {
				_, ref, ok := strings.Cut(line, "refs/tags/")
				if _, valid := semver(ref); ok && valid && cmpVer(ref, best) > 0 {
					best = ref
				}
			}
			if best != "" {
				return strings.TrimPrefix(best, "v"), nil
			}
		}
	}
	return "", fmt.Errorf("cannot find the latest release: %v", err)
}

func fetch(url string) ([]byte, error) {
	resp, err := httpClient.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", url, resp.Status)
	}
	return io.ReadAll(resp.Body)
}

// checkWritable fails early when the binary's folder cannot be written.
func checkWritable(dir string) error {
	f, err := os.CreateTemp(dir, ".wd2law-check-*")
	if err != nil {
		return fmt.Errorf("cannot write to %s (%v): reinstall with install.sh, or run update with permission to write there", dir, err)
	}
	f.Close()
	return os.Remove(f.Name())
}

// fromRelease downloads the release archive for this platform, checks it
// against SHA256SUMS and returns the wd2law binary inside it.
func fromRelease(ver string) ([]byte, error) {
	name := fmt.Sprintf("wd2law_%s_%s_%s", ver, runtime.GOOS, runtime.GOARCH)
	archive := name + ".tar.gz"
	exe := "wd2law"
	if runtime.GOOS == "windows" {
		archive, exe = name+".zip", "wd2law.exe"
	}
	base := releaseBase() + "/download/v" + ver + "/"
	sums, err := fetch(base + "SHA256SUMS")
	if err != nil {
		return nil, err
	}
	want := ""
	for _, line := range strings.Split(string(sums), "\n") {
		if f := strings.Fields(line); len(f) == 2 && strings.TrimPrefix(f[1], "*") == archive {
			want = f[0]
		}
	}
	if want == "" {
		return nil, fmt.Errorf("release v%s has no build for %s/%s", ver, runtime.GOOS, runtime.GOARCH)
	}
	data, err := fetch(base + archive)
	if err != nil {
		return nil, err
	}
	if sum := sha256.Sum256(data); hex.EncodeToString(sum[:]) != want {
		return nil, fmt.Errorf("%s: checksum does not match SHA256SUMS; nothing replaced", archive)
	}
	member := name + "/" + exe
	if strings.HasSuffix(archive, ".zip") {
		zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			return nil, err
		}
		for _, f := range zr.File {
			if f.Name == member {
				rc, err := f.Open()
				if err != nil {
					return nil, err
				}
				defer rc.Close()
				return io.ReadAll(rc)
			}
		}
		return nil, fmt.Errorf("%s has no %s", archive, member)
	}
	gz, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err != nil {
			return nil, fmt.Errorf("%s has no %s", archive, member)
		}
		if h.Name == member {
			return io.ReadAll(tr)
		}
	}
}

// replaceExe swaps the binary at exe for b: written next to it, then renamed
// over it. Windows cannot replace a running program, so the old one is moved
// aside to exe.old and removed by the next update.
func replaceExe(exe string, b []byte) error {
	f, err := os.CreateTemp(filepath.Dir(exe), ".wd2law-new-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	if _, err := f.Write(b); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	f.Close()
	if err := os.Chmod(tmp, 0o755); err != nil {
		os.Remove(tmp)
		return err
	}
	if runtime.GOOS == "windows" {
		_ = os.Remove(exe + ".old")
		if err := os.Rename(exe, exe+".old"); err != nil {
			os.Remove(tmp)
			return err
		}
	}
	if err := os.Rename(tmp, exe); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// goInstall rebuilds the binary the way it was installed, into its own folder.
func goInstall(exe, ver string) error {
	cmd := exec.Command("go", "install", modulePath+"/cmd/wd2law@v"+ver)
	cmd.Env = append(os.Environ(), "GOBIN="+filepath.Dir(exe))
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("go install %s@v%s: %v\n%s", modulePath+"/cmd/wd2law", ver, err, strings.TrimSpace(string(out)))
	}
	return nil
}

// --- project steps ---------------------------------------------------------

// upStep is one thing update does to a project. A migration (in migrations,
// keyed by the schema version it produces) changes the data format and is run
// in order; a repair brings files wd2law generates up to this version.
type upStep struct {
	ID    string
	Need  func(s *store.Store) []string // repo-relative files it would change; empty: nothing to do
	Apply func(s *store.Store) error
}

// migrations[v] turns schema v-1 into v. There are none yet: schema 1 is the
// format of every release since v1.0.0.
var migrations = map[int]upStep{}

var repairs = []upStep{
	{ID: "rules-block", Need: staleRules, Apply: func(s *store.Store) error { _, err := syncRules(s); return err }},
}

// staleRules lists the agent rules files whose wd2law block is missing or out of date.
func staleRules(s *store.Store) []string {
	block := rules.Begin + "\n" + strings.TrimSpace(rulesBlock(s)) + "\n" + rules.End
	var out []string
	for _, f := range rulesFiles(s.Project.Agents) {
		b, _ := os.ReadFile(filepath.Join(s.Root, f))
		if !strings.Contains(string(b), block) {
			out = append(out, f)
		}
	}
	return out
}

type pendingStep struct {
	upStep
	Files   []string
	Migrate int // target schema version; 0 for a repair
}

// pendingSteps lists what update would do to s, migrations first.
func pendingSteps(s *store.Store) []pendingStep {
	var out []pendingStep
	for v := s.Project.SchemaVersion + 1; v <= store.SchemaVersion; v++ {
		m, ok := migrations[v]
		if !ok {
			continue
		}
		files := append(m.Need(s), filepath.ToSlash(filepath.Join(store.DirName, "project.yaml")))
		out = append(out, pendingStep{m, files, v})
	}
	for _, r := range repairs {
		if files := r.Need(s); len(files) > 0 {
			out = append(out, pendingStep{r, files, 0})
		}
	}
	return out
}

// updateNotice is the local, offline reminder for bare wd2law and the session-start hook.
func updateNotice(e *Env, s *store.Store) string {
	steps := pendingSteps(s)
	if len(steps) == 0 {
		return ""
	}
	ids := make([]string, len(steps))
	for i, p := range steps {
		ids[i] = p.ID
	}
	return fmt.Sprintf("⚠ %s (%s)\n", e.t("this project needs `wd2law update`", "这个项目需要运行 `wd2law update`"), strings.Join(ids, ", "))
}

// dirtyFiles returns the files among files with uncommitted changes.
func dirtyFiles(root string, files []string) []string {
	out, err := exec.Command("git", append([]string{"-C", root, "status", "--porcelain", "--"}, files...)...).Output()
	if err != nil {
		return nil // not a git repository: nothing to protect
	}
	var dirty []string
	for _, line := range strings.Split(strings.TrimRight(string(out), "\n"), "\n") {
		if len(line) > 3 {
			dirty = append(dirty, strings.Trim(line[3:], `"`))
		}
	}
	return dirty
}

// --- command ---------------------------------------------------------------

type stepOut struct {
	Step  string   `json:"step"`
	Files []string `json:"files"`
}

type skipOut struct {
	Step   string `json:"step"`
	Reason string `json:"reason"`
}

type projOut struct {
	Name    string    `json:"name"`
	Path    string    `json:"path"`
	Schema  int       `json:"schema"`
	Applied []stepOut `json:"applied"`
	Pending []stepOut `json:"pending"`
	Skipped []skipOut `json:"skipped"`
	Error   string    `json:"error,omitempty"`
}

type installOut struct {
	Install string `json:"install"`
	Written int    `json:"written"`
	Stale   int    `json:"stale,omitempty"` // --dry-run: files that would be rewritten
	Error   string `json:"error,omitempty"`
}

type updateOut struct {
	From     string       `json:"from"`
	To       string       `json:"to"`
	Latest   string       `json:"latest,omitempty"`
	Method   string       `json:"method"`
	Replaced bool         `json:"replaced"`
	Installs []installOut `json:"installs"`
	Projects []projOut    `json:"projects"`
	Note     string       `json:"note,omitempty"`
}

func cmdUpdate(e *Env) error {
	a := e.Args
	if a.Bool("self-only") && a.Bool("no-self") {
		return badUsage("--self-only and --no-self cannot be combined")
	}
	if v := a.Str("version"); v != "" {
		if _, ok := semver(v); !ok {
			return badUsage("--version wants vX.Y.Z, got %q", v)
		}
	}
	dry := a.Bool("dry-run")
	res := &updateOut{From: Version, To: Version, Method: installSource(), Installs: []installOut{}, Projects: []projOut{}}
	if v := a.Str("from"); v != "" { // set by the old binary that handed over to this one
		res.From, res.Replaced, res.Method = v, true, a.Str("method")
		res.Latest = a.Str("latest")
	}
	if exe, err := selfExe(); err == nil {
		_ = os.Remove(exe + ".old") // left by a Windows update
	}

	if !a.Bool("no-self") {
		target := strings.TrimPrefix(a.Str("version"), "v")
		if target == "" {
			latest, err := latestRelease()
			if err != nil {
				if !dry {
					return fmt.Errorf("%v (run with --no-self to update installs and projects only)", err)
				}
				res.Note = err.Error()
			}
			res.Latest, target = latest, latest
		}
		// without --version, update only moves forward
		if target != "" && cmpVer(target, Version) != 0 && (a.Str("version") != "" || cmpVer(target, Version) > 0) {
			res.To = target
			if !dry {
				done, err := upgradeSelf(e, res, target)
				if err != nil || done {
					return err
				}
			}
		}
	}

	res.Installs = updateInstalls(dry)
	var failed int
	if !a.Bool("self-only") {
		var roots []string
		if a.Bool("all") {
			for _, r := range store.Registry() {
				roots = append(roots, r.Root)
			}
		} else if root, err := store.Find(e.Dir); err == nil {
			roots = append(roots, root)
		} else if res.Note == "" {
			res.Note = "not inside a wd2law project: projects not updated (--all updates every registered project)"
		}
		for _, root := range roots {
			p := updateProject(root, dry)
			if p.Error != "" {
				failed++
			}
			res.Projects = append(res.Projects, p)
		}
	}
	if a.Bool("json") {
		if err := e.jsonOut(res); err != nil {
			return err
		}
	} else {
		printUpdate(e, res, dry)
	}
	if failed > 0 {
		return fmt.Errorf("%d project(s) failed", failed)
	}
	return nil
}

// upgradeSelf replaces the binary and hands the rest of the work to the new
// one (it knows this version's migrations; the running one does not). done
// reports that the new binary finished the update.
func upgradeSelf(e *Env, res *updateOut, target string) (done bool, err error) {
	if cmpVer(target, firstUpdate) < 0 {
		return false, fmt.Errorf("v%s has no `wd2law update`; the oldest version update can move to is v%s (install older versions with install.sh)", target, firstUpdate)
	}
	exe, err := selfExe()
	if err != nil {
		return false, err
	}
	switch res.Method {
	case "source":
		res.Note = fmt.Sprintf("v%s is available, but this wd2law was built from source: update the checkout and rebuild", target)
		res.To = Version
		return false, nil
	case "go":
		if err := checkWritable(filepath.Dir(exe)); err != nil {
			return false, err
		}
		fmt.Fprintf(e.Err, "installing wd2law v%s with go install\n", target)
		if err := goInstall(exe, target); err != nil {
			return false, err
		}
	default:
		if err := checkWritable(filepath.Dir(exe)); err != nil {
			return false, err
		}
		fmt.Fprintf(e.Err, "downloading wd2law v%s\n", target)
		b, err := fromRelease(target)
		if err != nil {
			return false, err
		}
		if err := replaceExe(exe, b); err != nil {
			return false, err
		}
	}
	args := []string{"update", "--no-self", "--from", Version, "--method", res.Method, "-C", e.Dir}
	if res.Latest != "" {
		args = append(args, "--latest", res.Latest)
	}
	for _, f := range []string{"all", "self-only", "json"} {
		if e.Args.Bool(f) {
			args = append(args, "--"+f)
		}
	}
	cmd := exec.Command(exe, args...)
	cmd.Stdout, cmd.Stderr = e.Out, e.Err
	if err := cmd.Run(); err != nil {
		var x *exec.ExitError
		if errors.As(err, &x) {
			return true, fmt.Errorf("the new wd2law did not finish the update (exit %d)", x.ExitCode())
		}
		return true, err
	}
	return true, nil
}

// updateInstalls reinstalls every recorded agent install with this binary's files.
func updateInstalls(preview bool) []installOut {
	stale := map[string]int{}
	if preview {
		for _, p := range install.Check() {
			k, _, _ := strings.Cut(p, ":")
			stale[k]++
		}
	}
	out := []installOut{}
	for _, k := range install.Installed() {
		name, scope, _ := strings.Cut(k, "@")
		ad, ok := install.Find(name)
		if !ok {
			continue
		}
		root := ""
		if scope != "global" {
			root = scope
			if _, err := os.Stat(root); err != nil {
				continue // the project is gone
			}
		}
		o := installOut{Install: k}
		if preview {
			o.Stale = stale[k]
		} else if r, err := install.Install(ad, root, false); err != nil {
			o.Error = err.Error()
		} else {
			o.Written = len(r.Written)
		}
		out = append(out, o)
	}
	return out
}

// updateProject runs the pending steps of one project; with preview it only lists them.
func updateProject(root string, preview bool) projOut {
	p := projOut{Name: filepath.Base(root), Path: root, Applied: []stepOut{}, Pending: []stepOut{}, Skipped: []skipOut{}}
	s, err := store.OpenRoot(root, store.Identity{})
	if err != nil {
		p.Error = err.Error()
		return p
	}
	p.Name, p.Schema = s.Project.Name, s.Project.SchemaVersion
	migrationBlocked := false
	for _, st := range pendingSteps(s) {
		if st.Migrate > 0 && migrationBlocked {
			p.Skipped = append(p.Skipped, skipOut{st.ID, "an earlier migration was skipped"})
			continue
		}
		if preview {
			p.Pending = append(p.Pending, stepOut{st.ID, st.Files})
			continue
		}
		if dirty := dirtyFiles(root, st.Files); len(dirty) > 0 {
			p.Skipped = append(p.Skipped, skipOut{st.ID, strings.Join(dirty, ", ") + " has uncommitted changes"})
			migrationBlocked = migrationBlocked || st.Migrate > 0
			continue
		}
		if err := st.Apply(s); err != nil {
			p.Error = fmt.Sprintf("%s: %v", st.ID, err)
			return p
		}
		if st.Migrate > 0 {
			s.Project.SchemaVersion = st.Migrate
			if err := s.SaveProject(); err != nil {
				p.Error = fmt.Sprintf("%s: %v", st.ID, err)
				return p
			}
			p.Schema = st.Migrate
		}
		p.Applied = append(p.Applied, stepOut{st.ID, st.Files})
	}
	return p
}

func printUpdate(e *Env, r *updateOut, preview bool) {
	switch {
	case r.Replaced:
		e.printf("wd2law %s → %s (%s)\n", r.From, Version, r.Method)
	case r.To != r.From && preview:
		e.printf("wd2law %s → %s available (%s)\n", r.From, r.To, r.Method)
	case r.Latest != "" && cmpVer(r.Latest, r.From) == 0:
		e.printf("wd2law %s (latest)\n", r.From)
	case r.Latest != "" && cmpVer(r.Latest, r.From) < 0:
		e.printf("wd2law %s (newer than the latest release, %s)\n", r.From, r.Latest)
	default:
		e.printf("wd2law %s\n", r.From)
	}
	if r.Note != "" {
		e.printf("note: %s\n", r.Note)
	}
	if len(r.Installs) > 0 {
		var parts []string
		for _, i := range r.Installs {
			name := strings.Replace(i.Install, "@global", "", 1)
			switch {
			case i.Error != "":
				parts = append(parts, name+": "+i.Error)
			case preview && i.Stale > 0:
				parts = append(parts, fmt.Sprintf("%s: %d outdated", name, i.Stale))
			case preview:
				parts = append(parts, name+": up to date")
			default:
				parts = append(parts, fmt.Sprintf("%s: %d written", name, i.Written))
			}
		}
		e.printf("installs: %s\n", strings.Join(parts, " · "))
	}
	changed := 0
	for _, p := range r.Projects {
		e.printf("%s  %s\n", p.Name, tildePath(p.Path))
		for _, x := range p.Applied {
			e.printf("  + %s  %s\n", x.Step, strings.Join(x.Files, ", "))
		}
		for _, x := range p.Pending {
			e.printf("  · %s  %s\n", x.Step, strings.Join(x.Files, ", "))
		}
		for _, x := range p.Skipped {
			e.printf("  = skipped %s: %s\n", x.Step, x.Reason)
		}
		if p.Error != "" {
			e.printf("  ✗ %s\n", p.Error)
		}
		if len(p.Applied)+len(p.Pending)+len(p.Skipped) == 0 && p.Error == "" {
			e.printf("  ✓ up to date\n")
		}
		if len(p.Applied) > 0 {
			changed++
		}
	}
	if changed > 0 {
		e.printf("done. commit the changes in each project: wd2law save \"wd2law update\"\n")
	}
}

// tildePath shortens a path under the home directory to ~/….
func tildePath(p string) string {
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		if rel, err := filepath.Rel(home, p); err == nil && !strings.HasPrefix(rel, "..") {
			return filepath.ToSlash(filepath.Join("~", rel))
		}
	}
	return p
}

// writes reports whether a command may change project data; on data in an
// older schema those commands wait for `wd2law update`.
func writes(e *Env) bool {
	switch e.cmd {
	case "context", "status", "log", "projects", "doctor", "update", "rules", "install", "uninstall":
		return false
	case "workspace":
		switch e.pos(0) {
		case "list", "ls", "show":
			return false
		}
		return true
	case "hook":
		return e.pos(0) != "session-start"
	}
	return true
}
