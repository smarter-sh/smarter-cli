package app

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/smarter-sh/smarter-cli/cmd"
)

// events reads what the command told a program.
func events(t *testing.T, output string) []event {
	t.Helper()
	var all []event
	lines := bufio.NewScanner(strings.NewReader(output))
	for lines.Scan() {
		var one event
		if err := json.Unmarshal(lines.Bytes(), &one); err != nil {
			t.Fatalf("%q isn't JSON: %v", lines.Text(), err)
		}
		all = append(all, one)
	}
	return all
}

func names(all []event) string {
	var found []string
	for _, one := range all {
		found = append(found, one.Event)
	}
	return strings.Join(found, " ")
}

func TestAProgramRunsTheCommand(t *testing.T) {
	const key = "a-key-that-no-command-may-read"
	p := newPlatform(t, map[string]string{
		"a.md": "a", permissionsPath: `{"permissions":{"allow":["Bash"]}}`,
	})
	faster(t)
	t.Setenv("SMARTER_API_KEY", key)
	f := newFolder(t)
	output := &screen{}
	ctx, disconnect := context.WithCancel(context.Background())
	defer disconnect()
	input, program := io.Pipe()
	go endWithInput(input, disconnect)
	ended := make(chan error, 1)
	go func() {
		ended <- connect(ctx, f.path, "abc", false, input, &reporter{output: output, isForProgram: true})
	}()
	eventually(t, "connected", func() bool { return strings.Contains(output.String(), `"connected"`) })

	result := p.ask(operation{Kind: "bash", Command: "env"})
	if result.Status != statusDone || !strings.Contains(result.Output, "GIT_EDITOR") || strings.Contains(result.Output, key) {
		t.Errorf("a command's environment: %+v", result)
	}
	p.mutex.Lock()
	p.refusals["next"] = []string{"outage", "outage"}
	p.mutex.Unlock()
	eventually(t, "connected again", func() bool { return strings.Count(output.String(), `"connected"`) == 2 })

	_ = program.Close()
	select {
	case err := <-ended:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("the command goes on without its program")
	}
	all := events(t, output.String())
	states := strings.ReplaceAll(names(all), eventActivity+" ", "")
	if states != "connecting connected unreachable connected disconnected" {
		t.Errorf("events: %s", names(all))
	}
	if last := all[len(all)-1]; last.Folder != f.path || !strings.HasPrefix(last.Project, "Clinic") || strings.Contains(last.Project, "\x1b") {
		t.Errorf("the last event: %+v", last)
	}
}

func TestAProgramIsToldWhyItEnded(t *testing.T) {
	newPlatform(t, nil)
	f := newFolder(t)
	put(t, f, "a.md", "a")
	output := &screen{}
	told := &reporter{output: output, isForProgram: true}
	err := connect(context.Background(), f.path, "abc", false, strings.NewReader("y\n"), told)
	if !errors.Is(err, errHasFiles) {
		t.Fatalf("a program is asked in a terminal: %v", err)
	}
	told.fail(err)
	told.fail(&endedError{&cmd.APIError{Status: 409, Code: "replaced", Message: "It was\nreplaced."}})
	told.fail(errors.New("no"))
	all := events(t, output.String())
	if names(all) != "failed failed failed" || all[0].Code != codeHasFiles || all[1].Code != "replaced" || all[1].Message != "It was replaced." || all[2].Code != "" {
		t.Errorf("events: %+v", all)
	}

	person := &screen{}
	(&reporter{output: person}).fail(err)
	if person.String() != "" {
		t.Error("a person reads the error twice")
	}
}
