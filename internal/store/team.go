package store

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// Team statuses.
const (
	TeamRunning = "running"
	TeamClosed  = "closed"
)

// Team is teams/<ID>.md: a lead session's team, written only by the lead.
type Team struct {
	Meta     `yaml:",inline"`
	Lead     string       `yaml:"lead" json:"lead"` // the lead's session
	Mode     string       `yaml:"mode" json:"mode"` // router | team
	Pipeline []string     `yaml:"pipeline" json:"pipeline"`
	Branch   string       `yaml:"branch" json:"branch"` // integration branch
	Scope    []string     `yaml:"scope,omitempty" json:"scope,omitempty"`
	Auto     bool         `yaml:"auto,omitempty" json:"auto,omitempty"`
	Members  []TeamMember `yaml:"members,omitempty" json:"members,omitempty"`
	Body     string       `yaml:"-" json:"-"`
}

// TeamMember is one member of a team.
type TeamMember struct {
	ID       string   `yaml:"id" json:"id"`
	Role     string   `yaml:"role" json:"role"`
	Agent    string   `yaml:"agent,omitempty" json:"agent,omitempty"`
	Model    string   `yaml:"model,omitempty" json:"model,omitempty"`
	Launch   string   `yaml:"launch,omitempty" json:"launch,omitempty"` // self (wd2law starts it) | host (the lead's agent does)
	Branch   string   `yaml:"branch,omitempty" json:"branch,omitempty"`
	Worktree string   `yaml:"worktree,omitempty" json:"worktree,omitempty"`
	Sessions []string `yaml:"sessions,omitempty" json:"sessions,omitempty"`
	Status   string   `yaml:"status,omitempty" json:"status,omitempty"`
}

// Teams returns every team record, in id order.
func (s *Store) Teams() ([]*Team, error) {
	files, _ := filepath.Glob(s.Path("teams", "TM*.md"))
	var out []*Team
	for _, fn := range files {
		t := &Team{}
		body, err := readDoc(fn, t)
		if err != nil {
			return nil, err
		}
		t.Body = body
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool { return TeamNum(out[i].ID) < TeamNum(out[j].ID) })
	return out, nil
}

// Team loads one team record.
func (s *Store) Team(id string) (*Team, error) {
	t := &Team{}
	body, err := readDoc(s.Path("teams", strings.ToUpper(id)+".md"), t)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("team %s not found", id)
		}
		return nil, err
	}
	t.Body = body
	return t, nil
}

// SaveTeam writes a team record.
func (s *Store) SaveTeam(t *Team) error {
	if s.Member {
		return ErrMemberWrite
	}
	s.touch(&t.Meta)
	return writeDoc(s.Path("teams", t.ID+".md"), t, t.Body)
}

// TeamNum is n of "TMn" (0 if malformed).
func TeamNum(id string) int {
	n, _ := strconv.Atoi(strings.TrimPrefix(strings.ToUpper(id), "TM"))
	return n
}
