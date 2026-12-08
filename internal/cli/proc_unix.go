//go:build !windows

package cli

import (
	"os/exec"
	"syscall"
)

// procAlive reports whether a process exists.
func procAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || err == syscall.EPERM
}

// procDetach puts a launched agent in its own process group, so it outlives
// wd2law and the terminal's signals.
func procDetach(c *exec.Cmd) { c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} }

// procStop asks a launched agent and its children to exit.
func procStop(pid int) error {
	if err := syscall.Kill(-pid, syscall.SIGTERM); err == nil {
		return nil
	}
	return syscall.Kill(pid, syscall.SIGTERM)
}

// shellCmd runs a command line through the system shell.
func shellCmd(line string) *exec.Cmd { return exec.Command("sh", "-c", line) }
