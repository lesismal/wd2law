//go:build windows

package cli

import (
	"os"
	"os/exec"
	"syscall"
)

// procAlive reports whether a process exists.
func procAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	p, err := os.FindProcess(pid) // fails when no such process
	if err != nil {
		return false
	}
	_ = p.Release()
	return true
}

// procDetach starts a launched agent in its own process group.
func procDetach(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP}
}

// procStop ends a launched agent.
func procStop(pid int) error {
	p, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	return p.Kill()
}

// shellCmd runs a command line through the system shell.
func shellCmd(line string) *exec.Cmd { return exec.Command("cmd", "/C", line) }
