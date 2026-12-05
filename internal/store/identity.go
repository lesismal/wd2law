package store

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Identity says who is acting, as what, and where.
type Identity struct {
	Name   string // human name (git user.name)
	Key    string // hash of git user.email, "" when unset
	Agent  string // agent name, "" when a human acts directly
	Device string // host name plus this machine's id, unique among collaborators
	Host   string // bare host name (older records used it as the device)
	Branch string
}

// Actor is "agent:<name>" or "human".
func (w Identity) Actor() string {
	if w.Agent == "" {
		return "human"
	}
	return "agent:" + w.Agent
}

// Now returns the current time. WD2LAW_NOW (RFC 3339) overrides it, for
// tests, demos and back-filling past work.
// It is expressed in the project time zone.
var Now = func() time.Time { return RawNow().In(zone) }

// RawNow is the current time in the zone it was given in (the machine's, or WD2LAW_NOW's).
func RawNow() time.Time {
	if v := os.Getenv("WD2LAW_NOW"); v != "" {
		if t, err := time.Parse(time.RFC3339, v); err == nil {
			return t
		}
	}
	return time.Now()
}

// NowStr is the current time in RFC 3339 with the project's offset.
func NowStr() string { return Now().Format(time.RFC3339) }

// Today is YYYY-MM-DD.
func Today() string { return Now().Format("2006-01-02") }

// ParseTime accepts RFC 3339 or YYYY-MM-DD.
func ParseTime(s string) (time.Time, bool) {
	if s == "" {
		return time.Time{}, false
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t, true
	}
	if t, err := time.ParseInLocation("2006-01-02", s, zone); err == nil {
		return t, true
	}
	return time.Time{}, false
}

// DetectIdentity finds the human (git), the agent (flag/env) and the device.
func DetectIdentity(dir, agentFlag string) Identity {
	w := Identity{
		Name:   gitOut(dir, "config", "user.name"),
		Key:    EmailKey(gitOut(dir, "config", "user.email")),
		Agent:  DetectAgent(agentFlag),
		Branch: gitOut(dir, "rev-parse", "--abbrev-ref", "HEAD"),
	}
	if w.Name == "" {
		w.Name = os.Getenv("USER")
	}
	if w.Name == "" {
		w.Name = "unknown"
	}
	h, _ := os.Hostname()
	w.Host = strings.TrimSuffix(strings.SplitN(h, ".", 2)[0], ".local")
	if w.Host == "" {
		w.Host = "device"
	}
	w.Device = w.Host + "-" + machineID()
	if w.Branch == "HEAD" {
		w.Branch = ""
	}
	return w
}

// EmailKey is a short, stable hash of an email address, "" for none.
func EmailKey(email string) string {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(email))
	return hex.EncodeToString(sum[:6])
}

// machineID is a random id kept in ~/.wd2law/device.json, so two machines with
// the same host name (e.g. "MacBook-Pro") stay separate devices.
func machineID() string {
	path := filepath.Join(Home(), "device.json")
	var d struct {
		ID string `json:"id"`
	}
	if b, err := os.ReadFile(path); err == nil && json.Unmarshal(b, &d) == nil && d.ID != "" {
		return d.ID
	}
	var r [2]byte
	_, _ = rand.Read(r[:])
	d.ID = hex.EncodeToString(r[:])
	b, _ := json.Marshal(d)
	_ = WriteFile(path, b)
	return d.ID
}

// agentAliases maps names agents go by to one canonical name, so the same
// agent is counted once whoever runs it.
var agentAliases = map[string]string{
	"claude": "claude-code", "claudecode": "claude-code",
	"gemini-cli": "gemini", "open-code": "opencode", "cursor-agent": "cursor",
	"pi-coding-agent": "pi", "hermes-agent": "hermes",
	"deepseek": "dsh", "deepseek-harness": "dsh", "dsh-desktop": "dsh", "deepseek-harness-desktop": "dsh",
}

// CanonicalAgent normalizes an agent name.
func CanonicalAgent(name string) string {
	n := strings.ToLower(strings.TrimSpace(name))
	if c, ok := agentAliases[n]; ok {
		return c
	}
	return n
}

// DetectAgent resolves the agent name from a flag or the environment.
func DetectAgent(flag string) string {
	if flag != "" {
		if flag == "human" || flag == "none" {
			return ""
		}
		return CanonicalAgent(flag)
	}
	if v := os.Getenv("WD2LAW_AGENT"); v != "" {
		return DetectAgent(v)
	}
	if v := os.Getenv("AI_AGENT"); v != "" {
		// e.g. "claude-code_2-1-335_agent" -> "claude-code"
		return CanonicalAgent(strings.SplitN(v, "_", 2)[0])
	}
	envs := []struct{ key, name string }{
		{"CLAUDECODE", "claude-code"},
		{"CODEX_THREAD_ID", "codex"},
		{"CODEX_SANDBOX", "codex"},
		{"CODEX_MANAGED_BY_NPM", "codex"},
		{"GEMINI_CLI", "gemini"},
		{"OPENCODE", "opencode"},
		{"CURSOR_AGENT", "cursor"},
		{"HERMES_AGENT", "hermes"},
		{"PI_CODING_AGENT", "pi"},
		{"DSH_SESSION_ID", "dsh"}, // DeepSeek Harness (CLI and Desktop) sets DSH_SHELL=1 and DSH_SESSION_ID
		{"DSH_SHELL", "dsh"},
	}
	for _, e := range envs {
		if os.Getenv(e.key) != "" {
			return e.name
		}
	}
	return ""
}

func gitOut(dir string, args ...string) string {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	b, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

var slugRe = regexp.MustCompile(`[^a-z0-9\p{Han}]+`)

// Slug makes a lowercase id-safe string.
func Slug(s string) string {
	s = slugRe.ReplaceAllString(strings.ToLower(s), "-")
	s = strings.Trim(s, "-")
	if len([]rune(s)) > 40 {
		s = strings.Trim(string([]rune(s)[:40]), "-")
	}
	if s == "" {
		s = "x"
	}
	return s
}

// MemberID returns (and registers if new) the member id for the current human.
func (s *Store) MemberID() string {
	return s.ensureHuman(s.Who.Name, s.Who.Key)
}

// AgentID returns (and registers if new) the member id for the current agent, or "".
func (s *Store) AgentID() string {
	if s.Who.Agent == "" {
		return ""
	}
	return s.ensureMember(s.Who.Agent, "agent")
}

// named reports whether m goes by name (its id, name or an alias).
func (m Member) named(name string) bool {
	if m.ID == name || strings.EqualFold(m.Name, name) {
		return true
	}
	for _, a := range m.Aliases {
		if strings.EqualFold(a, name) {
			return true
		}
	}
	return false
}

// ensureHuman finds the acting human by email key first, so one person is one
// member on every machine and two people sharing a name stay apart.
func (s *Store) ensureHuman(name, key string) string {
	ms := s.Project.Members
	if key != "" {
		for i := range ms {
			if ms[i].Kind == "human" && ms[i].Key == key {
				if !ms[i].named(name) {
					ms[i].Aliases = append(ms[i].Aliases, name)
					_ = s.SaveProject()
				}
				return ms[i].ID
			}
		}
	}
	for i := range ms {
		if ms[i].Kind != "human" || !ms[i].named(name) {
			continue
		}
		switch {
		case key == "" || ms[i].Key == key:
			return ms[i].ID
		case ms[i].Key == "":
			ms[i].Key = key // first use from a machine with an email: claim it
			_ = s.SaveProject()
			return ms[i].ID
		}
		// same name, different person: fall through to a new member
	}
	return s.addMember(name, "human", key)
}

func (s *Store) ensureMember(name, kind string) string {
	if kind == "agent" {
		name = CanonicalAgent(name)
	}
	for _, m := range s.Project.Members {
		if m.Kind == kind && m.named(name) {
			return m.ID
		}
	}
	return s.addMember(name, kind, "")
}

func (s *Store) addMember(name, kind, key string) string {
	base := Slug(name)
	if kind == "agent" {
		base = "agent:" + base
	}
	id := base
	for n := 2; ; n++ {
		taken := false
		for _, m := range s.Project.Members {
			if m.ID == id {
				taken = true
			}
		}
		if !taken {
			break
		}
		id = fmt.Sprintf("%s-%d", base, n)
	}
	s.Project.Members = append(s.Project.Members, Member{ID: id, Name: name, Kind: kind, Key: key})
	_ = s.SaveProject()
	return id
}

// ResolveMember maps a name or id given on the command line to a member id,
// registering unknown humans.
func (s *Store) ResolveMember(v string) string {
	v = strings.TrimPrefix(strings.TrimSpace(v), "@")
	if v == "" {
		return ""
	}
	if v == "me" {
		return s.MemberID()
	}
	if strings.HasPrefix(v, "agent:") {
		return s.ensureMember(strings.TrimPrefix(v, "agent:"), "agent")
	}
	return s.ensureMember(v, "human")
}

// MemberName returns a display name for an id.
func (s *Store) MemberName(id string) string {
	for _, m := range s.Project.Members {
		if m.ID == id {
			return m.Name
		}
	}
	return id
}
