package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
)

// Home is the global wd2law directory (~/.wd2law, or $WD2LAW_HOME).
func Home() string {
	if h := os.Getenv("WD2LAW_HOME"); h != "" {
		return h
	}
	h, _ := os.UserHomeDir()
	return filepath.Join(h, ".wd2law")
}

// RegEntry is one registered project.
type RegEntry struct {
	Name string `json:"name"`
	Root string `json:"root"`
	Seen string `json:"seen"`
}

// Registry lists registered projects that still exist.
func Registry() []RegEntry {
	var list []RegEntry
	b, err := os.ReadFile(filepath.Join(Home(), "projects.json"))
	if err == nil {
		_ = json.Unmarshal(b, &list)
	}
	var out []RegEntry
	for _, e := range list {
		if _, err := os.Stat(filepath.Join(e.Root, DirName, "project.yaml")); err == nil {
			out = append(out, e)
		}
	}
	return out
}

// Register adds or refreshes a project in the global registry.
func Register(name, root string) error {
	list := Registry()
	found := false
	for i := range list {
		if list[i].Root == root {
			list[i].Name, list[i].Seen = name, NowStr()
			found = true
		}
	}
	if !found {
		list = append(list, RegEntry{Name: name, Root: root, Seen: NowStr()})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
	b, _ := json.MarshalIndent(list, "", "  ")
	return WriteFile(filepath.Join(Home(), "projects.json"), b)
}
