/*
Copyright © 2026 Lawrence McDaniel <lpm0073@gmail.com>
Website: https://lawrencemcdaniel.com>
*/

package app

import (
	"bytes"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// git runs git in the folder, and returns what it printed.
func (f *folder) git(arguments ...string) (string, error) {
	command := exec.Command("git", arguments...) //nolint:gosec // G204: this package's own arguments
	command.Dir = f.path
	// git status otherwise writes to the index, and could get in the way of the person's own git.
	command.Env = append(os.Environ(), "GIT_OPTIONAL_LOCKS=0", "GIT_TERMINAL_PROMPT=0", "LC_ALL=C")
	var stderr bytes.Buffer
	command.Stderr = &stderr
	output, err := command.Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %w: %s", arguments[0], err, strings.TrimSpace(stderr.String()))
	}
	return string(output), nil
}

// prepareRepository makes the folder a git repository, unless it is one, and
// keeps this computer's own files out of it.
func (f *folder) prepareRepository() error {
	if _, err := exec.LookPath("git"); err != nil {
		return errors.New("git isn't installed. Get it from https://git-scm.com/downloads, then try again")
	}
	top, err := f.git("rev-parse", "--show-toplevel")
	if err != nil {
		if _, err := f.git("init", "--initial-branch=main"); err != nil {
			return err
		}
	} else if top = filepath.FromSlash(strings.TrimSpace(top)); !sameFile(top, f.path) {
		return fmt.Errorf("the folder is inside of another git repository, %s. Choose a folder that isn't", top)
	}
	return f.exclude(markerFolder+"/", permissionsPath)
}

// exclude makes git ignore files in this clone only.
func (f *folder) exclude(patterns ...string) error {
	name, err := f.git("rev-parse", "--git-path", "info/exclude")
	if err != nil {
		return err
	}
	name = filepath.FromSlash(strings.TrimSpace(name))
	if !filepath.IsAbs(name) {
		name = filepath.Join(f.path, name)
	}
	content, err := os.ReadFile(name) //nolint:gosec // G304: git's own file
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	text := string(content)
	known := map[string]bool{}
	for _, line := range strings.Split(text, "\n") {
		known[strings.TrimSpace(line)] = true
	}
	added := false
	for _, pattern := range patterns {
		if known["/"+pattern] {
			continue
		}
		if text != "" && !strings.HasSuffix(text, "\n") {
			text += "\n"
		}
		text += "/" + pattern + "\n"
		added = true
	}
	if !added {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil { //nolint:gosec // G301: as git makes it
		return err
	}
	return os.WriteFile(name, []byte(text), 0o644) //nolint:gosec // G306: as git makes it
}

// names returns the paths of the files that git doesn't ignore, and of the
// permissions.
func (f *folder) names() ([]string, error) {
	output, err := f.git("ls-files", "-z", "--cached", "--others", "--exclude-standard", "--deduplicate")
	if err != nil {
		return nil, err
	}
	names := []string{permissionsPath}
	for _, name := range strings.Split(output, "\x00") {
		if name != "" && name != permissionsPath {
			names = append(names, name)
		}
	}
	return names, nil
}

// isCommitted reports whether git keeps a file. Permissions that came with a
// repository are somebody else's, so they aren't followed.
func (f *folder) isCommitted(name string) bool {
	output, err := f.git("ls-files", "-z", "--cached", "--", name)
	return err != nil || output != ""
}

// state describes the repository.
func (f *folder) state() (gitState, error) {
	output, err := f.git("status", "--porcelain=v2", "--branch", "-z", "--untracked-files=all")
	if err != nil {
		return gitState{}, err
	}
	state := parseStatus(output)
	if remote, err := f.git("remote", "get-url", "origin"); err == nil {
		state.Remote = withoutCredentials(strings.TrimSpace(remote))
	}
	if state.HasCommits && !strings.Contains(output, "# branch.ab ") {
		// a branch that was never pushed has nothing to compare itself with.
		if count, err := f.git("rev-list", "--count", "HEAD", "--not", "--remotes"); err == nil {
			state.Ahead, _ = strconv.Atoi(strings.TrimSpace(count))
		}
	}
	return state, nil
}

// parseStatus reads git status --porcelain=v2 --branch -z: header lines that
// start with #, then an entry for each changed file.
func parseStatus(output string) gitState {
	state := gitState{Changes: []gitChange{}}
	entries := strings.Split(output, "\x00")
	for i := 0; i < len(entries); i++ {
		entry := entries[i]
		switch {
		case strings.HasPrefix(entry, "# "):
			state.readHeader(strings.Fields(entry)[1:])
		case strings.HasPrefix(entry, "? "):
			state.add(entry[2:], "??")
		case strings.HasPrefix(entry, "1 "):
			// 1 XY sub mH mI mW hH hI path
			state.addFields(strings.SplitN(entry, " ", 9))
		case strings.HasPrefix(entry, "2 "):
			// 2 XY sub mH mI mW hH hI Xscore path, then the old path as an entry of its own
			state.addFields(strings.SplitN(entry, " ", 10))
			i++
		case strings.HasPrefix(entry, "u "):
			// u XY sub m1 m2 m3 mW h1 h2 h3 path
			state.addFields(strings.SplitN(entry, " ", 11))
		}
	}
	return state
}

func (s *gitState) readHeader(words []string) {
	if len(words) < 2 {
		return
	}
	switch words[0] {
	case "branch.oid":
		s.HasCommits = words[1] != "(initial)"
	case "branch.head":
		s.Branch = shorten(words[1], maximumPathLength)
	case "branch.ab":
		// +<ahead> -<behind>
		if len(words) == 3 {
			s.Ahead, _ = strconv.Atoi(strings.TrimPrefix(words[1], "+"))
			s.Behind, _ = strconv.Atoi(strings.TrimPrefix(words[2], "-"))
		}
	}
}

func (s *gitState) addFields(fields []string) {
	if len(fields) < 9 {
		return
	}
	// git writes a dot for "not changed", e.g. .M.
	s.add(fields[len(fields)-1], strings.ReplaceAll(fields[1], ".", ""))
}

func (s *gitState) add(name, code string) {
	if len(s.Changes) < maximumFolderFiles {
		s.Changes = append(s.Changes, gitChange{Path: shorten(name, 1_000), Code: code})
	}
}

// withoutCredentials removes the name and the password, or token, that a
// remote's url may hold.
func withoutCredentials(remote string) string {
	parsed, err := url.Parse(remote)
	if err != nil || parsed.Host == "" {
		// git@github.com:owner/repository.git has no secret, but anything else that can't be read isn't sent.
		if strings.Contains(remote, "://") {
			return ""
		}
		return shorten(remote, 1_000)
	}
	parsed.User = nil
	parsed.RawQuery = ""
	parsed.Fragment = ""
	return shorten(parsed.String(), 1_000)
}

// shorten returns the first letters of a text.
func shorten(text string, length int) string {
	text = strings.ToValidUTF8(text, "?")
	letters := []rune(text)
	if len(letters) <= length {
		return text
	}
	return string(letters[:length])
}
