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
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/smarter-sh/smarter-cli/cmd"
)

// pace is how often things happen.
type pace struct {
	scan   time.Duration
	sync   time.Duration // the platform forgets a folder that says nothing for 75 seconds
	settle time.Duration
	retry  time.Duration
}

// normalPace is what every session starts with. The tests replace it.
var normalPace = pace{scan: 3 * time.Second, sync: 20 * time.Second, settle: 500 * time.Millisecond, retry: 5 * time.Second}

// maximumRounds is how many requests one comparison may take: the largest
// folder needs 40 to send its files, and the platform saves them a moment later.
const maximumRounds = 200

// session is one connection of a folder to a project.
type session struct {
	folder    *folder
	projectID string
	told      *reporter
	pace      pace

	// files is held while files are compared or changed, so that the platform is
	// never told of a file that is about to be replaced.
	files sync.Mutex

	mutex        sync.Mutex // guards what follows
	connectionID string
	warned       map[string]bool
	isAway       bool // the platform can't be reached

	unseen          map[string]int // how often a file wasn't as the comparison said
	lastSync        time.Time
	lastFingerprint string
}

func newSession(opened *folder, projectID string, told *reporter) *session {
	return &session{folder: opened, projectID: projectID, told: told, pace: normalPace, warned: map[string]bool{}, unseen: map[string]int{}}
}

// warn tells the person something once.
func (s *session) warn(format string, values ...any) {
	text := fmt.Sprintf(format, values...)
	s.mutex.Lock()
	isKnown := s.warned[text]
	s.warned[text] = true
	s.mutex.Unlock()
	if !isKnown {
		s.told.say(eventNotice, "%s", text)
	}
}

// post sends a request to one of the App Builder routes, and reads its answer.
func post(route string, request, answer any) error {
	body, err := json.Marshal(request)
	if err != nil {
		return err
	}
	// en route to /api/v1/cli/app/<route>/
	response, err := cmd.APIRequest("app/"+route, nil, string(body))
	if err != nil {
		return err
	}
	return json.Unmarshal(response, answer)
}

func (s *session) connected() connectedRequest {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	return connectedRequest{ProjectID: s.projectID, ConnectionID: s.connectionID}
}

// connect connects the folder, or connects it again.
func (s *session) connect(folderID string) (connectResponse, error) {
	computer, _ := os.Hostname()
	request := connectRequest{
		ProjectID:       s.projectID,
		ContractVersion: contractVersion,
		ClientVersion:   shorten(cmd.Version, 50),
		FolderID:        folderID,
		FolderName:      shorten(filepath.Base(s.folder.path), maximumNameLength),
		Computer:        shorten(computer, maximumNameLength),
	}
	var answer connectResponse
	if err := post("connect", request, &answer); err != nil {
		return answer, err
	}
	s.mutex.Lock()
	s.connectionID = answer.ConnectionID
	s.mutex.Unlock()
	return answer, nil
}

// rules returns the permissions on this computer. Without a file that can be
// read, and that is this computer's own, there are none, and everything is
// asked.
func (s *session) rules() rules {
	content, exists, err := s.folder.read(permissionsPath)
	if err != nil {
		s.warn("%s can't be read, so you will be asked about everything.", permissionsPath)
		return noRules()
	}
	if !exists {
		return noRules()
	}
	if s.folder.isCommitted(permissionsPath) {
		s.warn("%s is part of the git repository, so its rules may be somebody else's and aren't followed: you will be asked about everything. To use them, run: git rm --cached %s", permissionsPath, permissionsPath)
		return noRules()
	}
	found, err := parseRules(content)
	if err != nil {
		s.warn("%s isn't valid JSON, so you will be asked about everything.", permissionsPath)
	}
	return found
}

// sync compares the folder with the project until both are the same.
func (s *session) sync(ctx context.Context) error {
	var send []string
	for range maximumRounds {
		answer, err := s.syncOnce(send)
		if err != nil {
			return err
		}
		if len(answer.Write) == 0 && len(answer.Delete) == 0 && len(answer.Send) == 0 {
			return nil
		}
		if len(answer.Send) > 0 && slices.Equal(answer.Send, send) {
			// it was sent already: the platform is still saving it.
			if !wait(ctx, s.pace.settle) {
				return nil
			}
		}
		send = answer.Send
	}
	return errors.New("the folder and the project keep changing, so they couldn't be compared")
}

// syncOnce tells the platform what the folder has, with the text of the files
// that it asked for, and does what it answers.
func (s *session) syncOnce(send []string) (syncResponse, error) {
	s.files.Lock()
	defer s.files.Unlock()
	var answer syncResponse
	request, err := s.describe(send)
	if err != nil {
		return answer, err
	}
	if err := post("sync", request, &answer); err != nil {
		return answer, err
	}
	s.lastSync = time.Now()
	s.lastFingerprint = fingerprint(request)
	for _, file := range answer.Write {
		s.receive(file.Path, &file.Content, file.ExpectedDigest)
	}
	for _, file := range answer.Delete {
		s.receive(file.Path, nil, file.ExpectedDigest)
	}
	for _, name := range answer.Conflicts {
		s.warn("%s changed both here and in App Builder. Neither was touched: ask App Builder to compare them.", name)
	}
	return answer, nil
}

// describe returns what the folder has now.
func (s *session) describe(send []string) (syncRequest, error) {
	request := syncRequest{connectedRequest: s.connected(), Contents: []folderFile{}, Rules: s.rules()}
	names, err := s.folder.names()
	if err != nil {
		return request, err
	}
	if request.Files, request.Skipped, err = s.folder.scan(names, request.Rules); err != nil {
		return request, err
	}
	slices.Sort(request.Skipped)
	if request.Git, err = s.folder.state(); err != nil {
		return request, err
	}
	size := 0
	for _, name := range send {
		// only what the scan found is sent, whatever the platform asks for.
		digest, isKnown := request.Files[name]
		if !isKnown || len(request.Contents) == maximumSentFiles || size > maximumSentBytes {
			continue
		}
		content, exists, err := s.folder.read(name)
		if err != nil || !exists || digestOf(content) != digest {
			continue
		}
		size += len(content)
		request.Contents = append(request.Contents, folderFile{Path: name, Content: string(content)})
	}
	return request, nil
}

// fingerprint is the same for two descriptions of a folder that didn't change.
func fingerprint(request syncRequest) string {
	request.Contents = nil
	text, _ := json.Marshal(request)
	return digestOf(text)
}

// receive writes or deletes a file that changed in the project while the
// folder wasn't connected. One that can't be is left alone from then on.
func (s *session) receive(name string, content *string, expected string) {
	result := s.change(name, content, &expected, true, true)
	switch result.Status {
	case statusDone:
		if content == nil {
			s.told.say(eventActivity, "Deleted %s", name)
		} else {
			s.told.say(eventActivity, "Wrote %s", name)
		}
	case statusChanged:
		// it changed a moment ago, and the next comparison sees it. If that
		// doesn't, git ignores the file.
		if s.unseen[name]++; s.unseen[name] > 1 {
			s.folder.skipped[name] = true
			s.warn("%s was left alone: the folder has a file of this name that git ignores.", name)
		}
	default:
		s.folder.skipped[name] = true
		s.warn("%s was left alone: %s", name, result.Message)
	}
}

func failed(err error) operationResult {
	if errors.Is(err, errRefused) {
		return operationResult{Status: statusRefused, Message: err.Error()}
	}
	return operationResult{Status: statusFailed, Message: shorten(err.Error(), maximumMessageLength)}
}

// checkChange returns why a file may not be changed, or nil.
func (s *session) checkChange(name string, isFirst, isApproved bool) *operationResult {
	if name == permissionsPath && isFirst {
		// a new project's rules. Once there are any, only the person changes them.
		if _, exists, err := s.folder.read(name); err == nil && !exists {
			return nil
		}
	}
	if err := checkPath(name); err != nil {
		result := failed(err)
		return &result
	}
	switch s.rules().decideFile("Edit", name) {
	case deny:
		return &operationResult{Status: statusDenied, Message: "the rules in " + permissionsPath + " deny it"}
	case ask:
		if !isApproved {
			return &operationResult{Status: statusAsk, Message: "the rules in " + permissionsPath + " say to ask first"}
		}
	}
	return nil
}

// change writes a file, or deletes it if content is nil, but only if it is
// still as App Builder last read it. isFirst lets it write a new project's
// permissions.
func (s *session) change(name string, content, expected *string, isFirst, isApproved bool) operationResult {
	if refusal := s.checkChange(name, isFirst, isApproved); refusal != nil {
		return *refusal
	}
	current, exists, err := s.folder.read(name)
	if err != nil {
		return failed(err)
	}
	if content == nil && !exists {
		return operationResult{Status: statusDone}
	}
	if expected != nil {
		digest := ""
		if exists {
			digest = digestOf(current)
		}
		if digest != *expected {
			result := operationResult{Status: statusChanged, Message: "the file changed on the person's computer"}
			if exists && isText(current) {
				text := string(current)
				result.Content = &text
			}
			return result
		}
	}
	if content == nil {
		err = s.folder.root.Remove(name)
	} else {
		err = s.folder.write(name, *content)
	}
	if err != nil {
		return failed(err)
	}
	return operationResult{Status: statusDone}
}

// readFile answers a read.
func (s *session) readFile(name string) operationResult {
	if name != permissionsPath {
		if err := checkPath(name); err != nil {
			return failed(err)
		}
	}
	if s.rules().decideFile("Read", name) == deny {
		return operationResult{Status: statusDenied, Message: "the rules in " + permissionsPath + " deny it"}
	}
	content, exists, err := s.folder.read(name)
	if err != nil {
		return failed(err)
	}
	if !exists {
		return operationResult{Status: statusFailed, Message: "There is no such file."}
	}
	if !isText(content) {
		return operationResult{Status: statusFailed, Message: "The file isn't text, or is too long."}
	}
	text := string(content)
	return operationResult{Status: statusDone, Content: &text}
}

// runCommand answers a bash operation. The rules on this computer decide: a
// denied command never runs, even if the person agreed to it in the chat.
func (s *session) runCommand(ctx context.Context, asked operation) operationResult {
	switch s.rules().decideCommand(asked.Command) {
	case deny:
		s.told.say(eventActivity, "Denied by your rules: %s", asked.Command)
		return operationResult{Status: statusDenied, Message: "the rules in " + permissionsPath + " deny it"}
	case ask:
		if !asked.IsApproved {
			return operationResult{Status: statusAsk, Message: "the rules in " + permissionsPath + " say to ask first"}
		}
	}
	if asked.IsAlways && canRemember(asked.Command) {
		s.files.Lock()
		err := s.folder.remember(asked.Command)
		s.files.Unlock()
		if err != nil {
			s.warn("The rule couldn't be added to %s: %v", permissionsPath, err)
		} else {
			s.told.say(eventActivity, "Added to your rules: Bash(%s)", asked.Command)
		}
	}
	s.told.say(eventActivity, "Running: %s", asked.Command)
	return s.folder.run(ctx, asked.Command, time.Duration(asked.TimeoutSeconds)*time.Second)
}

// do does what App Builder asked for.
func (s *session) do(ctx context.Context, asked operation) operationResult {
	if asked.Kind == "bash" {
		return s.runCommand(ctx, asked)
	}
	s.files.Lock()
	defer s.files.Unlock()
	switch asked.Kind {
	case "read":
		return s.readFile(asked.Path)
	case "write", "delete":
		content := &asked.Content
		verb := "Wrote"
		if asked.Kind == "delete" {
			content = nil
			verb = "Deleted"
		}
		result := s.change(asked.Path, content, asked.ExpectedDigest, false, asked.IsApproved)
		if result.Status == statusDone {
			s.told.say(eventActivity, "%s %s", verb, asked.Path)
		}
		return result
	}
	return operationResult{Status: statusRefused, Message: "This version of the cli can't do this. Update the cli."}
}

// wait waits, and reports whether the context is still running.
func wait(ctx context.Context, delay time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(delay):
		return true
	}
}

// setReachable records whether the platform can be reached, and reports whether
// that is a change.
func (s *session) setReachable(isReachable bool) bool {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	hasChanged := s.isAway == isReachable
	s.isAway = !isReachable
	return hasChanged
}

// recover decides what a failed request means: nil to go on, or the error with
// which the session ends.
func (s *session) recover(ctx context.Context, folderID string, err error) error {
	var refusal *cmd.APIError
	if errors.As(err, &refusal) {
		if refusal.Code == codeExpired {
			// the computer slept, or was offline for a while.
			_, err := s.connect(folderID)
			if err == nil {
				s.setReachable(true)
				s.told.say(eventConnected, "Connected again.")
				return nil
			}
			return s.recoverFromOutage(ctx, err)
		}
		if refusal.Status >= http.StatusBadRequest && refusal.Status < http.StatusInternalServerError {
			return &endedError{refusal}
		}
	}
	return s.recoverFromOutage(ctx, err)
}

func (s *session) recoverFromOutage(ctx context.Context, err error) error {
	var refusal *cmd.APIError
	if errors.As(err, &refusal) && refusal.Status < http.StatusInternalServerError {
		return &endedError{refusal}
	}
	if s.setReachable(false) {
		s.told.say(eventUnreachable, "Smarter can't be reached now. Trying again until it can: your files are safe here.")
	}
	wait(ctx, s.pace.retry)
	return nil
}

// keepInSync compares the folder with the project whenever a file changes, and
// now and then without a reason, which tells the platform that this command
// still runs.
func (s *session) keepInSync(ctx context.Context) error {
	for wait(ctx, s.pace.scan) {
		hasChanged, err := s.hasChanged()
		if err != nil {
			return err
		}
		if !hasChanged {
			continue
		}
		if err := s.sync(ctx); err != nil {
			var refusal *cmd.APIError
			if errors.As(err, &refusal) && refusal.Status < http.StatusInternalServerError {
				// the other loop sees the same refusal, and decides what it means.
				continue
			}
			s.warn("The folder couldn't be compared with the project: %v. Trying again.", err)
		}
	}
	return nil
}

// hasChanged reports whether it is time to compare the folder with the project.
func (s *session) hasChanged() (bool, error) {
	s.files.Lock()
	defer s.files.Unlock()
	if time.Since(s.lastSync) > s.pace.sync {
		return true, nil
	}
	request, err := s.describe(nil)
	if err != nil {
		return false, err
	}
	return fingerprint(request) != s.lastFingerprint, nil
}

// answer does what App Builder asks for, one thing after another.
func (s *session) answer(ctx context.Context, folderID string) error {
	for ctx.Err() == nil {
		var next nextResponse
		if err := post("next", s.connected(), &next); err != nil {
			if ctx.Err() != nil {
				return nil
			}
			if err := s.recover(ctx, folderID, err); err != nil {
				return err
			}
			continue
		}
		if s.setReachable(true) {
			s.told.say(eventConnected, "Connected again.")
		}
		if next.Operation == nil || ctx.Err() != nil {
			continue
		}
		request := resultRequest{connectedRequest: s.connected(), OperationID: next.Operation.ID}
		request.Result = s.do(ctx, *next.Operation)
		var accepted struct{}
		if err := post("result", request, &accepted); err != nil {
			s.told.say(eventNotice, "App Builder couldn't be told what became of it. It will look at the folder.")
		}
	}
	return nil
}

// run keeps the folder connected until the context ends, or something ends the
// connection.
func (s *session) run(ctx context.Context, folderID string) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	ended := make(chan error, 2)
	go func() { ended <- s.keepInSync(ctx) }()
	go func() { ended <- s.answer(ctx, folderID) }()
	var err error
	select {
	case <-ctx.Done():
	case err = <-ended:
	}
	cancel()
	// let a file that is being written be finished.
	s.files.Lock()
	defer s.files.Unlock()
	if err == nil {
		var accepted struct{}
		_ = post("disconnect", s.connected(), &accepted)
	}
	return err
}
