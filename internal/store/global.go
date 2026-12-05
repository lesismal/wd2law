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
	Name    string `json:"name"`
	Root    string `json:"root"`
	Seen    string `json:"seen"`
	Missing bool   `json:"missing,omitempty"` // computed: the directory or its .wd2law is gone
}

func registryPath() string { return filepath.Join(Home(), "projects.json") }

// RegistryAll lists every registered project, marking the ones that no longer exist.
func RegistryAll() []RegEntry {
	var list []RegEntry
	if b, err := os.ReadFile(registryPath()); err == nil {
		_ = json.Unmarshal(b, &list)
	}
	for i := range list {
		_, err := os.Stat(filepath.Join(list[i].Root, DirName, "project.yaml"))
		list[i].Missing = err != nil
	}
	return list
}

// Registry lists registered projects that still exist.
func Registry() []RegEntry {
	var out []RegEntry
	for _, e := range RegistryAll() {
		if !e.Missing {
			out = append(out, e)
		}
	}
	return out
}

// Registered reports whether root is in the registry.
func Registered(root string) bool {
	for _, e := range RegistryAll() {
		if e.Root == root {
			return true
		}
	}
	return false
}

// Register adds or refreshes a project in the global registry.
func Register(name, root string) error {
	list := RegistryAll()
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
	return saveRegistry(list)
}

// Unregister removes the entries for which drop returns true and returns them.
func Unregister(drop func(RegEntry) bool) ([]RegEntry, error) {
	var keep, gone []RegEntry
	for _, e := range RegistryAll() {
		if drop(e) {
			gone = append(gone, e)
		} else {
			keep = append(keep, e)
		}
	}
	if len(gone) == 0 {
		return nil, nil
	}
	return gone, saveRegistry(keep)
}

func saveRegistry(list []RegEntry) error {
	for i := range list {
		list[i].Missing = false
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].Name != list[j].Name {
			return list[i].Name < list[j].Name
		}
		return list[i].Root < list[j].Root
	})
	if list == nil {
		list = []RegEntry{}
	}
	b, _ := json.MarshalIndent(list, "", "  ")
	return WriteFile(registryPath(), b)
}
