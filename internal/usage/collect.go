package usage

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/klauspost/compress/zstd"
)

// Env locates agent data; empty fields use the defaults under Home.
type Env struct {
	Home      string
	ClaudeDir string // ~/.claude
	CodexDir  string // ~/.codex
	HermesDB  string // ~/.hermes/state.db
	DshDir    string // ~/.dsh
}

func (e Env) claude() string {
	if e.ClaudeDir != "" {
		return e.ClaudeDir
	}
	if v := os.Getenv("CLAUDE_CONFIG_DIR"); v != "" {
		return v
	}
	return filepath.Join(e.Home, ".claude")
}

func (e Env) codex() string {
	if e.CodexDir != "" {
		return e.CodexDir
	}
	if v := os.Getenv("CODEX_HOME"); v != "" {
		return v
	}
	return filepath.Join(e.Home, ".codex")
}

func (e Env) hermes() string {
	if e.HermesDB != "" {
		return e.HermesDB
	}
	if v := os.Getenv("HERMES_HOME"); v != "" {
		return filepath.Join(v, "state.db")
	}
	return filepath.Join(e.Home, ".hermes", "state.db")
}

func (e Env) dsh() string {
	if e.DshDir != "" {
		return e.DshDir
	}
	if v := os.Getenv("DSH_HOME"); v != "" {
		return v
	}
	return filepath.Join(e.Home, ".dsh")
}

var nonAlnum = regexp.MustCompile(`[^A-Za-z0-9]`)

// ---------- Claude Code: ~/.claude/projects/<encoded cwd>/*.jsonl ----------

type claudeLine struct {
	Type       string          `json:"type"`
	Timestamp  string          `json:"timestamp"`
	Cwd        string          `json:"cwd"`
	SessionID  string          `json:"sessionId"`
	GitBranch  string          `json:"gitBranch"`
	Message    json.RawMessage `json:"message"`
	IsMeta     bool            `json:"isMeta"`
	ToolUseRes json.RawMessage `json:"toolUseResult"`
}

type claudeMsg struct {
	ID      string          `json:"id"`
	Role    string          `json:"role"`
	Model   string          `json:"model"`
	Content json.RawMessage `json:"content"`
	Usage   *struct {
		In  int64 `json:"input_tokens"`
		Out int64 `json:"output_tokens"`
		CW  int64 `json:"cache_creation_input_tokens"`
		CR  int64 `json:"cache_read_input_tokens"`
		Det struct {
			Thinking int64 `json:"thinking_tokens"`
		} `json:"output_tokens_details"`
	} `json:"usage"`
}

type block struct {
	Type  string `json:"type"`
	Input struct {
		FilePath     string `json:"file_path"`
		Path         string `json:"path"`
		NotebookPath string `json:"notebook_path"`
	} `json:"input"`
}

func claudeFiles(env Env, root string) []string {
	enc := nonAlnum.ReplaceAllString(root, "-")
	dirs, _ := filepath.Glob(filepath.Join(env.claude(), "projects", enc+"*"))
	var out []string
	for _, d := range dirs {
		_ = filepath.WalkDir(d, func(p string, de os.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if de.IsDir() && strings.Count(strings.TrimPrefix(p, d), string(filepath.Separator)) > 3 {
				return filepath.SkipDir
			}
			if !de.IsDir() && strings.HasSuffix(p, ".jsonl") {
				out = append(out, p)
			}
			return nil
		})
	}
	return out
}

// readClaude parses one transcript; calls already in fc.Done are skipped.
func readClaude(path, root string, fc *FileCursor) ([]Raw, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	byID := map[string]*Raw{}
	var order []string
	turn := 0
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1024*1024), 64*1024*1024)
	for sc.Scan() {
		var l claudeLine
		if json.Unmarshal(sc.Bytes(), &l) != nil {
			continue
		}
		if l.Type == "user" && !l.IsMeta && len(l.ToolUseRes) == 0 && isPrompt(l.Message) {
			turn++
			continue
		}
		if l.Type != "assistant" || !within(root, l.Cwd) {
			continue
		}
		var m claudeMsg
		if json.Unmarshal(l.Message, &m) != nil || m.Usage == nil || m.ID == "" || m.Model == "<synthetic>" {
			continue
		}
		r := byID[m.ID]
		if r == nil {
			ts, _ := time.Parse(time.RFC3339Nano, l.Timestamp)
			r = &Raw{Key: m.ID, TS: ts, Agent: "claude-code", Src: l.SessionID, Model: m.Model, Branch: l.GitBranch,
				Turn: fmt.Sprintf("%s#%d", path, turn)}
			byID[m.ID] = r
			order = append(order, m.ID)
		}
		// streamed messages repeat usage per content block; keep the largest
		u := m.Usage
		if u.Out >= r.Out {
			r.In, r.Out, r.CW, r.CR, r.Reason = u.In, u.Out, u.CW, u.CR, u.Det.Thinking
		}
		var blocks []block
		if json.Unmarshal(m.Content, &blocks) == nil {
			for _, b := range blocks {
				if b.Type != "tool_use" {
					continue
				}
				for _, p := range []string{b.Input.FilePath, b.Input.Path, b.Input.NotebookPath} {
					if p != "" {
						r.Files = append(r.Files, p)
					}
				}
			}
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	var out []Raw
	for _, id := range order {
		if !fc.Done[id] {
			out = append(out, *byID[id])
		}
	}
	return out, nil
}

// isPrompt reports whether a user message is typed text rather than a tool result.
func isPrompt(raw json.RawMessage) bool {
	var m struct {
		Content json.RawMessage `json:"content"`
	}
	if json.Unmarshal(raw, &m) != nil {
		return false
	}
	var s string
	if json.Unmarshal(m.Content, &s) == nil {
		return true
	}
	var blocks []struct {
		Type string `json:"type"`
	}
	if json.Unmarshal(m.Content, &blocks) != nil {
		return false
	}
	for _, b := range blocks {
		if b.Type == "tool_result" {
			return false
		}
	}
	return len(blocks) > 0
}

// ---------- Codex: ~/.codex/sessions/YYYY/MM/DD/rollout-*.jsonl[.zst] ----------

func codexFiles(env Env) []string {
	var out []string
	for _, sub := range []string{"sessions", "archived_sessions"} {
		_ = filepath.WalkDir(filepath.Join(env.codex(), sub), func(p string, de os.DirEntry, err error) error {
			if err == nil && !de.IsDir() && strings.HasPrefix(de.Name(), "rollout-") &&
				(strings.HasSuffix(p, ".jsonl") || strings.HasSuffix(p, ".jsonl.zst")) {
				out = append(out, p)
			}
			return nil
		})
	}
	return out
}

func openMaybeZstd(path string) (io.ReadCloser, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	if !strings.HasSuffix(path, ".zst") && !strings.HasSuffix(path, ".zstd") {
		return f, nil
	}
	d, err := zstd.NewReader(f)
	if err != nil {
		f.Close()
		return nil, err
	}
	return struct {
		io.Reader
		io.Closer
	}{d, closerFunc(func() error { d.Close(); return f.Close() })}, nil
}

type closerFunc func() error

func (c closerFunc) Close() error { return c() }

type codexLine struct {
	Timestamp string          `json:"timestamp"`
	Type      string          `json:"type"`
	Payload   json.RawMessage `json:"payload"`
}

type codexUsage struct {
	In     int64 `json:"input_tokens"`
	Cached int64 `json:"cached_input_tokens"`
	CW     int64 `json:"cache_write_input_tokens"`
	Out    int64 `json:"output_tokens"`
	Reason int64 `json:"reasoning_output_tokens"`
	Total  int64 `json:"total_tokens"`
}

var patchFile = regexp.MustCompile(`(?m)^\*\*\* (?:Add|Update|Delete) File: (.+)$`)

// readCodex parses one rollout; it reports relevant=false for other projects.
func readCodex(path, root string, fc *FileCursor) (raws []Raw, relevant bool, err error) {
	rc, err := openMaybeZstd(path)
	if err != nil {
		return nil, false, err
	}
	defer rc.Close()
	sc := bufio.NewScanner(rc)
	sc.Buffer(make([]byte, 1024*1024), 64*1024*1024)
	var src, model, cwd, branch string
	turn := 0
	var pendingFiles []string
	var lastTotal int64 = -1
	line := 0
	for sc.Scan() {
		line++
		var l codexLine
		if json.Unmarshal(sc.Bytes(), &l) != nil {
			continue
		}
		var p struct {
			Type      string `json:"type"`
			ID        string `json:"id"`
			Cwd       string `json:"cwd"`
			Model     string `json:"model"`
			Name      string `json:"name"`
			Input     string `json:"input"`
			Arguments string `json:"arguments"`
			Info      *struct {
				Total codexUsage `json:"total_token_usage"`
				Last  codexUsage `json:"last_token_usage"`
			} `json:"info"`
			Git *struct {
				Branch string `json:"branch"`
			} `json:"git"`
		}
		_ = json.Unmarshal(l.Payload, &p)
		switch {
		case l.Type == "session_meta":
			src, cwd = p.ID, p.Cwd
			if p.Git != nil {
				branch = p.Git.Branch
			}
			if !within(root, cwd) {
				return nil, false, nil
			}
		case l.Type == "turn_context":
			if p.Model != "" {
				model = p.Model
			}
			if p.Cwd != "" {
				cwd = p.Cwd
			}
		case l.Type == "event_msg" && p.Type == "task_started":
			turn++
		case l.Type == "response_item" && (p.Type == "custom_tool_call" || p.Type == "function_call"):
			text := p.Input + p.Arguments
			if strings.Contains(text, "*** ") {
				text = strings.ReplaceAll(text, `\n`, "\n")
				for _, m := range patchFile.FindAllStringSubmatch(text, -1) {
					f := strings.TrimSpace(m[1])
					if !filepath.IsAbs(f) {
						f = filepath.Join(cwd, f)
					}
					pendingFiles = append(pendingFiles, f)
				}
			}
		case l.Type == "event_msg" && p.Type == "token_count" && p.Info != nil:
			if p.Info.Total.Total == lastTotal {
				continue // duplicate emission
			}
			lastTotal = p.Info.Total.Total
			key := fmt.Sprint(line)
			if fc.Done[key] || !within(root, cwd) {
				pendingFiles = nil
				continue
			}
			u := p.Info.Last
			ts, _ := time.Parse(time.RFC3339Nano, l.Timestamp)
			in := u.In - u.Cached
			if in < 0 {
				in = 0
			}
			raws = append(raws, Raw{Key: key, TS: ts, Agent: "codex", Src: src, Model: model, Branch: branch,
				Turn: fmt.Sprintf("%s#%d", path, turn), Files: pendingFiles,
				In: in, Out: u.Out, CR: u.Cached, CW: u.CW, Reason: u.Reason})
			pendingFiles = nil
		}
	}
	if src == "" && cwd == "" {
		return nil, false, sc.Err()
	}
	return raws, true, sc.Err()
}

// ---------- DeepSeek Harness: ~/.dsh/sessions/<encoded cwd>/<session>/session.v4.jsonl.zstd ----------

func dshFiles(env Env) []string {
	out, _ := filepath.Glob(filepath.Join(env.dsh(), "sessions", "*", "*", "session.v*.jsonl*"))
	return out
}

type dshLine struct {
	Type string          `json:"type"`
	Seq  int64           `json:"seq"`
	Time int64           `json:"time"` // unix ms
	ID   string          `json:"id"`   // session record
	Cwd  string          `json:"cwd"`  // session record
	Data json.RawMessage `json:"data"`
}

// readDSH parses one DeepSeek Harness session log (CLI and Desktop share it);
// it reports relevant=false for other projects.
func readDSH(path, root string, fc *FileCursor) (raws []Raw, relevant bool, err error) {
	rc, err := openMaybeZstd(path)
	if err != nil {
		return nil, false, err
	}
	defer rc.Close()
	sc := bufio.NewScanner(rc)
	sc.Buffer(make([]byte, 1024*1024), 64*1024*1024)
	var src, cwd string
	turn := 0
	turnFiles := map[int][]string{}
	firstNew := map[int]int{} // turn -> index in raws of its first new call
	for sc.Scan() {
		var l dshLine
		if json.Unmarshal(sc.Bytes(), &l) != nil {
			continue
		}
		switch l.Type {
		case "session":
			src, cwd = l.ID, l.Cwd
			if !within(root, cwd) {
				return nil, false, nil
			}
		case "turn/start":
			turn++
		case "tool/call":
			var d struct {
				Name      string `json:"name"`
				Arguments string `json:"arguments"`
			}
			if json.Unmarshal(l.Data, &d) != nil || (d.Name != "edit" && d.Name != "write") {
				continue
			}
			var arg struct {
				FilePath string `json:"file_path"`
			}
			if json.Unmarshal([]byte(d.Arguments), &arg) == nil && arg.FilePath != "" {
				f := arg.FilePath
				if !filepath.IsAbs(f) {
					f = filepath.Join(cwd, f)
				}
				turnFiles[turn] = append(turnFiles[turn], f)
			}
		case "assistant/message":
			var d struct {
				Message struct {
					Source struct {
						Model string `json:"model"`
					} `json:"source"`
				} `json:"message"`
				Usage *struct {
					In  int64 `json:"inputTokens"`
					Out int64 `json:"outputTokens"`
					CR  int64 `json:"cacheReadTokens"`
					CW  int64 `json:"cacheWriteTokens"`
				} `json:"usage"`
			}
			key := fmt.Sprint(l.Seq)
			if json.Unmarshal(l.Data, &d) != nil || d.Usage == nil || fc.Done[key] || !within(root, cwd) {
				continue
			}
			if _, ok := firstNew[turn]; !ok {
				firstNew[turn] = len(raws)
			}
			u := d.Usage
			raws = append(raws, Raw{Key: key, TS: time.UnixMilli(l.Time), Agent: "dsh", Src: src, Model: d.Message.Source.Model,
				Turn: fmt.Sprintf("%s#%d", path, turn), In: u.In, Out: u.Out, CR: u.CR, CW: u.CW})
		}
	}
	if src == "" && cwd == "" {
		return nil, false, sc.Err()
	}
	// a turn's edits follow the message that requested them: credit them to the turn
	for t, i := range firstNew {
		raws[i].Files = append(raws[i].Files, turnFiles[t]...)
	}
	return raws, true, sc.Err()
}

// ---------- Hermes: ~/.hermes/state.db sessions table (per-session totals) ----------

type hermesRow struct {
	ID      string  `json:"id"`
	Model   string  `json:"model"`
	Cwd     string  `json:"cwd"`
	Branch  string  `json:"git_branch"`
	Started float64 `json:"started_at"`
	Ended   float64 `json:"ended_at"`
	In      int64   `json:"input_tokens"`
	Out     int64   `json:"output_tokens"`
	CR      int64   `json:"cache_read_tokens"`
	CW      int64   `json:"cache_write_tokens"`
	Reason  int64   `json:"reasoning_tokens"`
}

// readHermes returns usage deltas since the last sync via the sqlite3 CLI.
func readHermes(env Env, root string, c *Cursor, now time.Time) ([]Raw, error) {
	db := env.hermes()
	if _, err := os.Stat(db); err != nil {
		return nil, nil
	}
	bin, err := exec.LookPath("sqlite3")
	if err != nil {
		return nil, nil
	}
	q := fmt.Sprintf(`select id, coalesce(model,'') model, coalesce(cwd,'') cwd, coalesce(git_branch,'') git_branch, started_at, coalesce(ended_at,0) ended_at,
input_tokens, output_tokens, cache_read_tokens, cache_write_tokens, reasoning_tokens from sessions
where cwd = '%[1]s' or cwd like '%[1]s/%%'`, strings.ReplaceAll(root, "'", "''"))
	out, err := exec.Command(bin, "-readonly", "-json", db, q).Output()
	if err != nil {
		return nil, fmt.Errorf("hermes: %v", err)
	}
	out = bytes.TrimSpace(out)
	if len(out) == 0 {
		return nil, nil
	}
	var rows []hermesRow
	if err := json.Unmarshal(out, &rows); err != nil {
		return nil, fmt.Errorf("hermes: %v", err)
	}
	var raws []Raw
	for _, r := range rows {
		cur := [5]int64{r.In, r.Out, r.CR, r.CW, r.Reason}
		prev := c.Hermes[r.ID]
		d := [5]int64{}
		any := false
		for i := range cur {
			d[i] = cur[i] - prev[i]
			if d[i] < 0 {
				d[i] = cur[i]
			}
			any = any || d[i] > 0
		}
		c.Hermes[r.ID] = cur
		if !any {
			continue
		}
		ts := now
		if r.Ended > 0 {
			ts = time.Unix(int64(r.Ended), 0)
		} else if prev == ([5]int64{}) && r.Started > 0 {
			ts = time.Unix(int64(r.Started), 0)
		}
		raws = append(raws, Raw{Key: r.ID, TS: ts, Agent: "hermes", Src: r.ID, Model: r.Model, Branch: r.Branch,
			Turn: "hermes#" + r.ID, In: d[0], Out: d[1], CR: d[2], CW: d[3], Reason: d[4]})
	}
	return raws, nil
}
