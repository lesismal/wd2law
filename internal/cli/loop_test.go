package cli

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/lesismal/wd2law/internal/store"
)

// waitTurns waits until no agent the loop launched still runs (the fake
// launch command exits at once, but it must also be reaped).
func waitTurns(t *testing.T, h *harness, id string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		lt, err := loadLive(h.store(), id)
		if err != nil {
			t.Fatal(err)
		}
		if runningCount(lt) == 0 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("launched agents never exited")
}

func live(t *testing.T, h *harness, id string) *liveTeam {
	t.Helper()
	lt, err := loadLive(h.store(), id)
	if err != nil {
		t.Fatal(err)
	}
	return lt
}

func want(t *testing.T, out string, subs ...string) {
	t.Helper()
	for _, s := range subs {
		if !strings.Contains(out, s) {
			t.Fatalf("missing %q in:\n%s", s, out)
		}
	}
}

func TestLoop(t *testing.T) {
	pollEvery = 10 * time.Millisecond
	h, marker, main := newTeamRepo(t, "verify=false", "team_crash_limit=2")
	wt := filepath.Join(filepath.Dir(h.root), "wt")

	// requirements: one recorded here and split into a task
	out := h.run("2026-12-08T09:30", "want", "CSV export", "--prio", "high")
	want(t, out, "R1 [new] high · CSV export", "want link R1")
	h.run("2026-12-08T09:31", "want", "link", "R1", "M0-T01")
	if tk, _ := h.store().Task("M0-T01"); tk.Req != "R1" {
		t.Fatalf("task req = %q", tk.Req)
	}

	// the first tick creates the team on loop/TM1, takes in R1's task, staffs impl and starts it
	out = h.run("2026-12-08T10:00", "loop", "M0-T02", "--once")
	want(t, out, "team TM1", "took in M0-T01", "added dev1 (impl")
	if br := h.git("rev-parse", "--abbrev-ref", "HEAD"); br != "loop/TM1" {
		t.Fatalf("lead on %s", br)
	}
	waitFor(t, marker, "dev1")
	waitTurns(t, h, "TM1")
	lt := live(t, h, "TM1")
	if !lt.Open || lt.Base != main || lt.Loop == nil || lt.Loop.PID != 0 {
		t.Fatalf("loop state: open %v base %q loop %+v", lt.Open, lt.Base, lt.Loop)
	}
	if b, _ := os.ReadFile(filepath.Join(liveDir(h.store(), "TM1"), "briefs", "dev1.md")); !strings.Contains(string(b), "one task stage") {
		t.Fatalf("loop brief: %s", b)
	}

	// dev1's turn: join, commit, hand on, and stop
	dev := filepath.Join(wt, "TM1-dev1")
	out = h.runAt(dev, "2026-12-08T10:01", "team", "join", "TM1", "dev1")
	want(t, out, "task M0-T01 [impl]")
	commitFile(t, dev, "csv.txt", "csv\n", "csv export")
	out = h.runAt(dev, "2026-12-08T10:05", "done", "csv export", "--check", "all")
	want(t, out, "M0-T01 impl → review", "this turn is done: stop now")
	// a member asks for a requirement: queued for the lead
	out = h.runAt(dev, "2026-12-08T10:06", "want", "quote CSV fields")
	want(t, out, "R2 [normal] quote CSV fields", "queued for the lead")

	// next tick: dev1's turn counted as progress; R2 recorded; review staffed; dev1 relaunched for M0-T02
	out = h.run("2026-12-08T10:10", "loop", "--once")
	want(t, out, "R2 recorded (from TM1/dev1)", "added rev1 (review", "started dev1 (impl M0-T02)")
	if r, err := h.store().Request("R2"); err != nil || r.Source != "TM1/dev1" || r.Status != store.ReqNew {
		t.Fatalf("R2 = %+v %v", r, err)
	}
	waitTurns(t, h, "TM1")
	if m := live(t, h, "TM1").member("dev1"); m.Fails != 0 || m.Launches != 2 {
		t.Fatalf("dev1 fails %d launches %d", m.Fails, m.Launches)
	}

	// rev1 approves: the task waits to merge
	rev := filepath.Join(wt, "TM1-rev1")
	h.runAt(rev, "2026-12-08T10:12", "team", "join", "TM1", "rev1")
	out = h.runAt(rev, "2026-12-08T10:15", "done", "looks good")
	want(t, out, "→ merge", "this turn is done")

	// the loop merges it into loop/TM1; dev1's second turn did nothing: retry later
	out = h.run("2026-12-08T10:20", "loop", "--once")
	want(t, out, "M0-T01 merged into loop/TM1", "dev1: turn ended without progress", "R1 done")
	if n := h.git("rev-list", "--count", "--merges", "loop/TM1"); n != "1" {
		t.Fatalf("merges on loop/TM1 = %s", n)
	}
	if n := h.git("rev-list", "--count", main+"..loop/TM1"); n == "0" {
		t.Fatal("nothing on loop/TM1")
	}
	if r, _ := h.store().Request("R1"); r.Status != store.ReqDone {
		t.Fatalf("R1 = %s", r.Status)
	}
	if m := live(t, h, "TM1").member("dev1"); m.Fails != 1 || m.Retry == "" {
		t.Fatalf("dev1 after a failed turn: fails %d retry %q", m.Fails, m.Retry)
	}
	// before the retry time nothing is started; after it, dev1 runs again and fails again: halted
	out = h.run("2026-12-08T10:20", "loop", "--once")
	if strings.Contains(out, "started") {
		t.Fatalf("relaunched before retry: %s", out)
	}
	h.run("2026-12-08T10:22", "loop", "--once")
	waitTurns(t, h, "TM1")
	out = h.run("2026-12-08T10:30", "loop", "--once")
	want(t, out, "dev1 halted after 2 failed turns; M0-T02 is free again")
	lt = live(t, h, "TM1")
	if m := lt.member("dev1"); m.Status != "stopped" || lt.Loop.Halted["impl"] == "" {
		t.Fatalf("dev1 %s halted %v", m.Status, lt.Loop.Halted)
	}
	if o := lt.task("M0-T02").Owners["impl"]; o != "" {
		t.Fatalf("M0-T02 still owned by %s", o)
	}
	if out = h.run("2026-12-08T10:31", "loop", "--once"); strings.Contains(out, "added") {
		t.Fatalf("staffed a halted role: %s", out)
	}
	if turns := readTurns(h.store(), "TM1"); len(turns) < 4 {
		t.Fatalf("turns = %+v", turns)
	}
	out = h.run("2026-12-08T10:32", "loop", "status")
	want(t, out, "loop TM1", "1/2 tasks merged", "requests: new 1 · done 1", "dev1", "⚠ impl")
	h.run("2026-12-08T10:33", "loop", "resume")
	if lt = live(t, h, "TM1"); lt.Loop.Halted != nil {
		t.Fatalf("resume kept halted roles: %v", lt.Loop.Halted)
	}

	// another live driver blocks a tick; a dead one does not
	sleeper := exec.Command("sleep", "30")
	if err := sleeper.Start(); err != nil {
		t.Skip("no sleep command")
	}
	defer sleeper.Process.Kill()
	setPID := func(pid int) {
		s := h.store()
		if _, err := updateLive(s, "TM1", func(l *liveTeam) error {
			L := loopOf(l)
			L.PID, L.Host, L.Paused = pid, hostName(), true
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	setPID(sleeper.Process.Pid)
	want(t, h.fail("2026-12-08T10:40", "loop", "--once"), "a driver already runs team TM1")
	sleeper.Process.Kill()
	_ = sleeper.Wait()
	h.run("2026-12-08T10:41", "loop", "--once") // paused: only syncs

	// stop, then land loop/TM1 into the base branch
	out = h.run("2026-12-08T10:50", "loop", "stop")
	want(t, out, "stopped")
	want(t, h.run("2026-12-08T10:51", "loop", "--once"), "is stopped")
	h.fail("2026-12-08T10:52", "done", "finished") // close refuses: M0-T02 not merged
	out = h.run("2026-12-08T10:55", "loop", "land")
	want(t, out, "landed", "into "+main, "not pushed")
	if !strings.Contains(h.git("log", "--format=%s", "-1", main), "Land TM1") {
		t.Fatalf("main: %s", h.git("log", "--oneline", "-3", main))
	}
	if h.git("rev-parse", "loop/TM1") != h.git("rev-parse", main) {
		t.Fatal("loop/TM1 not fast-forwarded to the landed branch")
	}
	want(t, h.run("2026-12-08T10:56", "loop", "land"), "nothing to land")
}

func TestWant(t *testing.T) {
	h := newHarness(t)
	h.run("2026-12-08T09:00", "init", "--lang", "en")
	h.run("2026-12-08T09:01", "ms", "add", "Export")
	h.run("2026-12-08T09:02", "task", "add", "M0", "CSV")
	h.run("2026-12-08T09:02", "task", "add", "M0", "JSON")
	h.run("2026-12-08T09:03", "want", "export data", "--body", "users want CSV and JSON")
	h.run("2026-12-08T09:04", "want", "dark mode", "--prio", "low")
	h.run("2026-12-08T09:05", "want", "fix crash", "--prio", "high")
	out := h.run("2026-12-08T09:06", "want", "list")
	if i, j := strings.Index(out, "R3"), strings.Index(out, "R1"); i < 0 || j < 0 || i > j {
		t.Fatalf("high priority first:\n%s", out)
	}
	h.run("2026-12-08T09:07", "want", "link", "R1", "M0-T01,M0-T02")
	h.run("2026-12-08T09:08", "want", "park", "R2", "later")
	h.fail("2026-12-08T09:08", "want", "link", "R3", "M0-T01") // belongs to R1
	h.fail("2026-12-08T09:08", "want", "--prio", "urgent", "x")
	out = h.run("2026-12-08T09:09", "want", "show", "R1")
	want(t, out, "R1 [planned]", "M0-T01 [todo] CSV", "users want CSV and JSON")
	h.run("2026-12-08T09:10", "task", "set", "M0-T01", "--status", "done")
	want(t, h.run("2026-12-08T09:11", "want", "list"), "R1 [planned]")
	h.run("2026-12-08T09:12", "task", "set", "M0-T02", "--status", "dropped")
	want(t, h.run("2026-12-08T09:13", "want", "list", "--status", "done"), "R1 [done]")
	want(t, h.run("2026-12-08T09:14", "want", "list", "--status", "parked"), "R2 [parked] low")
	if r, _ := h.store().Request("R2"); !strings.Contains(r.Body, "later") {
		t.Fatalf("park reason not kept: %q", r.Body)
	}
}

// TestLoopHelper is the driver process of TestLoopDriver (it does nothing in a normal run).
func TestLoopHelper(t *testing.T) {
	args := os.Getenv("WD2LAW_LOOP_HELPER")
	if args == "" {
		t.Skip("helper process only")
	}
	var out, errb strings.Builder
	code := Main(strings.Split(args, "\x1f"), &out, &errb)
	os.Stdout.WriteString(out.String() + errb.String())
	if code != 0 {
		os.Exit(code)
	}
}

// TestLoopDriver runs the long-lived driver in its own process and stops it with `loop stop`.
func TestLoopDriver(t *testing.T) {
	pollEvery = 10 * time.Millisecond
	h, _, _ := newTeamRepo(t, "verify=false", "team_launch=true")
	cmd := exec.Command(os.Args[0], "-test.run=^TestLoopHelper$")
	cmd.Env = append(os.Environ(), "WD2LAW_NOW=2026-12-08T10:00:00+08:00",
		"WD2LAW_LOOP_HELPER="+strings.Join([]string{"loop", "M0-T01", "--tick", "50ms", "-C", h.root}, "\x1f"))
	var out strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	deadline := time.Now().Add(20 * time.Second)
	for {
		if lt, err := loadLive(h.store(), "TM1"); err == nil && lt.Loop != nil && lt.Loop.Ticks >= 2 {
			break
		}
		if time.Now().After(deadline) {
			cmd.Process.Kill()
			t.Fatalf("driver never ticked: %s", out.String())
		}
		time.Sleep(20 * time.Millisecond)
	}
	want(t, h.run("2026-12-08T10:00", "loop", "status"), "loop TM1 [running]")
	want(t, h.fail("2026-12-08T10:00", "loop", "--once"), "a driver already runs team TM1")
	h.run("2026-12-08T10:01", "loop", "stop", "--now")
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("driver: %v: %s", err, out.String())
		}
		want(t, out.String(), "loop TM1", "integration branch loop/TM1", "stopped")
	case <-time.After(20 * time.Second):
		cmd.Process.Kill()
		t.Fatalf("driver did not stop: %s", out.String())
	}
	if lt := live(t, h, "TM1"); lt.Loop.PID != 0 || !lt.Loop.Stopped {
		t.Fatalf("after stop: %+v", lt.Loop)
	}
}

// helper runs wd2law in a separate process (the CLI keeps process-wide state).
func helper(t *testing.T, at string, args ...string) *exec.Cmd {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^TestLoopHelper$")
	cmd.Env = append(os.Environ(), "WD2LAW_NOW="+at+":00+08:00", "WD2LAW_LOOP_HELPER="+strings.Join(args, "\x1f"))
	return cmd
}

func TestLoopTurnTimeout(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses sleep")
	}
	pollEvery = 10 * time.Millisecond
	h, _, _ := newTeamRepo(t, "verify=false", "team_launch=sleep 30")
	want(t, h.run("2026-12-08T10:00", "loop", "M0-T01", "--once"), "added dev1 (impl")
	if lt := live(t, h, "TM1"); runningCount(lt) != 1 {
		t.Fatal("dev1 not running")
	}
	want(t, h.run("2026-12-08T10:30", "loop", "--once")) // within team_turn_timeout: left alone
	if lt := live(t, h, "TM1"); runningCount(lt) != 1 {
		t.Fatal("stopped before its timeout")
	}
	want(t, h.run("2026-12-08T10:50", "loop", "--once"), "dev1 ran past 45m0s: stopped")
	waitTurns(t, h, "TM1")
	want(t, h.run("2026-12-08T10:51", "loop", "--once"), "dev1: turn ended without progress (timeout)")
	turns := readTurns(h.store(), "TM1")
	if len(turns) != 1 || turns[0].End != "timeout" || turns[0].Task != "M0-T01" || turns[0].Progress {
		t.Fatalf("turns = %+v", turns)
	}
}

func TestWantConcurrent(t *testing.T) {
	pollEvery = 10 * time.Millisecond
	h, _, _ := newTeamRepo(t, "verify=false")
	h.run("2026-12-08T10:00", "loop", "M0-T01", "--once") // a team with member dev1
	dev := filepath.Join(filepath.Dir(h.root), "wt", "TM1-dev1")
	waitTurns(t, h, "TM1")
	h.runAt(dev, "2026-12-08T10:01", "team", "join", "TM1", "dev1")
	var cmds []*exec.Cmd
	for i := 0; i < 4; i++ {
		cmds = append(cmds, helper(t, "2026-12-08T10:05", "want", fmt.Sprintf("lead wish %d", i), "-C", h.root),
			helper(t, "2026-12-08T10:05", "want", fmt.Sprintf("member wish %d", i), "-C", dev))
	}
	for _, c := range cmds {
		if err := c.Start(); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range cmds {
		if err := c.Wait(); err != nil {
			t.Fatalf("want: %v", err)
		}
	}
	h.run("2026-12-08T10:06", "loop", "--once") // records the members' requirements
	rs, err := h.store().Requests()
	if err != nil {
		t.Fatal(err)
	}
	titles := map[string]bool{}
	ids := map[string]bool{}
	for _, r := range rs {
		titles[r.Title], ids[r.ID] = true, true
	}
	if len(rs) != 8 || len(titles) != 8 || len(ids) != 8 {
		t.Fatalf("%d requests, %d titles, %d ids: %v", len(rs), len(titles), len(ids), titles)
	}
	if lt := live(t, h, "TM1"); len(lt.Intake) != 0 {
		t.Fatalf("intake left: %+v", lt.Intake)
	}
}
