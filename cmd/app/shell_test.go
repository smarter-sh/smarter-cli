package app

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestRun(t *testing.T) {
	f := newFolder(t)
	put(t, f, "a.md", "x")
	result := f.run(context.Background(), "ls; echo wrong >&2; exit 3", 10*time.Second)
	if result.Status != statusDone || result.ExitCode == nil || *result.ExitCode != 3 || result.Output != "a.md\nwrong\n" {
		t.Errorf("run() = %+v", result)
	}
	result = f.run(context.Background(), "read answer; echo done", 10*time.Second)
	if result.Output != "done\n" {
		t.Errorf("a command that asks: %+v", result)
	}
}

func TestACommandThatRunsForTooLong(t *testing.T) {
	f := newFolder(t)
	start := time.Now()
	result := f.run(context.Background(), "echo begun; sleep 30 & sleep 30", 300*time.Millisecond)
	if result.Status != statusTimeout || result.ExitCode != nil || !strings.Contains(result.Output, "begun") {
		t.Errorf("run() = %+v", result)
	}
	if time.Since(start) > 5*time.Second {
		t.Error("what the command started wasn't stopped")
	}
}

func TestALongOutputKeepsBothEnds(t *testing.T) {
	f := newFolder(t)
	result := f.run(context.Background(), "echo first; seq 1 20000; echo last", 10*time.Second)
	if len(result.Output) > maximumOutputLength || !strings.HasPrefix(result.Output, "first") || !strings.HasSuffix(result.Output, "last\n") || !strings.Contains(result.Output, "left out") {
		t.Errorf("%d characters", len(result.Output))
	}
}

func TestWithoutAShell(t *testing.T) {
	f := newFolder(t)
	t.Setenv("PATH", t.TempDir())
	if result := f.run(context.Background(), "ls", time.Second); result.Status != statusFailed {
		t.Errorf("run() = %+v", result)
	}
}
