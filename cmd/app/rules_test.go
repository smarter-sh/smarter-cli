package app

import (
	"encoding/json"
	"os"
	"testing"
)

// TestCommandDecisions reads the cases that the platform's own tests read, so
// that both sides decide the same.
func TestCommandDecisions(t *testing.T) {
	text, err := os.ReadFile("testdata/command-permissions.json")
	if err != nil {
		t.Fatal(err)
	}
	var document struct {
		Rules rules `json:"rules"`
		Cases []struct {
			Command  string   `json:"command"`
			Decision decision `json:"decision"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(text, &document); err != nil {
		t.Fatal(err)
	}
	if len(document.Cases) < 20 {
		t.Fatalf("only %d cases", len(document.Cases))
	}
	for _, test := range document.Cases {
		if got := document.Rules.decideCommand(test.Command); got != test.Decision {
			t.Errorf("decideCommand(%q) = %s, want %s", test.Command, got, test.Decision)
		}
	}
	everything := rules{Allow: []string{"Bash"}}
	if got := everything.decideCommand("whoami"); got != allow {
		t.Errorf("Bash allows whoami: got %s", got)
	}
	if got := everything.decideCommand("whoami; ls"); got != ask {
		t.Errorf("Bash asks about two commands: got %s", got)
	}
}

func TestFileDecisions(t *testing.T) {
	found := rules{
		Allow: []string{"Read(./**)", "Edit(src/*.yaml)", "Edit(docs/)", "Edit(a?c)", "Edit(notes)", "Edit(/top.md)"},
		Ask:   []string{"Edit(src/ask.yaml)"},
		Deny:  []string{"Edit(.claude/**)", "Read(**/*.private.yaml)", "Edit(*.key)", "Edit(!x)", "Bash(ls)"},
	}
	tests := []struct {
		tool, path string
		want       decision
	}{
		{"Read", "any/where.md", allow},
		{"Read", "x.private.yaml", deny},
		{"Read", "a/b/X.PRIVATE.yaml", deny},
		{"Edit", "src/a.yaml", allow},
		{"Edit", "src/deep/a.yaml", ask},
		{"Edit", "src/ask.yaml", ask},
		{"Edit", "docs/deep/a.md", allow},
		{"Edit", "docs", ask},
		{"Edit", "x/abc", allow},
		{"Edit", "x/a/c", ask},
		{"Edit", "x/notes/y", allow},
		{"Edit", "top.md", allow},
		{"Edit", "x/top.md", ask},
		{"Edit", ".Claude/settings.json", deny},
		{"Edit", "deep/my.key", deny},
		{"Edit", "README.md", ask},
	}
	for _, test := range tests {
		if got := found.decideFile(test.tool, test.path); got != test.want {
			t.Errorf("decideFile(%s, %s) = %s, want %s", test.tool, test.path, got, test.want)
		}
	}
	if got := (rules{Deny: []string{"Edit"}}).decideFile("Edit", "a"); got != deny {
		t.Errorf("Edit denies every file: got %s", got)
	}
}

func TestParseRules(t *testing.T) {
	found, err := parseRules([]byte(`{"permissions":{"allow":["Read"],"ask":null},"other":1}`))
	if err != nil || len(found.Allow) != 1 || found.Ask == nil || found.Deny == nil {
		t.Errorf("parseRules() = %+v, %v", found, err)
	}
	if found, err := parseRules([]byte("{")); err == nil || found.Allow == nil {
		t.Errorf("parseRules() of invalid JSON = %+v, %v", found, err)
	}
}

func TestCanRemember(t *testing.T) {
	for command, want := range map[string]bool{"make lint": true, "ls *": false, "ls; rm x": false, "": false} {
		if got := canRemember(command); got != want {
			t.Errorf("canRemember(%q) = %v", command, got)
		}
	}
}
