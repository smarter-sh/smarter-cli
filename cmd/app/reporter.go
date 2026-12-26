/*
Copyright © 2026 Lawrence McDaniel <lpm0073@gmail.com>
Website: https://lawrencemcdaniel.com>
*/

package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode"

	"github.com/smarter-sh/smarter-cli/cmd"
)

// The events of --json_lines. A program that reads them should ignore one that
// it doesn't know, so that a later version can add some.
const (
	eventConnecting   = "connecting"   // the project was found, and the files are being compared
	eventConnected    = "connected"    // the folder and the project are the same; also after an outage
	eventUnreachable  = "unreachable"  // the platform doesn't answer, and is tried again
	eventActivity     = "activity"     // a file was written, or a command was run
	eventNotice       = "notice"       // something that the person should know; the state stays the same
	eventDisconnected = "disconnected" // the last event of a command that was stopped
	eventFailed       = "failed"       // the last event of a command that ends with an error
)

// codeHasFiles tells a program to ask the person, and to pass --yes if they
// agree. Every other code is the platform's.
const codeHasFiles = "folder_has_files"

var errHasFiles = errors.New("the folder has files already. App Builder will read them, and add the project's files to them. None of yours is replaced. To go on, use --yes")

// event is one line of --json_lines.
type event struct {
	Event   string `json:"event"`
	Message string `json:"message"`
	Code    string `json:"code,omitempty"`
	Project string `json:"project,omitempty"`
	Folder  string `json:"folder,omitempty"`
}

// endedError is a refusal of the platform's that ends a connection. Its message
// is written for the person, without the request that was refused.
type endedError struct{ refusal *cmd.APIError }

func (e *endedError) Error() string { return e.refusal.Message }
func (e *endedError) Unwrap() error { return e.refusal }

// reporter tells a person, or the program that runs this command, what happens.
type reporter struct {
	output       io.Writer
	isForProgram bool

	// the project's name and the folder's path, once they are known.
	project, folder string
}

// say reports an event. What the platform sent may be in its text, so anything
// that could steer the terminal is left out.
func (r *reporter) say(name, format string, values ...any) {
	r.report(event{Event: name, Message: fmt.Sprintf(format, values...)})
}

// fail reports the error that ends the command to a program. A person reads it
// from cmd.ErrorOutput.
func (r *reporter) fail(err error) {
	if !r.isForProgram {
		return
	}
	failure := event{Event: eventFailed, Message: err.Error()}
	var refusal *cmd.APIError
	if errors.Is(err, errHasFiles) {
		failure.Code = codeHasFiles
	} else if errors.As(err, &refusal) {
		failure.Code = refusal.Code
	}
	r.report(failure)
}

func (r *reporter) report(happened event) {
	happened.Message = printable(happened.Message)
	if !r.isForProgram {
		_, _ = fmt.Fprintln(r.output, happened.Message)
		return
	}
	happened.Project = printable(r.project)
	happened.Folder = r.folder
	line, err := json.Marshal(happened)
	if err != nil {
		return
	}
	_, _ = r.output.Write(append(line, '\n'))
}

// printable replaces the characters that could steer a terminal.
func printable(text string) string {
	return strings.Map(func(letter rune) rune {
		if unicode.IsControl(letter) || unicode.Is(unicode.Cf, letter) {
			return ' '
		}
		return letter
	}, text)
}

// endWithInput disconnects the folder when the input is closed: a program does
// that to stop this command, and the operating system does it for a program that
// crashed. Windows has no signal that would do the same.
func endWithInput(input io.Reader, disconnect context.CancelFunc) {
	_, _ = io.Copy(io.Discard, input)
	disconnect()
}
