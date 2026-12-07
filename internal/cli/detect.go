package cli

import (
	"bufio"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Detected is what a scan of an existing project found.
type Detected struct {
	Name     string            `json:"name"`
	Type     string            `json:"type"`
	Stack    []string          `json:"stack"`
	Conv     map[string]string `json:"conventions"`
	Remote   string            `json:"remote,omitempty"`
	Commits  string            `json:"commits,omitempty"`
	First    string            `json:"first_commit,omitempty"`
	Readme   string            `json:"readme_title,omitempty"`
	Rules    []string          `json:"rules_files,omitempty"`
	TODOs    int               `json:"todo_comments"`
	Empty    bool              `json:"empty"`
	Language string            `json:"language"`
	// History, for joining a project midway (`wd2law plan draft`).
	Tags      int      `json:"tags"`
	LatestTag string   `json:"latest_tag,omitempty"`
	TagDate   string   `json:"latest_tag_date,omitempty"`
	Authors   []Author `json:"authors"`
	PlanDocs  []string `json:"plan_docs"`
	GitHub    string   `json:"github,omitempty"`
}

func exists(root string, names ...string) bool {
	for _, n := range names {
		if _, err := os.Stat(filepath.Join(root, n)); err == nil {
			return true
		}
	}
	return false
}

func git(root string, args ...string) string {
	cmd := exec.Command("git", args...)
	cmd.Dir = root
	b, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// detect scans root for languages, conventions and history.
func detect(root string) Detected {
	d := Detected{Name: filepath.Base(root), Conv: map[string]string{}, Language: "en"}
	add := func(s string) {
		for _, x := range d.Stack {
			if x == s {
				return
			}
		}
		d.Stack = append(d.Stack, s)
	}
	pkgJSON := ""
	if b, err := os.ReadFile(filepath.Join(root, "package.json")); err == nil {
		pkgJSON = string(b)
	}
	switch {
	case exists(root, "go.mod", "go.work"):
		add("go")
		d.Conv["test"] = "go test ./..."
		d.Conv["build"] = "go build ./..."
	case exists(root, "Cargo.toml"):
		add("rust")
		d.Conv["test"] = "cargo test"
		d.Conv["build"] = "cargo build"
	case pkgJSON != "":
		add("node")
		d.Conv["test"] = "npm test"
		if strings.Contains(pkgJSON, `"build"`) {
			d.Conv["build"] = "npm run build"
		}
	case exists(root, "pyproject.toml", "requirements.txt", "setup.py"):
		add("python")
		d.Conv["test"] = "pytest"
	case exists(root, "pom.xml"):
		add("java")
		d.Conv["test"] = "mvn test"
	case exists(root, "build.gradle", "build.gradle.kts"):
		add("java")
		d.Conv["test"] = "./gradlew test"
	}
	for _, fw := range []string{"react", "vue", "svelte", "next", "nuxt", "angular"} {
		if strings.Contains(pkgJSON, `"`+fw+`"`) || strings.Contains(pkgJSON, `"@`+fw) {
			add(fw)
		}
	}
	if exists(root, "Dockerfile", "docker-compose.yml", "compose.yaml") {
		add("docker")
	}
	if exists(root, "Makefile") {
		if _, ok := d.Conv["build"]; !ok {
			d.Conv["build"] = "make"
		}
	}

	// project type
	goMods, _ := filepath.Glob(filepath.Join(root, "*", "go.mod"))
	switch {
	case exists(root, "go.work", "pnpm-workspace.yaml", "lerna.json", "nx.json", "turbo.json") || len(goMods) > 1 || strings.Contains(pkgJSON, `"workspaces"`):
		d.Type = "monorepo"
	case hasAny(d.Stack, "react", "vue", "svelte", "next", "nuxt", "angular"):
		d.Type = "web-app"
	case exists(root, "mkdocs.yml", "docusaurus.config.js", "book.toml", "_config.yml") && !hasAny(d.Stack, "go", "rust", "node", "python", "java"):
		d.Type = "docs"
	case exists(root, "cmd") || exists(root, "main.go") && !exists(root, "Dockerfile"):
		d.Type = "cli"
	case exists(root, "Dockerfile", "docker-compose.yml", "compose.yaml", "deploy", "k8s"):
		d.Type = "service"
	case len(d.Stack) > 0:
		d.Type = "library"
	default:
		d.Type = "generic"
	}

	if br := git(root, "symbolic-ref", "--short", "refs/remotes/origin/HEAD"); br != "" {
		d.Conv["branch"] = strings.TrimPrefix(br, "origin/")
	} else if br := git(root, "rev-parse", "--abbrev-ref", "HEAD"); br != "" && br != "HEAD" {
		d.Conv["branch"] = br
	}
	d.Remote = git(root, "remote", "get-url", "origin")
	d.Commits = git(root, "rev-list", "--count", "HEAD")
	if first := git(root, "log", "--reverse", "--format=%as", "--max-parents=0"); first != "" {
		d.First = strings.SplitN(first, "\n", 2)[0]
	}
	for _, n := range []string{"README.md", "readme.md", "README"} {
		f, err := os.Open(filepath.Join(root, n))
		if err != nil {
			continue
		}
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if strings.HasPrefix(line, "# ") {
				d.Readme = strings.TrimPrefix(line, "# ")
				break
			}
		}
		f.Close()
		break
	}
	for _, n := range []string{"CLAUDE.md", "AGENTS.md", "GEMINI.md", ".cursorrules"} {
		if exists(root, n) {
			d.Rules = append(d.Rules, n)
		}
	}
	if out := git(root, "grep", "-c", "-I", "-E", "TODO|FIXME"); out != "" {
		for _, line := range strings.Split(out, "\n") {
			if i := strings.LastIndexByte(line, ':'); i >= 0 {
				var n int
				for _, c := range line[i+1:] {
					n = n*10 + int(c-'0')
				}
				d.TODOs += n
			}
		}
	}
	tags := repoTags(root)
	d.Tags = len(tags)
	if len(tags) > 0 {
		t := tags[len(tags)-1]
		d.LatestTag, d.TagDate = t.Name, t.Time.Format("2006-01-02")
	}
	d.Authors = repoAuthors(root)
	if d.Authors == nil {
		d.Authors = []Author{}
	}
	d.PlanDocs = planDocs(root)
	if d.PlanDocs == nil {
		d.PlanDocs = []string{}
	}
	d.GitHub = githubRepo(d.Remote)
	entries, _ := os.ReadDir(root)
	d.Empty = true
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), ".") {
			d.Empty = false
			break
		}
	}
	return d
}

func hasAny(list []string, vs ...string) bool {
	for _, v := range vs {
		for _, x := range list {
			if x == v {
				return true
			}
		}
	}
	return false
}
