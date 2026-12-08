package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/lesismal/wd2law/internal/store"
)

// claimTTL is how long a claim lasts without activity (conventions.claim_ttl, default 24h).
func claimTTL(s *store.Store) time.Duration {
	if d, err := time.ParseDuration(s.Project.Conventions["claim_ttl"]); err == nil && d > 0 {
		return d
	}
	return 24 * time.Hour
}

// sharedDir is the directory every worktree of this repository sees (inside
// the git common dir), so worktrees that have not committed .wd2law/ still see
// each other. "" outside git.
func sharedDir(s *store.Store) string {
	d := git(s.Root, "rev-parse", "--git-common-dir")
	if d == "" {
		return ""
	}
	if !filepath.IsAbs(d) {
		d = filepath.Join(s.Root, d)
	}
	return filepath.Join(d, "wd2law")
}

// sharedClaimsPath is the claims file every worktree sees. "" outside git.
func sharedClaimsPath(s *store.Store) string {
	if d := sharedDir(s); d != "" {
		return filepath.Join(d, "claims.json")
	}
	return ""
}

// lockShared serializes the worktrees' read-check-write of the shared files
// (claims, session ids). Hold it from reading the claims to writing them back.
// Reentrant within the process; a no-op outside git.
func lockShared(s *store.Store) (func(), error) {
	d := sharedDir(s)
	if d == "" {
		return func() {}, nil
	}
	return store.Lock(filepath.Join(d, "shared.lock"))
}

// sharedSessionsPath lists the session ids started in any worktree.
func sharedSessionsPath(s *store.Store) string {
	if d := sharedDir(s); d != "" {
		return filepath.Join(d, "sessions.json")
	}
	return ""
}

// newSessionID returns a session id no worktree of this repository has used:
// S<yyyymmdd-hhmmss> of now, moved on a second at a time while it is taken.
// Call it with lockShared held.
func newSessionID(s *store.Store) string {
	var used []string
	p := sharedSessionsPath(s)
	if p != "" {
		if b, err := os.ReadFile(p); err == nil {
			_ = json.Unmarshal(b, &used)
		}
	}
	taken := map[string]bool{}
	for _, id := range used {
		taken[id] = true
	}
	if all, err := s.Sessions(true); err == nil {
		for _, x := range all {
			taken[x.ID] = true
		}
	}
	at := store.Now()
	id := "S" + at.Format(store.SessionIDLayout)
	for taken[id] {
		at = at.Add(time.Second)
		id = "S" + at.Format(store.SessionIDLayout)
	}
	if p != "" {
		// a collision needs ids from about the same time; keep a week's worth
		cut := "S" + store.Now().AddDate(0, 0, -7).Format(store.SessionIDLayout)
		keep := []string{id}
		for _, u := range used {
			if u >= cut {
				keep = append(keep, u)
			}
		}
		sort.Strings(keep)
		b, _ := json.MarshalIndent(keep, "", "  ")
		_ = store.WriteFileRaw(p, b)
	}
	return id
}

func loadSharedClaims(s *store.Store) map[string]store.Claim {
	m := map[string]store.Claim{}
	if p := sharedClaimsPath(s); p != "" {
		if b, err := os.ReadFile(p); err == nil {
			_ = json.Unmarshal(b, &m)
		}
	}
	return m
}

func saveSharedClaims(s *store.Store, m map[string]store.Claim) {
	p := sharedClaimsPath(s)
	if p == "" {
		return
	}
	b, _ := json.MarshalIndent(m, "", "  ")
	// raw write: this file is local to the machine, outside .wd2law/
	_ = store.WriteFileRaw(p, b)
}

// mineClaim reports whether a claim is held by a session of this checkout
// (each clone and worktree keeps its own sessions in local/).
func mineClaim(s *store.Store, c *store.Claim) bool {
	return s.Here(c.Session)
}

// claimAlive reports whether a claim still holds: its session is open and active within the TTL.
func claimAlive(s *store.Store, c *store.Claim) bool {
	if c == nil || c.Session == "" {
		return false
	}
	last, _ := store.ParseTime(c.At)
	if x, err := s.Session(c.Session); err == nil {
		if x.Archived || x.Status == store.SessClosed {
			return false
		}
		if t, ok := store.ParseTime(x.UpdatedAt); ok && t.After(last) {
			last = t
		}
	}
	return store.Now().Sub(last) < claimTTL(s)
}

// activeClaim is the live claim on a task, from its file or the shared claims.
func activeClaim(s *store.Store, t *store.Task, shared map[string]store.Claim) *store.Claim {
	var best *store.Claim
	cands := []*store.Claim{t.Claim}
	if c, ok := shared[t.ID]; ok {
		cands = append(cands, &c)
	}
	for _, c := range cands {
		if !claimAlive(s, c) {
			continue
		}
		if best == nil || c.At > best.At {
			best = c
		}
	}
	return best
}

// othersClaim is a live claim on t held by a session of another checkout.
func othersClaim(s *store.Store, t *store.Task, shared map[string]store.Claim) *store.Claim {
	if c := activeClaim(s, t, shared); c != nil && !mineClaim(s, c) {
		return c
	}
	return nil
}

func claimDesc(c *store.Claim) string {
	out := fmt.Sprintf("%s (%s)", c.By, c.Actor)
	if c.Branch != "" {
		out += " [" + c.Branch + "]"
	}
	return out + ", session " + c.Session + " since " + short(c.At)
}

// claimTasks claims tasks for a session in the task files and the shared claims.
func claimTasks(s *store.Store, x *store.Session, ids []string) {
	if unlock, err := lockShared(s); err == nil {
		defer unlock()
	}
	shared := loadSharedClaims(s)
	for _, id := range ids {
		t, err := s.Task(id)
		if err != nil || t.Status == store.TaskDone || t.Status == store.TaskDropped {
			continue
		}
		c := store.Claim{By: s.MemberID(), Actor: s.Who.Actor(), Branch: s.Who.Branch, Session: x.ID, At: store.NowStr()}
		if o := t.Claim; o == nil || o.Session != c.Session || o.Branch != c.Branch || o.Actor != c.Actor {
			t.Claim = &c // the task file changes only when the holder does; activity is read from the session
			_ = s.SaveTask(t)
		}
		shared[t.ID] = c
	}
	saveSharedClaims(s, shared)
}

// releaseClaims drops a session's claims (sessionID "" drops any claim on the tasks).
func releaseClaims(s *store.Store, sessionID string, ids []string) {
	if unlock, err := lockShared(s); err == nil {
		defer unlock()
	}
	shared := loadSharedClaims(s)
	changed := false
	for _, id := range ids {
		if c, ok := shared[id]; ok && (sessionID == "" || c.Session == sessionID) {
			delete(shared, id)
			changed = true
		}
		t, err := s.Task(id)
		if err != nil || t.Claim == nil || (sessionID != "" && t.Claim.Session != sessionID) {
			continue
		}
		t.Claim = nil
		_ = s.SaveTask(t)
	}
	if changed {
		saveSharedClaims(s, shared)
	}
}

// elsewhere lists live shared claims whose sessions this checkout does not know (other worktrees).
func elsewhere(s *store.Store) []store.Claim {
	var out []store.Claim
	for id, c := range loadSharedClaims(s) {
		c := c
		if _, err := s.Session(c.Session); err == nil || mineClaim(s, &c) || !claimAlive(s, &c) {
			continue
		}
		c.Task = id
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Task < out[j].Task })
	return out
}
