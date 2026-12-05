package store

import (
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

// Identity says who is acting, as what, and where.
type Identity struct {
	Name   string // human name (git user.name)
	Agent  string // agent name, "" when a human acts directly
	Device string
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
var Now = func() time.Time {
	if v := os.Getenv("WD2LAW_NOW"); v != "" {
		if t, err := time.Parse(time.RFC3339, v); err == nil {
			return t
		}
	}
	return time.Now()
}

// NowStr is the current time in RFC 3339 with the local offset.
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
	if t, err := time.ParseInLocation("2006-01-02", s, time.Local); err == nil {
		return t, true
	}
	return time.Time{}, false
}

// DetectIdentity finds the human (git), the agent (flag/env) and the device.
func DetectIdentity(dir, agentFlag string) Identity {
	w := Identity{
		Name:   gitOut(dir, "config", "user.name"),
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
	w.Device = strings.TrimSuffix(strings.SplitN(h, ".", 2)[0], ".local")
	if w.Branch == "HEAD" {
		w.Branch = ""
	}
	return w
}

// DetectAgent resolves the agent name from a flag or the environment.
func DetectAgent(flag string) string {
	if flag != "" {
		if flag == "human" || flag == "none" {
			return ""
		}
		return flag
	}
	if v := os.Getenv("WD2LAW_AGENT"); v != "" {
		return DetectAgent(v)
	}
	if v := os.Getenv("AI_AGENT"); v != "" {
		// e.g. "claude-code_2-1-335_agent" -> "claude-code"
		return strings.SplitN(v, "_", 2)[0]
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
	return s.ensureMember(s.Who.Name, "human")
}

// AgentID returns (and registers if new) the member id for the current agent, or "".
func (s *Store) AgentID() string {
	if s.Who.Agent == "" {
		return ""
	}
	return s.ensureMember(s.Who.Agent, "agent")
}

func (s *Store) ensureMember(name, kind string) string {
	for _, m := range s.Project.Members {
		if m.Kind == kind && (strings.EqualFold(m.Name, name) || m.ID == name) {
			return m.ID
		}
	}
	id := Slug(name)
	if kind == "agent" {
		id = "agent:" + id
	}
	s.Project.Members = append(s.Project.Members, Member{ID: id, Name: name, Kind: kind})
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
