/*
Copyright © 2026 Lawrence McDaniel <lpm0073@gmail.com>
Website: https://lawrencemcdaniel.com>
*/

package app

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"time"
)

// limitedOutput keeps the beginning and the end of what a command prints.
type limitedOutput struct {
	mutex     sync.Mutex
	beginning []byte
	end       []byte
	isCut     bool
}

// outputHalf is how much is kept of each.
const outputHalf = (maximumOutputLength - 100) / 2

func (o *limitedOutput) Write(data []byte) (int, error) {
	o.mutex.Lock()
	defer o.mutex.Unlock()
	written := len(data)
	if room := outputHalf - len(o.beginning); room > 0 {
		taken := min(room, len(data))
		o.beginning = append(o.beginning, data[:taken]...)
		data = data[taken:]
	}
	o.end = append(o.end, data...)
	if excess := len(o.end) - outputHalf; excess > 0 {
		o.end = append([]byte{}, o.end[excess:]...)
		o.isCut = true
	}
	return written, nil
}

func (o *limitedOutput) String() string {
	o.mutex.Lock()
	defer o.mutex.Unlock()
	text := string(o.beginning)
	if o.isCut {
		text += "\n[... the middle of the output was left out ...]\n"
	}
	text += string(o.end)
	return strings.ReplaceAll(strings.ToValidUTF8(text, "?"), "\x00", "")
}

// environment returns the variables that a command of App Builder's gets. A
// program passes the person's api key to this command in a variable, and it is
// left out, so that no command can read it.
func (f *folder) environment() []string {
	variables := os.Environ()
	if !f.isKeyHidden {
		return variables
	}
	return slices.DeleteFunc(variables, func(variable string) bool {
		return strings.HasPrefix(strings.ToUpper(variable), "SMARTER_API_KEY=")
	})
}

// run runs a command line in the folder with bash, and stops it, with all that
// it started, when its time is over or the context ends.
func (f *folder) run(parent context.Context, line string, timeout time.Duration) operationResult {
	shell, err := findShell()
	if err != nil {
		return failed(err)
	}
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	command := exec.CommandContext(ctx, shell, "-c", line) //nolint:gosec // G204: the person or their rules allowed it
	command.Dir = f.path
	// a command that asks for a password would wait forever.
	command.Env = append(f.environment(), "GIT_TERMINAL_PROMPT=0", "GIT_EDITOR=true")
	output := &limitedOutput{}
	command.Stdout = output
	command.Stderr = output
	// something that the command left running may hold its output open.
	command.WaitDelay = 2 * time.Second
	stopWithChildren(command)
	err = command.Run()
	result := operationResult{Status: statusDone, Output: output.String()}
	if ctx.Err() != nil {
		result.Status = statusTimeout
		result.Message = "The command ran for too long, and was stopped."
		return result
	}
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) && !errors.Is(err, exec.ErrWaitDelay) {
		return failed(err)
	}
	code := command.ProcessState.ExitCode()
	result.ExitCode = &code
	return result
}
