/*
Copyright © 2026 Lawrence McDaniel <lpm0073@gmail.com>
Website: https://lawrencemcdaniel.com>
*/

package app

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
)

// findShell returns the bash that comes with Git for Windows. The bash that
// Windows itself has starts Linux, where the folder has another path.
func findShell() (string, error) {
	git, err := exec.LookPath("git")
	if err != nil {
		return "", err
	}
	// git.exe is in <Git>\\cmd, <Git>\\bin or <Git>\\mingw64\\bin.
	for parent := filepath.Dir(git); filepath.Dir(parent) != parent; parent = filepath.Dir(parent) {
		shell := filepath.Join(parent, "bin", "bash.exe")
		if _, err := os.Stat(shell); err == nil {
			return shell, nil
		}
	}
	return "", errors.New("bash.exe wasn't found. Install Git for Windows from https://git-scm.com/downloads")
}

// stopWithChildren makes Windows stop everything that a command started.
func stopWithChildren(command *exec.Cmd) {
	command.Cancel = func() error {
		pid := strconv.Itoa(command.Process.Pid)
		return exec.Command("taskkill", "/T", "/F", "/PID", pid).Run() //nolint:gosec // G204: a number
	}
}
