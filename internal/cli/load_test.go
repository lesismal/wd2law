package cli

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// fakeCodex is an in-memory Codex app server.
type fakeCodex struct{ roots map[string]string } // path -> name

func (f *fakeCodex) call(method string, params, result any) error {
	switch method {
	case "project/list":
		type root struct {
			Path string `json:"path"`
		}
		type proj struct {
			Name  string `json:"name"`
			Roots []root `json:"roots"`
		}
		var page struct {
			Data []proj `json:"data"`
		}
		for p, n := range f.roots {
			page.Data = append(page.Data, proj{n, []root{{p}}})
		}
		b, _ := json.Marshal(page)
		return json.Unmarshal(b, result)
	case "project/create":
		p := params.(map[string]any)
		if !strings.HasPrefix(p["idempotencyKey"].(string), "wd2law:") {
			return errors.New("no idempotency key")
		}
		b, _ := json.Marshal(p["roots"])
		var roots []struct{ Path string }
		json.Unmarshal(b, &roots)
		f.roots[roots[0].Path] = p["name"].(string)
		return nil
	}
	return errors.New("unexpected " + method)
}

func (f *fakeCodex) close() {}

func TestLoad(t *testing.T) {
	h := newHarness(t)
	home := filepath.Join(h.root, ".home")
	t.Setenv("APPDATA", filepath.Join(home, "AppData"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	h.run("2026-12-01T09:00", "init", "--lang", "en", "--name", "alpha")
	root := h.store().Root

	// Claude: the signed-in account already has another environment; another account has nothing
	claude := claudeAppDir()
	os.MkdirAll(claude, 0o755)
	os.WriteFile(filepath.Join(claude, "config.json"), []byte(`{"lastKnownAccountUuid":"acct-1","other":1}`), 0o644)
	os.WriteFile(filepath.Join(claude, "ccd-session-presets.json"), []byte(`{"byAccount":{
		"acct-1":{"presets":[{"id":"x","name":"old","createdAt":1791999109022,"lastUsedAt":1792913095317,
			"target":{"kind":"local","cwd":"/somewhere/old"},"settings":{"modelId":"m1","effort":"high"}}],"seededFromDraft":true},
		"acct-2":{"presets":[]}}}`), 0o644)
	// DeepSeek Harness: the default workspace only
	dsh := filepath.Join(home, ".dsh", "storages", "workspace.json")
	os.MkdirAll(filepath.Dir(dsh), 0o755)
	os.WriteFile(dsh, []byte(`{"unit":{"name":"workspace","version":2},"global":{"initialized":true,"workspaceIds":["w0"]},
		"tables":{"workspaces":{"w0":{"path":"/default","title":"default","sessionIds":["s1"]}}}}`), 0o644)
	codex := &fakeCodex{roots: map[string]string{}}
	saved := openCodex
	openCodex = func() (codexConn, string, error) { return codex, "fake", nil }
	savedT3 := lookT3
	lookT3 = func(string) (string, error) { return "", errors.New("not installed") }
	defer func() { openCodex = saved; lookT3 = savedT3 }()

	// --dry-run changes nothing
	out := h.run("2026-12-01T09:01", "load", "--dry-run")
	if strings.Count(out, "would add 1") != 3 || len(codex.roots) != 0 {
		t.Fatalf("dry run: %s", out)
	}
	if b, _ := os.ReadFile(dsh); strings.Contains(string(b), "alpha") {
		t.Fatal("dry run wrote workspace.json")
	}

	out = h.run("2026-12-01T09:02", "load")
	if strings.Count(out, "added 1, already there 0") != 3 || !strings.Contains(out, "+ alpha") || !strings.Contains(out, "account acct-1") {
		t.Fatalf("load: %s", out)
	}
	// Claude: added to the signed-in account only, with the last-used settings; the rest kept
	var presets struct {
		ByAccount map[string]struct {
			Presets []struct {
				ID, Name string
				Target   struct{ Kind, Cwd string }
				Settings map[string]any
				Created  int64 `json:"createdAt"`
			}
			SeededFromDraft bool
		}
	}
	b, _ := os.ReadFile(filepath.Join(claude, "ccd-session-presets.json"))
	if err := json.Unmarshal(b, &presets); err != nil {
		t.Fatal(err)
	}
	a1 := presets.ByAccount["acct-1"]
	if len(a1.Presets) != 2 || !a1.SeededFromDraft || len(presets.ByAccount["acct-2"].Presets) != 0 {
		t.Fatalf("claude presets: %s", b)
	}
	if p := a1.Presets[1]; p.Name != "alpha" || p.Target.Kind != "local" || p.Target.Cwd != root || p.Settings["modelId"] != "m1" || len(p.ID) != 36 || p.Created == 0 {
		t.Fatalf("new preset: %+v", p)
	}
	if !strings.Contains(string(b), "1791999109022") {
		t.Fatalf("timestamps rewritten: %s", b)
	}
	// DeepSeek Harness: a workspace and its id
	var ws struct {
		Global struct{ WorkspaceIds []string }
		Tables struct {
			Workspaces map[string]struct{ Path, Title string }
		}
	}
	b, _ = os.ReadFile(dsh)
	json.Unmarshal(b, &ws)
	if len(ws.Global.WorkspaceIds) != 2 || ws.Tables.Workspaces[ws.Global.WorkspaceIds[1]].Path != root ||
		ws.Tables.Workspaces[ws.Global.WorkspaceIds[1]].Title != "alpha" || !strings.Contains(string(b), `"initialized": true`) {
		t.Fatalf("dsh workspaces: %s", b)
	}
	if codex.roots[root] != "alpha" {
		t.Fatalf("codex: %v", codex.roots)
	}

	// a second run adds nothing
	out = h.run("2026-12-01T09:03", "load", "--json")
	var res []loadResult
	if err := json.Unmarshal([]byte(out), &res); err != nil || len(res) != 4 {
		t.Fatalf("json: %s", out)
	}
	for _, r := range res {
		if r.Skipped != "" {
			continue // t3 is not installed in this test
		}
		if len(r.Added) != 0 || r.Present != 1 {
			t.Fatalf("second run: %+v", r)
		}
	}

	// --agent narrows; a switched account gets its own environments
	os.WriteFile(filepath.Join(claude, "config.json"), []byte(`{"lastKnownAccountUuid":"acct-2"}`), 0o644)
	out = h.run("2026-12-01T09:04", "load", "--agent", "claude")
	if !strings.Contains(out, "added 1") || strings.Contains(out, "Codex") || strings.Contains(out, "DeepSeek") {
		t.Fatalf("--agent claude: %s", out)
	}
	if out := h.fail("2026-12-01T09:05", "load", "--agent", "vim"); !strings.Contains(out, "unknown agent") {
		t.Fatalf("bad agent: %s", out)
	}

	// apps that are not installed are skipped, not failed
	os.RemoveAll(claude)
	os.RemoveAll(filepath.Join(home, ".dsh"))
	openCodex = func() (codexConn, string, error) { return nil, "", errSkip("codex not found") }
	out = h.run("2026-12-01T09:06", "load")
	if strings.Count(out, "skipped") != 4 {
		t.Fatalf("not installed: %s", out)
	}
}

// T3 Code is a control plane: wd2law adds the projects with `t3 project add`.
func TestLoadT3(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fake t3 is a shell script")
	}
	h := newHarness(t)
	h.run("2026-12-01T09:00", "init", "--lang", "en", "--name", "alpha")
	dir := t.TempDir()
	calls := filepath.Join(dir, "calls")
	script := filepath.Join(dir, "t3")
	if err := os.WriteFile(script, []byte("#!/bin/sh\necho \"$@\" >> "+calls+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	saved := lookT3
	lookT3 = func(string) (string, error) { return script, nil }
	defer func() { lookT3 = saved }()

	if out := h.run("2026-12-01T09:01", "load", "--agent", "t3", "--dry-run"); !strings.Contains(out, "would add 1") {
		t.Fatalf("dry run: %s", out)
	}
	if b, _ := os.ReadFile(calls); len(b) > 0 {
		t.Fatalf("dry run ran t3: %s", b)
	}
	if out := h.run("2026-12-01T09:02", "load", "--agent", "t3"); !strings.Contains(out, "added 1") {
		t.Fatalf("load: %s", out)
	}
	b, _ := os.ReadFile(calls)
	if !strings.Contains(string(b), "project add "+h.root) {
		t.Fatalf("t3 calls: %s", b)
	}
}
