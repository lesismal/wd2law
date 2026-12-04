package rules

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUpsertRemove(t *testing.T) {
	p := filepath.Join(t.TempDir(), "CLAUDE.md")
	os.WriteFile(p, []byte("# Mine\n\nkeep me\n"), 0o644)
	if ch, err := Upsert(p, "rule A"); err != nil || !ch {
		t.Fatal(ch, err)
	}
	if ch, _ := Upsert(p, "rule A"); ch {
		t.Fatal("second upsert should be a no-op")
	}
	Upsert(p, "rule B")
	b, _ := os.ReadFile(p)
	s := string(b)
	if !strings.HasPrefix(s, "# Mine\n\nkeep me\n\n"+Begin) || strings.Contains(s, "rule A") || strings.Count(s, Begin) != 1 {
		t.Fatalf("%q", s)
	}
	Remove(p)
	b, _ = os.ReadFile(p)
	if string(b) != "# Mine\n\nkeep me\n" {
		t.Fatalf("%q", b)
	}
	q := filepath.Join(t.TempDir(), "AGENTS.md")
	Upsert(q, "x")
	Remove(q)
	if _, err := os.Stat(q); !os.IsNotExist(err) {
		t.Fatal("file holding only the block should be deleted")
	}
}
