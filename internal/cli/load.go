package cli

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/lesismal/wd2law/internal/store"
)

func init() {
	reg("load", "[--agent claude,codex,dsh,t3] [--dry-run] [--json]   add every project registered on this machine to the agent apps' own lists — Claude desktop environments (the signed-in account), Codex app projects, DeepSeek Harness workspaces — after switching agent or account; only adds, never changes or removes", cmdLoad)
	usageZh["load"] = "[--agent claude,codex,dsh] [--dry-run] [--json]   把本机注册的所有项目加入各 agent 应用自己的列表——Claude 桌面版的 environment（当前登录的账号）、Codex 应用的 project、DeepSeek Harness 的工作区；切换 agent 或账号后使用；只添加，不修改也不删除"
}

// loadApp is one agent app whose list of projects `wd2law load` fills.
type loadApp struct {
	name  string // claude | codex | dsh
	label string
	load  func(projects []store.RegEntry, dry bool) loadResult
}

var loadApps = []loadApp{
	{"claude", "Claude desktop environments", loadClaude},
	{"codex", "Codex projects", loadCodex},
	{"dsh", "DeepSeek Harness workspaces", loadDSH},
	{"t3", "T3 Code projects", loadT3},
}

// loadResult is what one app got.
type loadResult struct {
	App     string   `json:"app"`
	Store   string   `json:"store,omitempty"`   // the file or service written
	Account string   `json:"account,omitempty"` // Claude: the account the environments belong to
	Added   []string `json:"added"`
	Present int      `json:"present"`           // registered projects the app already had
	Skipped string   `json:"skipped,omitempty"` // why the app was left alone (not installed…)
	Error   string   `json:"error,omitempty"`
}

func cmdLoad(e *Env) error {
	e.zh = helpZh(e.Args)
	want := map[string]bool{}
	for _, a := range e.Args.List("agent") {
		switch a {
		case "claude", "claude-code", "claude-desktop":
			a = "claude"
		case "deepseek", "deepseek-harness", "dsh-desktop", "deepseek-harness-desktop":
			a = "dsh"
		case "t3code", "t3-code":
			a = "t3"
		}
		found := false
		for _, app := range loadApps {
			found = found || app.name == a
		}
		if !found {
			return badUsage("unknown agent %q for load (claude|codex|dsh|t3)", a)
		}
		want[a] = true
	}
	projects := store.Registry()
	dry := e.Args.Bool("dry-run")
	var results []loadResult
	failed := false
	for _, app := range loadApps {
		if len(want) > 0 && !want[app.name] {
			continue
		}
		r := app.load(projects, dry)
		r.App = app.name
		if r.Added == nil {
			r.Added = []string{}
		}
		failed = failed || r.Error != ""
		results = append(results, r)
	}
	if e.Args.Bool("json") {
		if err := e.jsonOut(results); err != nil {
			return err
		}
	} else {
		printLoad(e, results, len(projects), dry)
	}
	if failed {
		return errors.New(e.t("some apps could not be loaded (see above)", "部分应用未能加载（见上）"))
	}
	return nil
}

func printLoad(e *Env, results []loadResult, total int, dry bool) {
	if total == 0 {
		e.printf("%s\n", e.t("no registered projects (run `wd2law init`, or `wd2law projects add|scan` for existing ones)",
			"没有已注册的项目（运行 `wd2law init`，已有项目用 `wd2law projects add|scan`）"))
	}
	verb := e.t("added", "已添加")
	if dry {
		verb = e.t("would add", "将添加")
	}
	for _, r := range results {
		label := r.App
		for _, a := range loadApps {
			if a.name == r.App {
				label = a.label
			}
		}
		switch {
		case r.Skipped != "":
			e.printf("%-30s %s: %s\n", label, e.t("skipped", "跳过"), r.Skipped)
		case r.Error != "":
			fmt.Fprintf(e.Err, "%-30s %s: %s\n", label, e.t("failed", "失败"), r.Error)
		default:
			line := fmt.Sprintf("%-30s %s %d, %s %d", label, verb, len(r.Added), e.t("already there", "已存在"), r.Present)
			if r.Account != "" {
				line += fmt.Sprintf(" (%s %s)", e.t("account", "账号"), r.Account)
			}
			e.printf("%s\n", line)
			for _, n := range r.Added {
				e.printf("  + %s\n", n)
			}
		}
	}
	if !dry {
		for _, r := range results {
			if len(r.Added) > 0 && (r.App == "claude" || r.App == "dsh") {
				e.printf("%s\n", e.t("If an app was open, restart it to see what was added (one that saves its own list on quit may drop it: run `wd2law load` again after the restart).",
					"如果应用正开着，重启它才能看到新增的项目（退出时会保存自己列表的应用可能把它们丢掉：重启后再运行一次 `wd2law load`）。"))
				break
			}
		}
	}
}

// --- Claude desktop: environments, per account, in ccd-session-presets.json ---

// claudeAppDir is the Claude desktop app's data directory.
func claudeAppDir() string {
	home, _ := os.UserHomeDir()
	switch runtime.GOOS {
	case "darwin":
		return filepath.Join(home, "Library", "Application Support", "Claude")
	case "windows":
		if d := os.Getenv("APPDATA"); d != "" {
			return filepath.Join(d, "Claude")
		}
		return filepath.Join(home, "AppData", "Roaming", "Claude")
	default:
		if d := os.Getenv("XDG_CONFIG_HOME"); d != "" {
			return filepath.Join(d, "Claude")
		}
		return filepath.Join(home, ".config", "Claude")
	}
}

func loadClaude(projects []store.RegEntry, dry bool) loadResult {
	dir := claudeAppDir()
	path := filepath.Join(dir, "ccd-session-presets.json")
	r := loadResult{Store: path}
	var cfg struct {
		Account string `json:"lastKnownAccountUuid"`
	}
	b, err := os.ReadFile(filepath.Join(dir, "config.json"))
	if errors.Is(err, os.ErrNotExist) {
		r.Skipped = "Claude desktop app not found (" + dir + ")"
		return r
	}
	if err == nil {
		err = json.Unmarshal(b, &cfg)
	}
	if err != nil {
		r.Error = "read " + filepath.Join(dir, "config.json") + ": " + err.Error()
		return r
	}
	if cfg.Account == "" {
		r.Skipped = "no signed-in account: sign in to the Claude app first"
		return r
	}
	r.Account = cfg.Account
	doc, err := readJSONObject(path)
	if err != nil {
		r.Error = err.Error()
		return r
	}
	byAccount := objectAt(doc, "byAccount")
	acct := objectAt(byAccount, cfg.Account)
	presets, _ := acct["presets"].([]any)
	have := map[string]bool{}
	var settings any
	var latest json.Number
	for _, p := range presets {
		pm, _ := p.(map[string]any)
		if t, _ := pm["target"].(map[string]any); t != nil && t["kind"] == "local" {
			if cwd, _ := t["cwd"].(string); cwd != "" {
				have[samePathKey(cwd)] = true
			}
		}
		// new environments take the settings (model, effort…) of the one used last
		if used, _ := pm["lastUsedAt"].(json.Number); pm["settings"] != nil && (settings == nil || numGreater(used, latest)) {
			settings, latest = pm["settings"], used
		}
	}
	if bi, _ := acct["builtIns"].(map[string]any); bi != nil {
		if l, _ := bi["local"].(map[string]any); l != nil && l["settings"] != nil {
			settings = l["settings"]
		}
	}
	if settings == nil {
		settings = map[string]any{}
	}
	now := json.Number(fmt.Sprint(store.RawNow().UnixMilli()))
	for _, p := range projects {
		if have[samePathKey(p.Root)] {
			r.Present++
			continue
		}
		have[samePathKey(p.Root)] = true
		presets = append(presets, map[string]any{
			"id":         newUUID(),
			"name":       p.Name,
			"target":     map[string]any{"kind": "local", "cwd": p.Root},
			"settings":   settings,
			"createdAt":  now,
			"lastUsedAt": now,
		})
		r.Added = append(r.Added, p.Name)
	}
	if len(r.Added) == 0 || dry {
		return r
	}
	acct["presets"] = presets
	if err := writeJSONObject(path, doc, "\t"); err != nil {
		r.Error = err.Error()
		r.Added = nil
	}
	return r
}

// --- DeepSeek Harness (CLI and desktop): workspaces in ~/.dsh/storages/workspace.json ---

func loadDSH(projects []store.RegEntry, dry bool) loadResult {
	home, _ := os.UserHomeDir()
	dshDir := filepath.Join(home, ".dsh")
	path := filepath.Join(dshDir, "storages", "workspace.json")
	r := loadResult{Store: path}
	if _, err := os.Stat(dshDir); err != nil {
		r.Skipped = "DeepSeek Harness not found (" + dshDir + ")"
		return r
	}
	doc, err := readJSONObject(path)
	if err != nil {
		r.Error = err.Error()
		return r
	}
	if _, ok := doc["unit"]; !ok {
		doc["unit"] = map[string]any{"name": "workspace", "version": json.Number("2")}
	}
	global := objectAt(doc, "global")
	ids, _ := global["workspaceIds"].([]any)
	workspaces := objectAt(objectAt(doc, "tables"), "workspaces")
	have := map[string]bool{}
	for _, w := range workspaces {
		if wm, _ := w.(map[string]any); wm != nil {
			if p, _ := wm["path"].(string); p != "" {
				have[samePathKey(p)] = true
			}
		}
	}
	now := store.RawNow().UTC().Format("2006-01-02T15:04:05.000Z")
	for _, p := range projects {
		if have[samePathKey(p.Root)] {
			r.Present++
			continue
		}
		have[samePathKey(p.Root)] = true
		id := newUUID()
		workspaces[id] = map[string]any{"path": p.Root, "title": p.Name, "sessionIds": []any{}, "createdAt": now, "updatedAt": now}
		ids = append(ids, id)
		r.Added = append(r.Added, p.Name)
	}
	if len(r.Added) == 0 || dry {
		return r
	}
	global["workspaceIds"] = ids
	if err := writeJSONObject(path, doc, "  "); err != nil {
		r.Error = err.Error()
		r.Added = nil
	}
	return r
}

// --- Codex app: projects through the app server's project/list and project/create ---

// codexConn is a JSON-RPC connection to a Codex app server.
type codexConn interface {
	call(method string, params, result any) error
	close()
}

// openCodex connects to the running app server (so an open Codex app sees new
// projects at once), else starts one of its own. Tests replace it.
var openCodex = func() (codexConn, string, error) {
	bin := findCodex()
	if bin == "" {
		return nil, "", errSkip("codex not found (install Codex, or put the codex CLI on PATH)")
	}
	if c, err := startCodex(bin, "app-server", "proxy"); err == nil {
		return c, bin + " app-server proxy", nil
	}
	c, err := startCodex(bin, "app-server")
	return c, bin + " app-server", err
}

type errSkip string

func (e errSkip) Error() string { return string(e) }

func findCodex() string {
	if p := os.Getenv("WD2LAW_CODEX"); p != "" {
		return p
	}
	if p, err := exec.LookPath("codex"); err == nil {
		return p
	}
	var cands []string
	switch runtime.GOOS {
	case "darwin":
		cands = []string{"/Applications/ChatGPT.app/Contents/Resources/codex-cli/bin/codex", "/Applications/Codex.app/Contents/Resources/codex"}
	case "windows":
		if d := os.Getenv("LOCALAPPDATA"); d != "" {
			cands = []string{filepath.Join(d, "Programs", "Codex", "resources", "codex.exe")}
		}
	}
	for _, c := range cands {
		if st, err := os.Stat(c); err == nil && !st.IsDir() {
			return c
		}
	}
	return ""
}

func loadCodex(projects []store.RegEntry, dry bool) loadResult {
	var r loadResult
	c, how, err := openCodex()
	if err != nil {
		var s errSkip
		if errors.As(err, &s) {
			r.Skipped = s.Error()
		} else {
			r.Error = err.Error()
		}
		return r
	}
	defer c.close()
	r.Store = how
	type root struct {
		Path string `json:"path"`
	}
	have := map[string]bool{}
	cursor := ""
	for {
		var page struct {
			Data []struct {
				Roots []root `json:"roots"`
			} `json:"data"`
			Next *string `json:"nextCursor"`
		}
		params := map[string]any{}
		if cursor != "" {
			params["cursor"] = cursor
		}
		if err := c.call("project/list", params, &page); err != nil {
			r.Error = err.Error()
			return r
		}
		for _, p := range page.Data {
			for _, rt := range p.Roots {
				have[samePathKey(rt.Path)] = true
			}
		}
		if page.Next == nil || *page.Next == "" || *page.Next == cursor {
			break
		}
		cursor = *page.Next
	}
	for _, p := range projects {
		if have[samePathKey(p.Root)] {
			r.Present++
			continue
		}
		have[samePathKey(p.Root)] = true
		if !dry {
			sum := sha256.Sum256([]byte(p.Root))
			params := map[string]any{
				"idempotencyKey": "wd2law:" + hex.EncodeToString(sum[:16]),
				"name":           p.Name,
				"roots":          []root{{p.Root}},
			}
			if err := c.call("project/create", params, nil); err != nil {
				r.Error = p.Name + ": " + err.Error()
				return r
			}
		}
		r.Added = append(r.Added, p.Name)
	}
	return r
}

// codexProc speaks JSON-RPC (one JSON object per line) to `codex app-server`.
type codexProc struct {
	cmd    *exec.Cmd
	in     io.WriteCloser
	lines  chan []byte
	nextID int
}

func startCodex(bin string, args ...string) (*codexProc, error) {
	cmd := exec.Command(bin, args...)
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	var errb bytes.Buffer
	cmd.Stderr = &errb
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	c := &codexProc{cmd: cmd, in: in, lines: make(chan []byte, 64)}
	go func() {
		sc := bufio.NewScanner(out)
		sc.Buffer(make([]byte, 1<<20), 64<<20)
		for sc.Scan() {
			c.lines <- append([]byte(nil), sc.Bytes()...)
		}
		close(c.lines)
	}()
	init := map[string]any{
		"clientInfo":   map[string]any{"name": "wd2law", "title": "wd2law", "version": Version},
		"capabilities": map[string]any{"experimentalApi": true}, // project/* are experimental
	}
	if err := c.call("initialize", init, nil); err != nil {
		c.close()
		if msg := strings.TrimSpace(errb.String()); msg != "" {
			err = fmt.Errorf("%w: %s", err, oneLine(msg, 200))
		}
		return nil, err
	}
	if err := c.send(map[string]any{"method": "initialized"}); err != nil {
		c.close()
		return nil, err
	}
	return c, nil
}

func (c *codexProc) send(msg any) error {
	b, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	_, err = c.in.Write(append(b, '\n'))
	return err
}

func (c *codexProc) call(method string, params, result any) error {
	c.nextID++
	id := c.nextID
	if err := c.send(map[string]any{"id": id, "method": method, "params": params}); err != nil {
		return fmt.Errorf("%s: %w", method, err)
	}
	timeout := time.After(60 * time.Second)
	for {
		select {
		case line, ok := <-c.lines:
			if !ok {
				return fmt.Errorf("%s: the Codex app server exited", method)
			}
			var msg struct {
				ID     *int            `json:"id"`
				Result json.RawMessage `json:"result"`
				Error  *struct {
					Message string `json:"message"`
				} `json:"error"`
			}
			if json.Unmarshal(line, &msg) != nil || msg.ID == nil || *msg.ID != id {
				continue // notifications and other traffic
			}
			if msg.Error != nil {
				return fmt.Errorf("%s: %s", method, msg.Error.Message)
			}
			if result != nil {
				return json.Unmarshal(msg.Result, result)
			}
			return nil
		case <-timeout:
			return fmt.Errorf("%s: no answer from the Codex app server", method)
		}
	}
}

func (c *codexProc) close() {
	_ = c.in.Close()
	done := make(chan struct{})
	go func() { _ = c.cmd.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		_ = c.cmd.Process.Kill()
		<-done
	}
}

// --- helpers ---

// readJSONObject reads a JSON object file, keeping numbers exact; a missing file is an empty object.
func readJSONObject(path string) (map[string]any, error) {
	doc := map[string]any{}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return doc, nil
	}
	if err != nil {
		return nil, err
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	if err := d.Decode(&doc); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if doc == nil {
		doc = map[string]any{}
	}
	return doc, nil
}

func writeJSONObject(path string, doc map[string]any, indent string) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", indent)
	if err := enc.Encode(doc); err != nil {
		return err
	}
	return store.WriteFileRaw(path, bytes.TrimRight(buf.Bytes(), "\n"))
}

// objectAt returns m[k] as an object, creating it when absent.
func objectAt(m map[string]any, k string) map[string]any {
	if o, ok := m[k].(map[string]any); ok {
		return o
	}
	o := map[string]any{}
	m[k] = o
	return o
}

func numGreater(a, b json.Number) bool {
	x, err1 := a.Float64()
	y, err2 := b.Float64()
	return err1 == nil && (err2 != nil || x > y)
}

// samePathKey compares paths the way the file system does.
func samePathKey(p string) string {
	p = filepath.Clean(p)
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		p = strings.ToLower(p)
	}
	return p
}

func newUUID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	h := hex.EncodeToString(b[:])
	return h[:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}

// lookT3 finds the T3 Code CLI; a variable so tests can stand one in.
var lookT3 = exec.LookPath

// loadT3 adds the projects to T3 Code with `t3 project add`. T3 is a control
// plane for other agents, not a CLI of its own kind: its threads run Claude
// Code, Codex and the rest, so skills and commands come from those adapters,
// while the project list is T3's own (~/.t3). The command is idempotent by path.
func loadT3(projects []store.RegEntry, dry bool) loadResult {
	r := loadResult{Store: "~/.t3"}
	exe, err := lookT3("t3")
	if err != nil {
		r.Skipped = "t3 is not installed"
		return r
	}
	for _, p := range projects {
		if dry {
			r.Added = append(r.Added, p.Name)
			continue
		}
		out, err := exec.Command(exe, "project", "add", p.Root).CombinedOutput()
		if err != nil {
			r.Error = strings.TrimSpace(string(out))
			if r.Error == "" {
				r.Error = err.Error()
			}
			return r
		}
		r.Added = append(r.Added, p.Name)
	}
	return r
}
