package usage

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/klauspost/compress/zstd"
	"github.com/lesismal/wd2law/internal/store"
)

func setup(t *testing.T) (*store.Store, Env) {
	t.Helper()
	root := t.TempDir()
	if r, err := filepath.EvalSymlinks(root); err == nil {
		root = r
	}
	t.Setenv("WD2LAW_NOW", "2026-12-05T12:00:00+08:00")
	// a test run inside DeepSeek Harness itself must not read that session's logs
	t.Setenv("DSH_HOME", "")
	p := &store.Project{SchemaVersion: 1, Name: "x", Type: "cli", Language: "en", CreatedAt: "2026-12-01T00:00:00+08:00",
		Members: []store.Member{{ID: "alice", Name: "Alice", Kind: "human"}},
		Modules: map[string][]string{"api": {"server/**"}}}
	if err := store.WriteFile(filepath.Join(root, ".wd2law", "project.yaml"), store.MarshalYAML(p)); err != nil {
		t.Fatal(err)
	}
	s, err := store.OpenRoot(root, store.Identity{Name: "Alice"})
	if err != nil {
		t.Fatal(err)
	}
	// a wd2law session from 10:00 to 11:00 on this device
	x := &store.Session{Meta: s.NewMeta("S1", "work", store.SessClosed), Tasks: []string{"M1-T02"}, Actor: "agent:claude-code"}
	x.Owner, x.StartedAt, x.FinishedAt = "alice", "2026-12-05T10:00:00+08:00", "2026-12-05T11:00:00+08:00"
	if err := s.SaveSession(x); err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(root, ".home")
	return s, Env{Home: home}
}

func jl(t *testing.T, path string, lines ...any) {
	t.Helper()
	var b strings.Builder
	for _, l := range lines {
		j, _ := json.Marshal(l)
		b.Write(j)
		b.WriteByte('\n')
	}
	if err := store.WriteFile(path, []byte(b.String())); err != nil {
		t.Fatal(err)
	}
}

func claudeAsst(root, ts, id string, out int64, files ...string) map[string]any {
	var content []any
	for _, f := range files {
		content = append(content, map[string]any{"type": "tool_use", "name": "Edit", "input": map[string]any{"file_path": f}})
	}
	if len(content) == 0 {
		content = []any{map[string]any{"type": "text", "text": "secret words never read"}}
	}
	return map[string]any{"type": "assistant", "timestamp": ts, "cwd": root, "sessionId": "cs1", "gitBranch": "main",
		"message": map[string]any{"id": id, "role": "assistant", "model": "claude-x", "content": content,
			"usage": map[string]any{"input_tokens": 10, "output_tokens": out, "cache_read_input_tokens": 1000, "cache_creation_input_tokens": 100}}}
}

func prompt(root string) map[string]any {
	return map[string]any{"type": "user", "cwd": root, "message": map[string]any{"role": "user", "content": "do it"}}
}

func TestSyncClaudeCodex(t *testing.T) {
	s, env := setup(t)
	root := s.Root
	enc := nonAlnum.ReplaceAllString(root, "-")
	cf := filepath.Join(env.Home, ".claude", "projects", enc, "cs1.jsonl")
	jl(t, cf,
		prompt(root),
		claudeAsst(root, "2026-12-05T02:10:00Z", "m1", 50),                                     // 10:10 local, in session; no file but same turn as m2
		claudeAsst(root, "2026-12-05T02:10:00Z", "m1", 60),                                     // streamed repeat of m1: counted once, max output
		claudeAsst(root, "2026-12-05T02:20:00Z", "m2", 40, filepath.Join(root, "server/a.go")), // module api via config
		prompt(root),
		claudeAsst(root, "2026-12-05T03:30:00Z", "m3", 30, filepath.Join(root, "internal/db/x.go"), filepath.Join(root, "README.md")), // 11:30, after session
		map[string]any{"type": "assistant", "timestamp": "2026-12-05T03:31:00Z", "cwd": "/elsewhere", "message": map[string]any{"id": "m4", "model": "claude-x", "usage": map[string]any{"output_tokens": 999}}},
	)
	// Codex rollout, zstd-compressed
	var cx strings.Builder
	for _, l := range []any{
		map[string]any{"timestamp": "2026-12-05T02:30:00Z", "type": "session_meta", "payload": map[string]any{"id": "cx1", "cwd": root}},
		map[string]any{"timestamp": "2026-12-05T02:30:01Z", "type": "turn_context", "payload": map[string]any{"cwd": root, "model": "gpt-x"}},
		map[string]any{"timestamp": "2026-12-05T02:30:02Z", "type": "event_msg", "payload": map[string]any{"type": "task_started"}},
		map[string]any{"timestamp": "2026-12-05T02:30:03Z", "type": "response_item", "payload": map[string]any{"type": "custom_tool_call", "name": "apply_patch",
			"input": "*** Begin Patch\n*** Update File: server/b.go\n@@\n*** End Patch"}},
		map[string]any{"timestamp": "2026-12-05T02:30:04Z", "type": "event_msg", "payload": map[string]any{"type": "token_count", "info": map[string]any{
			"total_token_usage": map[string]any{"total_tokens": 700},
			"last_token_usage":  map[string]any{"input_tokens": 500, "cached_input_tokens": 400, "output_tokens": 200, "reasoning_output_tokens": 50, "total_tokens": 700}}}},
		map[string]any{"timestamp": "2026-12-05T02:30:05Z", "type": "event_msg", "payload": map[string]any{"type": "token_count", "info": map[string]any{
			"total_token_usage": map[string]any{"total_tokens": 700},
			"last_token_usage":  map[string]any{"input_tokens": 500, "cached_input_tokens": 400, "output_tokens": 200, "total_tokens": 700}}}}, // duplicate emission
	} {
		j, _ := json.Marshal(l)
		cx.Write(j)
		cx.WriteByte('\n')
	}
	zp := filepath.Join(env.Home, ".codex", "sessions", "2026", "12", "05", "rollout-x.jsonl.zst")
	os.MkdirAll(filepath.Dir(zp), 0o755)
	zf, _ := os.Create(zp)
	zw, _ := zstd.NewWriter(zf)
	zw.Write([]byte(cx.String()))
	zw.Close()
	zf.Close()
	// another project's Codex session is ignored
	jl(t, filepath.Join(env.Home, ".codex", "sessions", "2026", "12", "05", "rollout-y.jsonl"),
		map[string]any{"type": "session_meta", "payload": map[string]any{"id": "cx2", "cwd": "/other"}})

	st, err := Sync(s, env)
	if err != nil {
		t.Fatal(err)
	}
	if st.Calls["claude-code"] != 3 || st.Calls["codex"] != 1 {
		t.Fatalf("calls %v errors %v", st.Calls, st.Errors)
	}
	recs, _ := Load(s)
	sum := func(dim, key string) Row {
		for _, r := range Group(recs, dim, nil) {
			if r.Key == key {
				return r
			}
		}
		return Row{}
	}
	if tot := Group(recs, "", nil)[0]; tot.Out != 60+40+30+200 || tot.In != 30+100 || tot.CR != 3000+400 || tot.N != 4 {
		t.Fatalf("total %+v", tot)
	}
	// m1+m2 share a turn touching server/ → api; codex patch server/b.go → api
	if api := sum("module", "api"); api.Out != 60+40+200 {
		t.Fatalf("api module %+v", api)
	}
	// m3 split between internal/db and (root)
	if db, rt := sum("module", "internal/db"), sum("module", "(root)"); db.Out != 15 || rt.Out != 15 {
		t.Fatalf("split %+v %+v", db, rt)
	}
	if tk := sum("task", "M1-T02"); tk.Out != 60+40+200 {
		t.Fatalf("task attribution %+v", tk)
	}
	if ms := sum("ms", "M1"); ms.Total == 0 {
		t.Fatal("milestone attribution missing")
	}
	if p := sum("person", "alice"); p.Total != Group(recs, "", nil)[0].Total {
		t.Fatalf("person %+v", p)
	}
	for _, r := range recs {
		b, _ := json.Marshal(r)
		if strings.Contains(string(b), "secret") {
			t.Fatal("content leaked into usage records")
		}
	}

	// idempotent: nothing new on re-sync, even after the file is touched
	os.Chtimes(cf, store.Now(), store.Now())
	if st, _ := Sync(s, env); st.Records != 0 {
		t.Fatalf("resync added %d records", st.Records)
	}
	// appended message is picked up
	f, _ := os.OpenFile(cf, os.O_APPEND|os.O_WRONLY, 0)
	j, _ := json.Marshal(claudeAsst(root, "2026-12-05T03:40:00Z", "m5", 7))
	f.Write(append(j, '\n'))
	f.Close()
	if st, _ := Sync(s, env); st.Calls["claude-code"] != 1 {
		t.Fatalf("append: %v", st.Calls)
	}

	// pricing
	price := map[string]store.Price{"gpt": {In: 1, Out: 10, CacheRead: 0.1}}
	recs, _ = Load(s)
	if r := sum("agent", "codex"); r.Total == 0 {
		t.Fatal("codex missing")
	}
	for _, r := range Group(recs, "agent", price) {
		if r.Key == "codex" && fmt.Sprintf("%.6f", r.Cost) != fmt.Sprintf("%.6f", (100*1+200*10+400*0.1)/1e6) {
			t.Fatalf("cost %v", r.Cost)
		}
		if r.Key == "claude-code" && r.Priced {
			t.Fatal("claude has no price configured")
		}
	}
}

func TestModuleDefaults(t *testing.T) {
	s, _ := setup(t)
	for in, want := range map[string]string{
		"internal/cli/x.go": "internal/cli", "web/src/a.ts": "web", "server/z/y.go": "api",
		"go.mod": "(root)", filepath.Join(t.TempDir(), "elsewhere.go"): "", ".github/ci.yml": ".github",
	} {
		p := in
		if !filepath.IsAbs(p) {
			p = filepath.Join(s.Root, in)
		}
		if got := ModuleOf(s, p); got != want {
			t.Errorf("%s: %q want %q", in, got, want)
		}
	}
	if Human(1234567) != "1.2M" || Human(999) != "999" || Human(250000) != "250K" {
		t.Fatal(Human(1234567), Human(999), Human(250000))
	}
}

func TestHermesDeltas(t *testing.T) {
	bin, err := exec.LookPath("sqlite3")
	if err != nil {
		t.Skip("sqlite3 not installed")
	}
	s, env := setup(t)
	db := filepath.Join(env.Home, "state.db")
	env.HermesDB = db
	os.MkdirAll(env.Home, 0o755)
	run := func(q string) {
		if out, err := exec.Command(bin, db, q).CombinedOutput(); err != nil {
			t.Fatalf("%s: %s", q, out)
		}
	}
	run(`create table sessions (id text primary key, model text, cwd text, git_branch text, started_at real, ended_at real,
input_tokens int, output_tokens int, cache_read_tokens int, cache_write_tokens int, reasoning_tokens int)`)
	run(fmt.Sprintf(`insert into sessions values ('h1','glm-x','%s/sub','main',1796436000,null,100,20,0,0,0),('h2','m','/other','',1796436000,null,9,9,9,9,9)`, s.Root))
	if st, _ := Sync(s, env); st.Calls["hermes"] != 1 {
		t.Fatalf("first: %v", st)
	}
	run(`update sessions set input_tokens=150, output_tokens=30 where id='h1'`)
	if st, _ := Sync(s, env); st.Calls["hermes"] != 1 {
		t.Fatalf("delta: %v", st)
	}
	if st, _ := Sync(s, env); st.Calls["hermes"] != 0 {
		t.Fatalf("no change: %v", st)
	}
	recs, _ := Load(s)
	if r := Group(recs, "agent", nil)[0]; r.Key != "hermes" || r.In != 150 || r.Out != 30 {
		t.Fatalf("%+v", r)
	}
}

func TestSyncDSH(t *testing.T) {
	s, env := setup(t)
	root := s.Root
	ev := func(typ string, seq int64, ms int64, data any) map[string]any {
		return map[string]any{"type": typ, "seq": seq, "time": ms, "data": data}
	}
	usage := func(in, out, cr int64) map[string]any {
		return map[string]any{"inputTokens": in, "outputTokens": out, "cacheReadTokens": cr, "totalTokens": in + out + cr}
	}
	msg := func(model string) map[string]any {
		return map[string]any{"role": "assistant", "content": []any{map[string]any{"type": "text", "text": "secret words never read"}},
			"source": map[string]any{"kind": "assistant", "provider": "deepseek", "model": model}}
	}
	t0 := int64(1796436600000) // 2026-12-05 10:10 +08:00, inside the wd2law session
	var b strings.Builder
	for _, l := range []any{
		map[string]any{"type": "session", "version": 4, "id": "ds1", "createdAt": t0, "cwd": root},
		ev("turn/start", 1, t0, map[string]any{"turn": 0}),
		ev("assistant/message", 2, t0+1000, map[string]any{"message": msg("deepseek-flash"), "usage": usage(100, 20, 1000)}),
		ev("tool/call", 3, t0+2000, map[string]any{"name": "edit", "arguments": `{"file_path":"server/c.go","old_string":"a"}`}),
		ev("assistant/message", 4, t0+3000, map[string]any{"message": msg("deepseek-flash"), "usage": usage(50, 10, 2000)}),
		ev("turn/start", 5, t0+4000, map[string]any{"turn": 1}),
		ev("tool/call", 6, t0+5000, map[string]any{"name": "write", "arguments": jsonStr(map[string]string{"file_path": filepath.Join(root, "docs/x.md")})}),
		ev("assistant/message", 7, t0+6000, map[string]any{"message": msg("qwen-x"), "usage": usage(7, 3, 0)}),
	} {
		j, _ := json.Marshal(l)
		b.Write(j)
		b.WriteByte('\n')
	}
	zp := filepath.Join(env.Home, ".dsh", "sessions", "--x--", "ds1", "session.v4.jsonl.zstd")
	os.MkdirAll(filepath.Dir(zp), 0o755)
	zf, _ := os.Create(zp)
	zw, _ := zstd.NewWriter(zf)
	zw.Write([]byte(b.String()))
	zw.Close()
	zf.Close()
	// another project's session is ignored
	jl(t, filepath.Join(env.Home, ".dsh", "sessions", "--y--", "ds2", "session.v4.jsonl"),
		map[string]any{"type": "session", "id": "ds2", "cwd": "/other"},
		ev("assistant/message", 1, t0, map[string]any{"message": msg("m"), "usage": usage(9, 9, 9)}))

	st, err := Sync(s, env)
	if err != nil || st.Calls["dsh"] != 3 {
		t.Fatalf("calls %v errors %v err %v", st.Calls, st.Errors, err)
	}
	recs, _ := Load(s)
	rows := func(dim string) map[string]Row {
		m := map[string]Row{}
		for _, r := range Group(recs, dim, nil) {
			m[r.Key] = r
		}
		return m
	}
	if tot := Group(recs, "", nil)[0]; tot.In != 157 || tot.Out != 33 || tot.CR != 3000 {
		t.Fatalf("total %+v", tot)
	}
	// turn 0 edited server/c.go after its first message: both messages count for module api
	if m := rows("module"); m["api"].Out != 30 || m["docs"].Out != 3 {
		t.Fatalf("modules %+v", m)
	}
	if m := rows("model"); m["deepseek-flash"].Out != 30 || m["qwen-x"].Out != 3 {
		t.Fatalf("models %+v", m)
	}
	if m := rows("task"); m["M1-T02"].Out != 33 {
		t.Fatalf("task %+v", m)
	}
	for _, r := range recs {
		if j, _ := json.Marshal(r); strings.Contains(string(j), "secret") {
			t.Fatal("content leaked")
		}
	}
	if st, _ := Sync(s, env); st.Records != 0 {
		t.Fatalf("resync added %d", st.Records)
	}
}

// jsonStr encodes v as a JSON string, escaping Windows paths' backslashes.
func jsonStr(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}
