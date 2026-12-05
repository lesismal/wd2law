package install

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/lesismal/wd2law/internal/store"
)

// HookPrefix marks hook commands wd2law owns.
const HookPrefix = "wd2law hook "

// ClaudeHooks maps Claude Code hook events to wd2law hook commands.
var ClaudeHooks = []struct{ Event, Cmd string }{
	{"SessionStart", HookPrefix + "session-start"},
	{"PreCompact", HookPrefix + "pre-compact"},
	{"Stop", HookPrefix + "stop"},
}

// ClaudeSettings is the settings.json the hooks go into (root "" = ~/.claude).
func ClaudeSettings(root string) string {
	if root == "" {
		home, _ := os.UserHomeDir()
		return filepath.Join(home, ".claude", "settings.json")
	}
	return filepath.Join(root, ".claude", "settings.json")
}

type hookCmd struct {
	Type    string `json:"type"`
	Command string `json:"command"`
	Timeout int    `json:"timeout,omitempty"`
}

type hookGroup struct {
	Matcher string    `json:"matcher,omitempty"`
	Hooks   []hookCmd `json:"hooks"`
}

// object is a JSON object that keeps its key order.
type object struct {
	keys []string
	vals map[string]json.RawMessage
}

func readObject(path string) (*object, error) {
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return parseObject(nil, path)
	}
	if err != nil {
		return nil, err
	}
	return parseObject(b, path)
}

func parseObject(b []byte, path string) (*object, error) {
	o := &object{vals: map[string]json.RawMessage{}}
	if len(bytes.TrimSpace(b)) == 0 {
		return o, nil
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return nil, fmt.Errorf("%s: not a JSON object", path)
	}
	for dec.More() {
		t, err := dec.Token()
		if err != nil {
			return nil, fmt.Errorf("%s: %v", path, err)
		}
		k := t.(string)
		var v json.RawMessage
		if err := dec.Decode(&v); err != nil {
			return nil, fmt.Errorf("%s: %v", path, err)
		}
		if _, dup := o.vals[k]; !dup {
			o.keys = append(o.keys, k)
		}
		o.vals[k] = v
	}
	return o, nil
}

func (o *object) set(k string, v json.RawMessage) {
	if _, ok := o.vals[k]; !ok {
		o.keys = append(o.keys, k)
	}
	o.vals[k] = v
}

func (o *object) del(k string) {
	if _, ok := o.vals[k]; !ok {
		return
	}
	delete(o.vals, k)
	for i, x := range o.keys {
		if x == k {
			o.keys = append(o.keys[:i], o.keys[i+1:]...)
			break
		}
	}
}

func (o *object) write(path string) error {
	var b bytes.Buffer
	b.WriteString("{")
	for i, k := range o.keys {
		if i > 0 {
			b.WriteString(",")
		}
		kb, _ := json.Marshal(k)
		var v bytes.Buffer
		if err := json.Indent(&v, o.vals[k], "  ", "  "); err != nil {
			return err
		}
		fmt.Fprintf(&b, "\n  %s: %s", kb, v.String())
	}
	b.WriteString("\n}\n")
	return store.WriteFile(path, b.Bytes())
}

// loadHooks returns the settings object and its hooks map (event -> groups).
func loadHooks(path string) (*object, map[string][]json.RawMessage, []string, error) {
	o, err := readObject(path)
	if err != nil {
		return nil, nil, nil, err
	}
	hooks := map[string][]json.RawMessage{}
	var order []string
	if raw, ok := o.vals["hooks"]; ok {
		ho, err := parseObject(raw, path+": hooks")
		if err != nil {
			return nil, nil, nil, fmt.Errorf("%s: hooks: %v", path, err)
		}
		for _, ev := range ho.keys {
			var groups []json.RawMessage
			if err := json.Unmarshal(ho.vals[ev], &groups); err != nil {
				return nil, nil, nil, fmt.Errorf("%s: hooks.%s: %v", path, ev, err)
			}
			hooks[ev] = groups
			order = append(order, ev)
		}
	}
	return o, hooks, order, nil
}

func saveHooks(path string, o *object, hooks map[string][]json.RawMessage, order []string) error {
	ho := &object{vals: map[string]json.RawMessage{}}
	for _, ev := range order {
		if len(hooks[ev]) == 0 {
			continue
		}
		b, _ := json.Marshal(hooks[ev])
		ho.set(ev, b)
	}
	if len(ho.keys) == 0 {
		o.del("hooks")
	} else {
		var b bytes.Buffer
		b.WriteString("{")
		for i, k := range ho.keys {
			if i > 0 {
				b.WriteString(",")
			}
			kb, _ := json.Marshal(k)
			fmt.Fprintf(&b, "%s:%s", kb, ho.vals[k])
		}
		b.WriteString("}")
		o.set("hooks", b.Bytes())
	}
	return o.write(path)
}

// stripOurs removes wd2law hook commands from groups, dropping groups left empty.
func stripOurs(groups []json.RawMessage) (out []json.RawMessage, removed int) {
	for _, raw := range groups {
		var g map[string]json.RawMessage
		if json.Unmarshal(raw, &g) != nil {
			out = append(out, raw)
			continue
		}
		var cmds []json.RawMessage
		_ = json.Unmarshal(g["hooks"], &cmds)
		var keep []json.RawMessage
		for _, c := range cmds {
			var hc hookCmd
			if json.Unmarshal(c, &hc) == nil && strings.HasPrefix(hc.Command, HookPrefix) {
				removed++
				continue
			}
			keep = append(keep, c)
		}
		if len(keep) == len(cmds) {
			out = append(out, raw)
			continue
		}
		if len(keep) == 0 {
			continue
		}
		g["hooks"], _ = json.Marshal(keep)
		b, _ := json.Marshal(g)
		out = append(out, b)
	}
	return out, removed
}

// InstallClaudeHooks adds wd2law's hooks to Claude Code's settings.json,
// replacing any earlier wd2law entries and leaving everything else alone.
func InstallClaudeHooks(root string) (string, error) {
	path := ClaudeSettings(root)
	o, hooks, order, err := loadHooks(path)
	if err != nil {
		return path, err
	}
	for _, h := range ClaudeHooks {
		groups, _ := stripOurs(hooks[h.Event])
		g, _ := json.Marshal(hookGroup{Hooks: []hookCmd{{Type: "command", Command: h.Cmd, Timeout: 30}}})
		hooks[h.Event] = append(groups, g)
		if !contains(order, h.Event) {
			order = append(order, h.Event)
		}
	}
	return path, saveHooks(path, o, hooks, order)
}

// UninstallClaudeHooks removes wd2law's hooks; it returns how many it removed.
func UninstallClaudeHooks(root string) (int, error) {
	path := ClaudeSettings(root)
	if _, err := os.Stat(path); err != nil {
		return 0, nil
	}
	o, hooks, order, err := loadHooks(path)
	if err != nil {
		return 0, err
	}
	n := 0
	for ev, groups := range hooks {
		var k int
		hooks[ev], k = stripOurs(groups)
		n += k
	}
	if n == 0 {
		return 0, nil
	}
	return n, saveHooks(path, o, hooks, order)
}

// ClaudeHooksInstalled reports whether every wd2law hook is present.
func ClaudeHooksInstalled(root string) bool {
	_, hooks, _, err := loadHooks(ClaudeSettings(root))
	if err != nil {
		return false
	}
	for _, h := range ClaudeHooks {
		_, n := stripOurs(hooks[h.Event])
		if n == 0 {
			return false
		}
	}
	return true
}
