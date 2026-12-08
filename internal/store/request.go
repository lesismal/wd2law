package store

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// Request statuses: a requirement waits (new), is being split into tasks
// (planning), has tasks (planned), and is done once they are all done.
const (
	ReqNew      = "new"
	ReqPlanning = "planning"
	ReqPlanned  = "planned"
	ReqDone     = "done"
	ReqParked   = "parked"
	ReqRejected = "rejected"
)

// ReqStatuses lists every request status.
var ReqStatuses = []string{ReqNew, ReqPlanning, ReqPlanned, ReqDone, ReqParked, ReqRejected}

// Request priorities, highest first.
var ReqPrios = []string{"high", "normal", "low"}

// Request is requests/<ID>.md: one requirement in the queue (`wd2law want`).
type Request struct {
	Meta   `yaml:",inline"`
	Prio   string   `yaml:"prio" json:"prio"`                         // high | normal | low
	Kind   string   `yaml:"kind,omitempty" json:"kind,omitempty"`     // feature, bugfix, docs…
	Ms     string   `yaml:"ms,omitempty" json:"ms,omitempty"`         // milestone its tasks go to
	Tasks  []string `yaml:"tasks,omitempty" json:"tasks,omitempty"`   // tasks it was split into
	Source string   `yaml:"source,omitempty" json:"source,omitempty"` // who asked: a member id, or TM1/dev1
	Body   string   `yaml:"-" json:"-"`
}

// PrioRank orders priorities: high 0, normal 1, low 2.
func PrioRank(p string) int {
	for i, v := range ReqPrios {
		if v == p {
			return i
		}
	}
	return 1
}

// ReqNum is n of "Rn" (0 if malformed).
func ReqNum(id string) int {
	n, err := strconv.Atoi(strings.TrimPrefix(strings.ToUpper(id), "R"))
	if err != nil {
		return 0
	}
	return n
}

// Requests returns every request, in id order.
func (s *Store) Requests() ([]*Request, error) {
	files, _ := filepath.Glob(s.Path("requests", "R*.md"))
	var out []*Request
	for _, fn := range files {
		r := &Request{}
		body, err := readDoc(fn, r)
		if err != nil {
			return nil, err
		}
		r.Body = body
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return ReqNum(out[i].ID) < ReqNum(out[j].ID) })
	return out, nil
}

// Request loads one request.
func (s *Store) Request(id string) (*Request, error) {
	id = strings.ToUpper(id)
	r := &Request{}
	body, err := readDoc(s.Path("requests", id+".md"), r)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("request %s not found", id)
		}
		return nil, err
	}
	r.Body = body
	return r, nil
}

// SaveRequest writes a request.
func (s *Store) SaveRequest(r *Request) error {
	if s.Member {
		return ErrMemberWrite
	}
	s.touch(&r.Meta)
	return writeDoc(s.Path("requests", r.ID+".md"), r, r.Body)
}

// NextRequestID returns R1, R2, ... after the highest id taken (in records or in used).
func (s *Store) NextRequestID(used ...string) string {
	rs, _ := s.Requests()
	n := 0
	for _, r := range rs {
		n = max(n, ReqNum(r.ID))
	}
	for _, u := range used {
		n = max(n, ReqNum(u))
	}
	return fmt.Sprintf("R%d", n+1)
}
