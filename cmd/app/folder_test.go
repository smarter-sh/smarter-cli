package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// newFolder returns a new folder that is a git repository.
func newFolder(t *testing.T) *folder {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	for _, name := range []string{"GIT_AUTHOR_NAME", "GIT_COMMITTER_NAME"} {
		t.Setenv(name, "Test")
	}
	for _, name := range []string{"GIT_AUTHOR_EMAIL", "GIT_COMMITTER_EMAIL"} {
		t.Setenv(name, "test@example.com")
	}
	opened, err := openFolder(filepath.Join(t.TempDir(), "clinic"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = opened.root.Close() })
	if err := opened.prepareRepository(); err != nil {
		t.Fatal(err)
	}
	return opened
}

// put writes a file as the person would.
func put(t *testing.T, f *folder, name, content string) {
	t.Helper()
	full := filepath.Join(f.path, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func get(t *testing.T, f *folder, name string) string {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(f.path, filepath.FromSlash(name)))
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

func git(t *testing.T, f *folder, arguments ...string) {
	t.Helper()
	command := exec.Command("git", arguments...)
	command.Dir = f.path
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v: %s", arguments, err, output)
	}
}

func TestFoldersThatAreRefused(t *testing.T) {
	home, _ := os.UserHomeDir()
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{home, "/", file} {
		if _, err := openFolder(name); err == nil {
			t.Errorf("openFolder(%s) didn't fail", name)
		}
	}
	f := newFolder(t)
	inside, err := openFolder(filepath.Join(f.path, "inside"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = inside.root.Close() }()
	if err := inside.prepareRepository(); err == nil || !strings.Contains(err.Error(), "another git repository") {
		t.Errorf("a folder in another repository: %v", err)
	}
	t.Setenv("PATH", t.TempDir())
	if err := f.prepareRepository(); err == nil || !strings.Contains(err.Error(), "git-scm.com") {
		t.Errorf("without git: %v", err)
	}
}

func TestPathsThatAreRefused(t *testing.T) {
	refused := []string{
		"", "..", "../x", "/etc/passwd", "a/../../x", "a/./b", "a//b", "a/", `a\\b`, "C:/x", "a:stream", "a\nb",
		".git/config", ".GIT/config", ".git./config", "x/.git/hooks/pre-commit", "GIT~1/config", ".g\u200cit/config",
		".smarter/app.json", ".claude/settings.json", permissionsPath, ".env", "src/.ENV", "a.private.yaml",
	}
	for _, name := range refused {
		if checkPath(name) == nil {
			t.Errorf("checkPath(%q) allows it", name)
		}
	}
	for _, name := range []string{"README.md", "src/core/secrets/a.yaml", ".gitignore", ".github/workflows/x.yml", "año.md"} {
		if err := checkPath(name); err != nil {
			t.Errorf("checkPath(%q) = %v", name, err)
		}
	}
}

func TestLinksAreNotFollowed(t *testing.T) {
	f := newFolder(t)
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	for link, target := range map[string]string{"out": outside, "file": filepath.Join(outside, "secret"), "own": ".git"} {
		if err := os.Symlink(target, filepath.Join(f.path, link)); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"out/secret", "out/new", "file", "own/config"} {
		if _, _, err := f.read(name); err == nil {
			t.Errorf("read(%s) followed the link", name)
		}
		if err := f.write(name, "y"); err == nil {
			t.Errorf("write(%s) followed the link", name)
		}
	}
	names, err := f.names()
	if err != nil {
		t.Fatal(err)
	}
	if files, _, err := f.scan(names, noRules()); err != nil || len(files) != 0 {
		t.Errorf("scan() = %v, %v", files, err)
	}
}

func TestWriteKeepsTheModeAndLeavesNothingBehind(t *testing.T) {
	f := newFolder(t)
	if err := f.write("scripts/run.sh", "one"); err != nil {
		t.Fatal(err)
	}
	full := filepath.Join(f.path, "scripts", "run.sh")
	if err := os.Chmod(full, 0o755); err != nil { //nolint:gosec // G302: a script
		t.Fatal(err)
	}
	if err := f.write("scripts/run.sh", "two"); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(full)
	if err != nil || info.Mode().Perm() != 0o755 || get(t, f, "scripts/run.sh") != "two" {
		t.Errorf("mode %v, %v", info.Mode(), err)
	}
	if err := f.write("scripts", "x"); err == nil {
		t.Error("a folder was replaced by a file")
	}
	entries, _ := os.ReadDir(filepath.Join(f.path, markerFolder))
	if len(entries) != 0 {
		t.Errorf("left behind: %v", entries)
	}
}

func TestScan(t *testing.T) {
	f := newFolder(t)
	put(t, f, "README.md", "hello")
	put(t, f, ".gitignore", "ignored.txt\n")
	put(t, f, "ignored.txt", "x")
	put(t, f, ".env", "KEY=1")
	put(t, f, "logo.png", "\x89PNG\x00")
	put(t, f, "long.txt", strings.Repeat("a", maximumFileLength+1))
	put(t, f, "longer.txt", strings.Repeat("a", maximumFileLength*5))
	put(t, f, "private/a.txt", "x")
	put(t, f, "unwritable.md", "x")
	put(t, f, "deleted.md", "x")
	put(t, f, permissionsPath, "{}")
	f.skipped["unwritable.md"] = true
	git(t, f, "add", "deleted.md")
	if err := os.Remove(filepath.Join(f.path, "deleted.md")); err != nil {
		t.Fatal(err)
	}
	names, err := f.names()
	if err != nil {
		t.Fatal(err)
	}
	files, skipped, err := f.scan(names, rules{Deny: []string{"Read(private/**)"}})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"README.md": digestOf([]byte("hello")), ".gitignore": digestOf([]byte("ignored.txt\n")), permissionsPath: digestOf([]byte("{}"))}
	if len(files) != len(want) {
		t.Errorf("files = %v", files)
	}
	for name, digest := range want {
		if files[name] != digest {
			t.Errorf("files[%s] = %q", name, files[name])
		}
	}
	slices.Sort(skipped)
	if !slices.Equal(skipped, []string{"logo.png", "long.txt", "longer.txt", "private/a.txt", "unwritable.md"}) {
		t.Errorf("skipped = %v", skipped)
	}
}

func TestADigestIsReadAgainOnlyAfterAChange(t *testing.T) {
	f := newFolder(t)
	put(t, f, "a", "one")
	full := filepath.Join(f.path, "a")
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(full, old, old); err != nil {
		t.Fatal(err)
	}
	info, _ := os.Stat(full)
	first, err := f.digest("a", info)
	if err != nil || first != digestOf([]byte("one")) || f.hashes["a"].digest != first {
		t.Errorf("digest() = %s, %v", first, err)
	}
	f.hashes["a"] = hashed{modified: info.ModTime(), size: info.Size(), digest: "known"}
	if again, _ := f.digest("a", info); again != "known" {
		t.Errorf("the file was read again: %s", again)
	}
}

func TestTooManyFiles(t *testing.T) {
	f := newFolder(t)
	put(t, f, "a", "x")
	names := slices.Repeat([]string{"a"}, 1)
	for i := range maximumFolderFiles {
		name := "many/" + strings.Repeat("a", i%200+1) + string(rune('a'+i/200))
		put(t, f, name, "x")
		names = append(names, name)
	}
	if _, _, err := f.scan(names, noRules()); err == nil || !strings.Contains(err.Error(), ".gitignore") {
		t.Errorf("scan() = %v", err)
	}
}

func TestMarker(t *testing.T) {
	f := newFolder(t)
	if _, exists, err := f.readMarker(); exists || err != nil {
		t.Errorf("a new folder: %v, %v", exists, err)
	}
	known := marker{FolderID: newID(), ProjectID: "abc"}
	if err := f.writeMarker(known); err != nil {
		t.Fatal(err)
	}
	if again, exists, err := f.readMarker(); !exists || err != nil || again != known {
		t.Errorf("readMarker() = %v, %v, %v", again, exists, err)
	}
	put(t, f, markerPath, "{")
	if _, _, err := f.readMarker(); err == nil {
		t.Error("an invalid marker was read")
	}
}

func TestRemember(t *testing.T) {
	f := newFolder(t)
	if err := f.remember("make  lint"); err != nil {
		t.Fatal(err)
	}
	put(t, f, permissionsPath, `{"model":"<x>","permissions":{"allow":["Read"],"deny":["Bash(sudo *)"]}}`)
	if err := f.remember("make  lint"); err != nil {
		t.Fatal(err)
	}
	text := get(t, f, permissionsPath)
	found, err := parseRules([]byte(text))
	if err != nil || !slices.Equal(found.Allow, []string{"Read", "Bash(make lint)"}) || len(found.Deny) != 1 || !strings.Contains(text, "<x>") {
		t.Errorf("remember() wrote %s, %v", text, err)
	}
	put(t, f, permissionsPath, "{")
	if err := f.remember("ls"); err == nil {
		t.Error("invalid permissions were replaced")
	}
}
