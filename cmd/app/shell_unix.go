//go:build !windows

/*
Copyright © 2026 Lawrence McDaniel <lpm0073@gmail.com>
Website: https://lawrencemcdaniel.com>
*/

package app

import (
	"os/exec"
	"syscall"
)

func findShell() (string, error) {
	return exec.LookPath("bash")
}

// stopWithChildren makes a command the leader of a process group, all of which
// is stopped with it.
func stopWithChildren(command *exec.Cmd) {
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	command.Cancel = func() error {
		// a negative number names the group.
		return syscall.Kill(-command.Process.Pid, syscall.SIGKILL)
	}
}
