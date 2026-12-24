package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTheRepositoryOfANewFolder(t *testing.T) {
	f := newFolder(t)
	put(t, f, permissionsPath, "{}")
	put(t, f, markerPath, "{}")
	// a second time changes nothing.
	before := get(t, f, ".git/info/exclude")
	if err := f.prepareRepository(); err != nil {
		t.Fatal(err)
	}
	if after := get(t, f, ".git/info/exclude"); after != before || strings.Count(after, permissionsPath) != 1 {
		t.Errorf("exclude = %q", after)
	}
	state, err := f.state()
	if err != nil {
		t.Fatal(err)
	}
	if state.Branch != "main" || state.HasCommits || len(state.Changes) != 0 || state.Remote != "" {
		t.Errorf("state() = %+v", state)
	}
}

func TestExcludeEndsTheLastLine(t *testing.T) {
	f := newFolder(t)
	name := filepath.Join(f.path, ".git", "info", "exclude")
	if err := os.WriteFile(name, []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := f.exclude("x"); err != nil || get(t, f, ".git/info/exclude") != "mine\n/x\n" {
		t.Errorf("exclude() = %v: %q", err, get(t, f, ".git/info/exclude"))
	}
}

func TestState(t *testing.T) {
	f := newFolder(t)
	put(t, f, "a.md", "a long enough text to be recognized\n")
	put(t, f, "b.md", "b")
	git(t, f, "add", "--all")
	git(t, f, "commit", "--message", "first")
	git(t, f, "remote", "add", "origin", "https://name:token@github.com/a/b.git?x=1")
	git(t, f, "mv", "a.md", "with space.md")
	put(t, f, "b.md", "changed")
	put(t, f, "new.md", "x")
	state, err := f.state()
	if err != nil {
		t.Fatal(err)
	}
	if state.Remote != "https://github.com/a/b.git" || state.Ahead != 1 || !state.HasCommits {
		t.Errorf("state() = %+v", state)
	}
	want := map[string]string{"with space.md": "R", "b.md": "M", "new.md": "??"}
	for _, change := range state.Changes {
		if want[change.Path] != change.Code {
			t.Errorf("change %+v", change)
		}
		delete(want, change.Path)
	}
	if len(want) != 0 {
		t.Errorf("missing: %v", want)
	}
	if f.isCommitted("new.md") || !f.isCommitted("b.md") {
		t.Error("isCommitted() is wrong")
	}
}

func TestParseStatus(t *testing.T) {
	output := "# branch.oid abc\x00# branch.head main\x00# branch.upstream origin/main\x00# branch.ab +2 -3\x00# odd\x00" +
		"u UU N... 100644 100644 100644 100644 h1 h2 h3 both sides.md\x001 M.\x00"
	state := parseStatus(output)
	if state.Ahead != 2 || state.Behind != 3 || !state.HasCommits || len(state.Changes) != 1 || state.Changes[0] != (gitChange{Path: "both sides.md", Code: "UU"}) {
		t.Errorf("parseStatus() = %+v", state)
	}
}

func TestWithoutCredentials(t *testing.T) {
	for remote, want := range map[string]string{
		"git@github.com:a/b.git":        "git@github.com:a/b.git",
		"https://token@github.com/a/b":  "https://github.com/a/b",
		"https://a:%zz@github.com/a/b":  "",
		"https://github.com/a/b#secret": "https://github.com/a/b",
	} {
		if got := withoutCredentials(remote); got != want {
			t.Errorf("withoutCredentials(%s) = %s", remote, got)
		}
	}
}

func TestGitFails(t *testing.T) {
	f := newFolder(t)
	if err := os.RemoveAll(filepath.Join(f.path, ".git")); err != nil {
		t.Fatal(err)
	}
	if _, err := f.names(); err == nil {
		t.Error("names() of no repository")
	}
	if _, err := f.state(); err == nil {
		t.Error("state() of no repository")
	}
	if err := f.exclude("x"); err == nil {
		t.Error("exclude() of no repository")
	}
}
