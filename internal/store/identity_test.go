package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func newStore(t *testing.T) *Store {
	t.Helper()
	t.Setenv("WD2LAW_HOME", filepath.Join(t.TempDir(), "home"))
	root := t.TempDir()
	p := &Project{SchemaVersion: SchemaVersion, Name: "x", Type: "cli", Language: "en", Timezone: "+08:00",
		CreatedAt: "2026-12-01T00:00:00+08:00"}
	if err := WriteFile(filepath.Join(root, DirName, "project.yaml"), MarshalYAML(p)); err != nil {
		t.Fatal(err)
	}
	s, err := OpenRoot(root, Identity{})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestMembersAcrossMachines(t *testing.T) {
	s := newStore(t)
	alice := EmailKey("Alice@Example.com ")
	if alice != EmailKey("alice@example.com") || len(alice) != 12 || EmailKey("") != "" {
		t.Fatalf("email key %q", alice)
	}
	// alice on her laptop, then on a desktop where git user.name differs
	s.Who = Identity{Name: "Alice", Key: alice}
	a1 := s.MemberID()
	s.Who = Identity{Name: "alice.w", Key: alice}
	if a2 := s.MemberID(); a2 != a1 {
		t.Fatalf("same email, two members: %s %s", a1, a2)
	}
	// another Alice (different email) is a different member
	s.Who = Identity{Name: "Alice", Key: EmailKey("alice@other.org")}
	if a3 := s.MemberID(); a3 == a1 || !strings.HasPrefix(a3, "alice-") {
		t.Fatalf("namesake merged: %s %s", a1, a3)
	}
	// a member added by name before anyone with an email acted is claimed on first use
	bob := s.ResolveMember("Bob")
	s.Who = Identity{Name: "Bob", Key: EmailKey("bob@example.com")}
	if got := s.MemberID(); got != bob {
		t.Fatalf("claim: %s want %s", got, bob)
	}
	// reloaded from disk: keys and aliases persist, emails are never written
	s2, _ := OpenRoot(s.Root, Identity{Name: "alice.w", Key: alice})
	if s2.MemberID() != a1 {
		t.Fatal("alias lost")
	}
	b := string(MarshalYAML(s2.Project))
	if strings.Contains(b, "example.com") || !strings.Contains(b, "aliases:") {
		t.Fatalf("project.yaml:\n%s", b)
	}
	// agents: aliases collapse to one member
	s.Who = Identity{Agent: CanonicalAgent("claude")}
	c1 := s.AgentID()
	if c1 != "agent:claude-code" || s.ResolveMember("agent:Claude-Code") != c1 || CanonicalAgent("DeepSeek-Harness-Desktop") != "dsh" {
		t.Fatalf("agent ids %s", c1)
	}
}

func TestNoMachineIdentity(t *testing.T) {
	t.Setenv("WD2LAW_HOME", filepath.Join(t.TempDir(), "home"))
	h, _ := os.Hostname()
	w := DetectIdentity(t.TempDir(), "")
	if b, _ := json.Marshal(w); h != "" && strings.Contains(string(b), h) {
		t.Fatalf("identity carries the host name: %s", b)
	}
	// sessions belong to the checkout that ran them, not to a machine name
	s := newStore(t)
	s.SetCurrentSession("S1")
	s.SetCurrentSession("S2")
	s.SetCurrentSession("")
	if !s.Here("S1") || !s.Here("S2") || s.Here("S3") || s.Here("") {
		t.Fatal("checkout session history")
	}
}

func TestProjectZone(t *testing.T) {
	defer SetZone(time.Local)
	s := newStore(t)
	_ = s
	// a collaborator in Los Angeles at 20:00 on Dec 1 is already Dec 2 in the project zone (+08:00)
	t.Setenv("WD2LAW_NOW", "2026-12-01T20:00:00-08:00")
	if Today() != "2026-12-02" || !strings.HasSuffix(NowStr(), "+08:00") {
		t.Fatalf("today %s now %s", Today(), NowStr())
	}
	if d, _ := ParseTime("2026-12-02"); d.Format(time.RFC3339) != "2026-12-02T00:00:00+08:00" {
		t.Fatalf("date parsed in %v", d)
	}
	for name, want := range map[string]string{"": "+08:00", "UTC": "UTC", "+05:30": "+05:30", "Asia/Tokyo": "Asia/Tokyo"} {
		l, err := LoadZone(name, "2026-12-01T00:00:00+08:00")
		if err != nil || l.String() != want {
			t.Errorf("LoadZone(%q) = %v %v", name, l, err)
		}
	}
	if _, err := LoadZone("Mars/Base", ""); err == nil {
		t.Error("bad zone accepted")
	}
	if n := ZoneName(time.Date(2026, 1, 1, 0, 0, 0, 0, time.FixedZone("", 9*3600))); n != "+09:00" {
		t.Errorf("ZoneName %s", n)
	}
}
