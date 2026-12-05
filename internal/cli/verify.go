package cli

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/lesismal/wd2law/internal/store"
)

// verifyOn reports whether `done` gates on build/test and acceptance criteria.
func verifyOn(s *store.Store) bool {
	v := strings.ToLower(strings.TrimSpace(s.Project.Conventions["verify"]))
	return v == "true" || v == "yes" || v == "on" || v == "1"
}

// verifyResult is what one verify run found.
type verifyResult struct {
	Steps    []string // "build ok", "test ok"
	Failed   string   // name of the failing step, "" when all passed
	Command  string
	Output   string // tail of the failing step's output
	Duration time.Duration
}

func (r verifyResult) meta() map[string]string {
	m := map[string]string{"verify": strings.Join(r.Steps, ","), "verify_ms": strconv.FormatInt(r.Duration.Milliseconds(), 10)}
	if r.Failed != "" {
		m["verify_failed"] = r.Failed
	}
	return m
}

// runVerify runs conventions.build then conventions.test (those that are set).
func runVerify(s *store.Store) verifyResult {
	timeout := 10 * time.Minute
	if v := s.Project.Conventions["verify_timeout"]; v != "" {
		if d, err := time.ParseDuration(v); err == nil && d > 0 {
			timeout = d
		}
	}
	var r verifyResult
	start := time.Now()
	for _, step := range []string{"build", "test"} {
		cmdline := strings.TrimSpace(s.Project.Conventions[step])
		if cmdline == "" {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		var cmd *exec.Cmd
		if runtime.GOOS == "windows" {
			cmd = exec.CommandContext(ctx, "cmd", "/C", cmdline)
		} else {
			cmd = exec.CommandContext(ctx, "sh", "-c", cmdline)
		}
		cmd.Dir = s.Root
		var buf bytes.Buffer
		cmd.Stdout, cmd.Stderr = &buf, &buf
		err := cmd.Run()
		timedOut := ctx.Err() == context.DeadlineExceeded
		cancel()
		if err != nil {
			r.Steps = append(r.Steps, step+" fail")
			r.Failed, r.Command = step, cmdline
			r.Output = tailLines(buf.String(), 20)
			if timedOut {
				r.Output += fmt.Sprintf("\n(timed out after %s; set conventions.verify_timeout)", timeout)
			}
			break
		}
		r.Steps = append(r.Steps, step+" ok")
	}
	r.Duration = time.Since(start)
	return r
}

func tailLines(s string, n int) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}

// acceptItems returns a task's acceptance criteria, one per bullet.
func acceptItems(t *store.Task) []string {
	lines := strings.Split(t.Body, "\n")
	var out []string
	in := false
	for _, l := range lines {
		if strings.HasPrefix(l, "#") {
			h := strings.TrimSpace(strings.TrimLeft(l, "#"))
			in = h == "Acceptance" || h == "验收标准"
			continue
		}
		if !in {
			continue
		}
		if x := strings.TrimSpace(l); strings.HasPrefix(x, "- ") || strings.HasPrefix(x, "* ") {
			out = append(out, strings.TrimSpace(x[2:]))
		}
	}
	return out
}

// parseCheck turns --check "1,3" or "all" into the set of satisfied items (1-based).
func parseCheck(vals []string, n int) (map[int]bool, error) {
	got := map[int]bool{}
	for _, v := range vals {
		if strings.EqualFold(v, "all") {
			for i := 1; i <= n; i++ {
				got[i] = true
			}
			continue
		}
		k, err := strconv.Atoi(v)
		if err != nil || k < 1 || k > n {
			return nil, badUsage("--check %q: want all or numbers 1..%d", v, n)
		}
		got[k] = true
	}
	return got, nil
}
