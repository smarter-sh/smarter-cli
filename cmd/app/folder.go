/*
Copyright © 2026 Lawrence McDaniel <lpm0073@gmail.com>
Website: https://lawrencemcdaniel.com>
*/

package app

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	permissionsPath = ".claude/settings.local.json"
	markerFolder    = ".smarter"
	markerPath      = markerFolder + "/app.json"
)

// errRefused is why this command never touches a path, whatever the rules say.
var errRefused = errors.New("smarter app connect never touches this path")

// marker is what the folder remembers of its connection.
type marker struct {
	FolderID  string `json:"folderId"`
	ProjectID string `json:"projectId"`
}

// hashed is a file's digest, and what the file looked like when it was read.
type hashed struct {
	modified time.Time
	size     int64
	digest   string // empty for a file that isn't sent
}

// folder is the person's folder. Every file is reached through an os.Root, so
// that no path and no symbolic link leads out of it.
type folder struct {
	path   string
	root   *os.Root
	hashes map[string]hashed
	// skipped are the files that the platform is told to leave alone, because
	// this computer couldn't write them.
	skipped map[string]bool

	// isKeyHidden keeps the person's api key from the commands that run here.
	isKeyHidden bool
}

// openFolder opens a folder, and creates it if there is none.
func openFolder(name string) (*folder, error) {
	absolute, err := filepath.Abs(name)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(absolute, 0o755); err != nil { //nolint:gosec // G301: the person's own folder
		return nil, fmt.Errorf("could not create the folder: %w", err)
	}
	if absolute, err = filepath.EvalSymlinks(absolute); err != nil {
		return nil, err
	}
	if filepath.Dir(absolute) == absolute {
		return nil, fmt.Errorf("%s is the whole disk. Choose a folder of its own for the app", absolute)
	}
	if home, err := os.UserHomeDir(); err == nil && sameFile(home, absolute) {
		return nil, fmt.Errorf("%s is your home folder. Choose a folder of its own for the app", absolute)
	}
	root, err := os.OpenRoot(absolute)
	if err != nil {
		return nil, err
	}
	return &folder{path: absolute, root: root, hashes: map[string]hashed{}, skipped: map[string]bool{}}, nil
}

func sameFile(a, b string) bool {
	first, err := os.Stat(a)
	if err != nil {
		return false
	}
	second, err := os.Stat(b)
	return err == nil && os.SameFile(first, second)
}

func digestOf(content []byte) string {
	sum := sha256.Sum256(content)
	return hex.EncodeToString(sum[:])
}

func newID() string {
	id := make([]byte, 16)
	_, _ = rand.Read(id) // never fails: see crypto/rand
	return hex.EncodeToString(id)
}

// isProtected reports whether a part of a path is git's, this command's or an
// AI agent's own folder, however the disk spells it.
func isProtected(part string) bool {
	// macOS and Windows ignore case, and Windows ignores dots and spaces at the end.
	name := strings.ToLower(strings.TrimRight(part, ". "))
	switch name {
	case ".git", ".smarter", ".claude":
		return true
	}
	// the short names that Windows gives them, e.g. GIT~1.
	for _, short := range []string{"git~", "smarte~", "claude~"} {
		if strings.HasPrefix(name, short) {
			return true
		}
	}
	return false
}

// checkPath returns an error for a path that leaves the folder, or that this
// command never touches.
func checkPath(name string) error {
	if name == "" || len(name) > 1_000 || !filepath.IsLocal(filepath.FromSlash(name)) || path.Clean(name) != name || strings.ContainsAny(name, `\:`) {
		return errRefused
	}
	for _, letter := range name {
		// a letter that isn't shown could hide what the path is.
		if unicode.Is(unicode.Cf, letter) || unicode.IsControl(letter) {
			return errRefused
		}
	}
	for _, part := range strings.Split(name, "/") {
		if isProtected(part) {
			return errRefused
		}
	}
	lower := strings.ToLower(name)
	if path.Base(lower) == ".env" || strings.HasSuffix(lower, ".private.yaml") {
		return errRefused
	}
	return nil
}

// checkLinks returns an error if any part of a path is a symbolic link, which
// could lead to a file that the path doesn't name.
func (f *folder) checkLinks(name string) error {
	parts := strings.Split(name, "/")
	for i := range parts {
		info, err := f.root.Lstat(strings.Join(parts[:i+1], "/"))
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if info.Mode()&fs.ModeSymlink != 0 {
			return errRefused
		}
	}
	return nil
}

// read returns a file's bytes, and false if there is none.
func (f *folder) read(name string) ([]byte, bool, error) {
	if err := f.checkLinks(name); err != nil {
		return nil, false, err
	}
	content, err := f.root.ReadFile(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return content, true, nil
}

// write replaces a file at once, so that nothing ever sees half of it.
func (f *folder) write(name, content string) error {
	if err := f.checkLinks(name); err != nil {
		return err
	}
	mode := fs.FileMode(0o644)
	if info, err := f.root.Stat(name); err == nil {
		if !info.Mode().IsRegular() {
			return errRefused
		}
		mode = info.Mode().Perm()
	}
	if parent := path.Dir(name); parent != "." {
		if err := f.root.MkdirAll(parent, 0o755); err != nil {
			return err
		}
	}
	if err := f.root.MkdirAll(markerFolder, 0o700); err != nil {
		return err
	}
	temporary := markerFolder + "/" + newID() + ".tmp"
	defer func() { _ = f.root.Remove(temporary) }()
	if err := f.root.WriteFile(temporary, []byte(content), mode); err != nil {
		return err
	}
	return f.root.Rename(temporary, name)
}

// isText reports whether a file is one that App Builder keeps: text, and not
// too long.
func isText(content []byte) bool {
	return utf8.Valid(content) && !bytes.ContainsRune(content, 0) && utf8.RuneCount(content) <= maximumFileLength
}

// digest returns a file's digest, or empty for a file that isn't sent. The
// file is read only if it changed since the last time.
func (f *folder) digest(name string, info fs.FileInfo) (string, error) {
	known, ok := f.hashes[name]
	if ok && known.size == info.Size() && known.modified.Equal(info.ModTime()) {
		return known.digest, nil
	}
	digest := ""
	// no letter of UTF-8 is longer than 4 bytes.
	if info.Size() <= maximumFileLength*utf8.UTFMax {
		content, _, err := f.read(name)
		if err != nil {
			return "", err
		}
		if isText(content) {
			digest = digestOf(content)
		}
	}
	// a file that was written a moment ago may change again within the clock's resolution.
	if time.Since(info.ModTime()) > 2*time.Second {
		f.hashes[name] = hashed{modified: info.ModTime(), size: info.Size(), digest: digest}
	}
	return digest, nil
}

// scan returns the digest of every file that git doesn't ignore, by its path,
// and the paths of those that aren't sent: too long, not text, or not to be
// read as the rules say.
func (f *folder) scan(names []string, allowed rules) (map[string]string, []string, error) {
	files := map[string]string{}
	skipped := []string{}
	for name := range f.skipped {
		skipped = append(skipped, name)
	}
	for _, name := range names {
		if checkPath(name) != nil && name != permissionsPath {
			continue
		}
		info, err := f.root.Lstat(name)
		if err != nil || !info.Mode().IsRegular() || len(name) > maximumPathLength || f.skipped[name] {
			// deleted since git listed it, or a link.
			continue
		}
		if allowed.decideFile("Read", name) == deny {
			skipped = append(skipped, name)
			continue
		}
		digest, err := f.digest(name, info)
		if err != nil || digest == "" {
			skipped = append(skipped, name)
			continue
		}
		files[name] = digest
		if len(files) > maximumFolderFiles {
			return nil, nil, fmt.Errorf("the folder has more than %d files. Leave out those that don't belong to the app with a .gitignore", maximumFolderFiles)
		}
	}
	return files, skipped, nil
}

// readMarker returns what the folder remembers of its connection, or false if
// it never had one.
func (f *folder) readMarker() (marker, bool, error) {
	content, exists, err := f.read(markerPath)
	if err != nil || !exists {
		return marker{}, false, err
	}
	var known marker
	if err := json.Unmarshal(content, &known); err != nil {
		return marker{}, false, fmt.Errorf("%s can't be read: %w. Delete it to connect the folder again", markerPath, err)
	}
	return known, true, nil
}

func (f *folder) writeMarker(known marker) error {
	content, err := json.MarshalIndent(known, "", "  ")
	if err != nil {
		return err
	}
	return f.write(markerPath, string(content)+"\n")
}

// isEmpty reports whether the folder has no files but a repository's own.
func (f *folder) isEmpty() (bool, error) {
	entries, err := os.ReadDir(f.path)
	if err != nil {
		return false, err
	}
	for _, entry := range entries {
		if name := entry.Name(); name != ".git" && name != ".DS_Store" {
			return false, nil
		}
	}
	return true, nil
}

// remember adds a rule that allows exactly this command to the permissions.
func (f *folder) remember(command string) error {
	content, exists, err := f.read(permissionsPath)
	if err != nil {
		return err
	}
	settings := map[string]any{}
	if exists {
		if err := json.Unmarshal(content, &settings); err != nil {
			return err
		}
	}
	permissions, ok := settings["permissions"].(map[string]any)
	if !ok {
		permissions = map[string]any{}
	}
	allowed, _ := permissions["allow"].([]any)
	permissions["allow"] = append(allowed, fmt.Sprintf("Bash(%s)", singleCommands(command)[0]))
	settings["permissions"] = permissions
	var text bytes.Buffer
	encoder := json.NewEncoder(&text)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(settings); err != nil {
		return err
	}
	return f.write(permissionsPath, text.String())
}
