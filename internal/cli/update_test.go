package cli

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/lesismal/wd2law/internal/store"
)

func (h *harness) commitAll(msg string) {
	h.t.Helper()
	h.git("add", "-A")
	h.git("commit", "-qm", msg)
}

// TestUpdateProject: a stale rules block is reported offline, previewed,
// updated, left alone when it has uncommitted changes, and the agent installs
// are refreshed.
func TestUpdateProject(t *testing.T) {
	h := newHarness(t)
	h.run("2026-12-01T09:00", "init", "--lang", "en", "--agents", "claude")
	h.run("2026-12-01T09:00", "install", "--agent", "claude")
	claude := filepath.Join(h.root, "CLAUDE.md")
	current, _ := os.ReadFile(claude)
	old := strings.Replace(string(current), "Start or resume work with `wd2law`.", "Start or resume work with `wd2law context`.", 1)
	if old == string(current) {
		t.Fatal("rules block text changed: update this test")
	}
	os.WriteFile(claude, []byte(old), 0o644)
	skill := filepath.Join(h.root, ".home", ".claude", "skills", "wd2law", "SKILL.md")
	os.WriteFile(skill, []byte("old skill\n"), 0o644)
	h.commitAll("old version")

	if ctx := h.run("2026-12-01T09:01", "context"); !strings.Contains(ctx, "this project needs `wd2law update` (rules-block)") {
		t.Fatalf("context has no update notice: %s", ctx)
	}
	if out := h.run("2026-12-01T09:01", "update", "--no-self", "--dry-run"); !strings.Contains(out, "· rules-block  CLAUDE.md") || !strings.Contains(out, "claude: 1 outdated") {
		t.Fatalf("dry run: %s", out)
	}
	if b, _ := os.ReadFile(claude); string(b) != old {
		t.Fatal("dry run wrote CLAUDE.md")
	}

	out := h.run("2026-12-01T09:02", "update", "--no-self")
	if !strings.Contains(out, "+ rules-block  CLAUDE.md") || !strings.Contains(out, "claude: 1 written") || !strings.Contains(out, `wd2law save "wd2law update"`) {
		t.Fatalf("update: %s", out)
	}
	if b, _ := os.ReadFile(claude); string(b) != string(current) {
		t.Fatalf("CLAUDE.md not updated:\n%s", b)
	}
	if b, _ := os.ReadFile(skill); string(b) == "old skill\n" {
		t.Fatal("skill not reinstalled")
	}
	if ctx := h.run("2026-12-01T09:02", "context"); strings.Contains(ctx, "wd2law update") {
		t.Fatalf("notice after update: %s", ctx)
	}
	h.commitAll("wd2law update")
	if out := h.run("2026-12-01T09:03", "update", "--no-self"); !strings.Contains(out, "✓ up to date") {
		t.Fatalf("second update: %s", out)
	}

	// someone is editing CLAUDE.md: update leaves it alone
	os.WriteFile(claude, []byte(old+"\nmy notes\n"), 0o644)
	var res updateOut
	if err := json.Unmarshal([]byte(h.run("2026-12-01T09:04", "update", "--no-self", "--json")), &res); err != nil {
		t.Fatal(err)
	}
	if len(res.Projects) != 1 || len(res.Projects[0].Skipped) != 1 || !strings.Contains(res.Projects[0].Skipped[0].Reason, "CLAUDE.md has uncommitted changes") {
		t.Fatalf("dirty file: %+v", res.Projects)
	}
	if b, _ := os.ReadFile(claude); !strings.Contains(string(b), "my notes") || !strings.Contains(string(b), "`wd2law context`") {
		t.Fatal("update overwrote uncommitted changes")
	}
	// doctor reports the same thing and --fix repairs it (it does not check git)
	if msg := h.fail("2026-12-01T09:05", "doctor"); !strings.Contains(msg, "problem") {
		t.Fatal(msg)
	}
	runMain(h.root, "doctor", "--fix") // exits non-zero: it reports what it fixed
	if len(staleRules(h.store())) != 0 {
		t.Fatal("doctor --fix left the block stale")
	}

	// outside a project: installs only, with a hint
	var o, e bytes.Buffer
	if code := Main([]string{"update", "--no-self", "-C", t.TempDir()}, &o, &e); code != 0 || !strings.Contains(o.String(), "--all") {
		t.Fatalf("outside a project: %d %s %s", code, o.String(), e.String())
	}
	// --all walks the registered projects
	if out := h.run("2026-12-01T09:06", "update", "--no-self", "--all", "--dry-run"); !strings.Contains(out, tildePath(h.root)) {
		t.Fatalf("--all: %s", out)
	}
	h.fail("2026-12-01T09:06", "update", "--no-self", "--self-only")
	h.fail("2026-12-01T09:06", "update", "--version", "latest")
}

// TestUpdateSchemaMigration simulates a release that changes the data format.
func TestUpdateSchemaMigration(t *testing.T) {
	h := newHarness(t)
	h.run("2026-12-01T09:00", "init", "--lang", "en", "--agents", "claude")
	h.run("2026-12-01T09:01", "ms", "add", "Core")
	h.commitAll("v1 data")

	store.SchemaVersion = 2
	migrations[2] = upStep{ID: "schema-2",
		Need:  func(s *store.Store) []string { return []string{".wd2law/v2.txt"} },
		Apply: func(s *store.Store) error { return store.WriteFile(s.Path("v2.txt"), []byte("migrated\n")) }}
	defer func() { store.SchemaVersion = 1; delete(migrations, 2) }()

	// reading works, writing waits for the migration
	if out := h.run("2026-12-01T09:02", "status"); !strings.Contains(out, "Core") {
		t.Fatalf("status on old data: %s", out)
	}
	if msg := h.fail("2026-12-01T09:02", "task", "add", "M0", "x"); !strings.Contains(msg, "run `wd2law update`") {
		t.Fatalf("write on old data: %s", msg)
	}
	if ctx := h.run("2026-12-01T09:02", "context"); !strings.Contains(ctx, "schema-2") {
		t.Fatalf("notice: %s", ctx)
	}

	// uncommitted project.yaml blocks the migration
	os.WriteFile(filepath.Join(h.root, ".wd2law", "project.yaml"), append(mustRead(t, filepath.Join(h.root, ".wd2law", "project.yaml")), "\n"...), 0o644)
	if out := h.run("2026-12-01T09:03", "update", "--no-self"); !strings.Contains(out, "= skipped schema-2: .wd2law/project.yaml has uncommitted changes") {
		t.Fatalf("dirty migration: %s", out)
	}
	h.git("checkout", "--", ".wd2law/project.yaml")

	if out := h.run("2026-12-01T09:04", "update", "--no-self"); !strings.Contains(out, "+ schema-2  .wd2law/v2.txt, .wd2law/project.yaml") {
		t.Fatalf("migration: %s", out)
	}
	if s := h.store(); s.Project.SchemaVersion != 2 {
		t.Fatalf("schema %d", s.Project.SchemaVersion)
	}
	h.run("2026-12-01T09:05", "task", "add", "M0", "x")

	// a teammate still on the old wd2law is told to update
	store.SchemaVersion = 1
	if msg := h.fail("2026-12-01T09:06", "status"); !strings.Contains(msg, "newer than this wd2law") || !strings.Contains(msg, "wd2law update") {
		t.Fatalf("old binary: %s", msg)
	}
}

func mustRead(t *testing.T, p string) []byte {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// fakeRelease serves releases/latest and one release whose wd2law is a shell script.
func fakeRelease(t *testing.T, ver, script string, badSum bool) *httptest.Server {
	t.Helper()
	name := fmt.Sprintf("wd2law_%s_%s_%s", ver, runtime.GOOS, runtime.GOARCH)
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	tw.WriteHeader(&tar.Header{Name: name + "/", Typeflag: tar.TypeDir, Mode: 0o755})
	tw.WriteHeader(&tar.Header{Name: name + "/wd2law", Mode: 0o755, Size: int64(len(script))})
	tw.Write([]byte(script))
	tw.Close()
	gz.Close()
	sum := sha256.Sum256(buf.Bytes())
	if badSum {
		sum[0] ^= 0xff
	}
	sums := hex.EncodeToString(sum[:]) + "  " + name + ".tar.gz\n"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/latest":
			http.Redirect(w, r, "/tag/v"+ver, http.StatusFound)
		case "/download/v" + ver + "/SHA256SUMS":
			w.Write([]byte(sums))
		case "/download/v" + ver + "/" + name + ".tar.gz":
			w.Write(buf.Bytes())
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	t.Setenv("WD2LAW_RELEASES", srv.URL)
	return srv
}

// fakeSelf points update at a stand-in for the running binary.
func fakeSelf(t *testing.T, source string) string {
	t.Helper()
	exe := filepath.Join(t.TempDir(), "wd2law")
	if err := os.WriteFile(exe, []byte("#!/bin/sh\necho old\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	oldExe, oldSrc := selfExe, installSource
	selfExe = func() (string, error) { return exe, nil }
	installSource = func() string { return source }
	t.Cleanup(func() { selfExe, installSource = oldExe, oldSrc })
	return exe
}

func runMain(dir string, args ...string) (int, string, string) {
	var o, e bytes.Buffer
	code := Main(append(args, "-C", dir), &o, &e)
	return code, o.String(), e.String()
}

func TestUpdateSelf(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses shell scripts as stand-in binaries")
	}
	h := newHarness(t)
	h.run("2026-12-01T09:00", "init", "--lang", "en", "--agents", "claude")
	newBin := "#!/bin/sh\necho \"new $*\"\n"

	// release archive: downloaded, checked, swapped in, and handed the rest of the work
	exe := fakeSelf(t, "release")
	fakeRelease(t, "1.2.0", newBin, false)
	code, out, errs := runMain(h.root, "update", "--dry-run")
	if code != 0 || !strings.Contains(out, "→ 1.2.0 available (release)") || string(mustRead(t, exe)) == newBin {
		t.Fatalf("dry run: %d %s %s", code, out, errs)
	}
	code, out, errs = runMain(h.root, "update", "--all")
	if code != 0 || string(mustRead(t, exe)) != newBin {
		t.Fatalf("release update: %d %s %s", code, out, errs)
	}
	if !strings.Contains(out, "new update --no-self --from "+Version+" --method release -C "+h.root+" --latest 1.2.0 --all") {
		t.Fatalf("new binary not handed over to: %s", out)
	}

	// a checksum mismatch replaces nothing
	exe = fakeSelf(t, "release")
	fakeRelease(t, "1.2.0", newBin, true)
	if code, _, errs = runMain(h.root, "update"); code == 0 || !strings.Contains(errs, "checksum") || string(mustRead(t, exe)) == newBin {
		t.Fatalf("bad checksum: %d %s", code, errs)
	}

	// versions without `update` cannot be the target
	if code, _, errs = runMain(h.root, "update", "--version", "v1.1.2"); code == 0 || !strings.Contains(errs, "oldest version update can move to") {
		t.Fatalf("downgrade below update: %d %s", code, errs)
	}

	// a source build is not replaced; installs and projects are still updated
	exe = fakeSelf(t, "source")
	fakeRelease(t, "1.2.0", newBin, false)
	if code, out, errs = runMain(h.root, "update"); code != 0 || !strings.Contains(out, "built from source") || string(mustRead(t, exe)) == newBin || !strings.Contains(out, "✓ up to date") {
		t.Fatalf("source build: %d %s %s", code, out, errs)
	}

	// go install builds are rebuilt with go install, into the same folder
	exe = fakeSelf(t, "go")
	bin := t.TempDir()
	goScript := "#!/bin/sh\necho \"$@\" > \"$GOBIN/go-args\"\nprintf '#!/bin/sh\\necho \"new $*\"\\n' > \"$GOBIN/wd2law\"\nchmod +x \"$GOBIN/wd2law\"\n"
	os.WriteFile(filepath.Join(bin, "go"), []byte(goScript), 0o755)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	if code, out, errs = runMain(h.root, "update", "--self-only"); code != 0 || !strings.Contains(out, "new update --no-self") || !strings.Contains(out, "--self-only") {
		t.Fatalf("go install update: %d %s %s", code, out, errs)
	}
	if args := string(mustRead(t, filepath.Join(filepath.Dir(exe), "go-args"))); !strings.Contains(args, "install github.com/lesismal/wd2law/cmd/wd2law@v1.2.0") {
		t.Fatalf("go args: %s", args)
	}

	// a folder that cannot be written fails before anything is downloaded
	if os.Geteuid() != 0 {
		exe = fakeSelf(t, "release")
		dir := filepath.Dir(exe)
		os.Chmod(dir, 0o555)
		defer os.Chmod(dir, 0o755)
		if code, _, errs = runMain(h.root, "update"); code == 0 || !strings.Contains(errs, "cannot write to") {
			t.Fatalf("read-only folder: %d %s", code, errs)
		}
	}
}

func TestSemver(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want int
	}{{"1.2.0", "v1.10.0", -1}, {"v2.0.0", "1.9.9", 1}, {"1.2.3", "v1.2.3", 0}, {"0.1.0-dev", "1.0.0", -1}, {"1.1.3-0.20261207163909-9decf512e586+dirty", "1.1.2", 1}, {"1.1.2", "1.1.2+dirty", 0}} {
		if got := cmpVer(c.a, c.b); got != c.want {
			t.Errorf("cmpVer(%q, %q) = %d", c.a, c.b, got)
		}
	}
}
