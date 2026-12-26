package app

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/smarter-sh/smarter-cli/cmd"
)

const testConnection = "0123456789abcdef0123456789abcdef"

// platform is a stand-in for App Builder's routes, which keeps a project's
// files as the platform does.
type platform struct {
	t     *testing.T
	mutex sync.Mutex

	files     map[string]string // the project's own copy
	synced    map[string]string // what both sides last had
	skipped   []string
	rules     rules
	conflicts []string
	connects  int
	ended     bool
	refusals  map[string][]string // the codes that a route's next requests are refused with

	operations chan operation
	results    chan operationResult
}

func newPlatform(t *testing.T, files map[string]string) *platform {
	p := &platform{
		t: t, files: files, synced: map[string]string{}, refusals: map[string][]string{},
		operations: make(chan operation, 1), results: make(chan operationResult, 1),
	}
	newMockAPIServer(t, p.serve)
	return p
}

func (p *platform) serve(w http.ResponseWriter, r *http.Request) {
	route := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/v1/cli/app/"), "/")
	body, _ := io.ReadAll(r.Body)
	p.mutex.Lock()
	codes := p.refusals[route]
	if len(codes) > 0 {
		p.refusals[route] = codes[1:]
	}
	p.mutex.Unlock()
	if len(codes) > 0 {
		status := http.StatusConflict
		if codes[0] == "outage" {
			status = http.StatusInternalServerError
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{"error":"It was ` + codes[0] + `.","code":"` + codes[0] + `"}`))
		return
	}
	_ = json.NewEncoder(w).Encode(p.answer(route, body))
}

func (p *platform) answer(route string, body []byte) any {
	switch route {
	case "connect":
		p.mutex.Lock()
		defer p.mutex.Unlock()
		p.connects++
		return connectResponse{ConnectionID: testConnection, ProjectName: "Clinic\x1b[31m", Files: len(p.files)}
	case "sync":
		var request syncRequest
		if err := json.Unmarshal(body, &request); err != nil || request.ConnectionID != testConnection {
			p.t.Errorf("sync: %v, %+v", err, request.connectedRequest)
		}
		return p.compare(request)
	case "next":
		select {
		case next := <-p.operations:
			return nextResponse{Operation: &next}
		case <-time.After(20 * time.Millisecond):
			return nextResponse{}
		}
	case "result":
		var request resultRequest
		if err := json.Unmarshal(body, &request); err != nil {
			p.t.Error(err)
		}
		p.results <- request.Result
	case "disconnect":
		p.mutex.Lock()
		defer p.mutex.Unlock()
		p.ended = true
	default:
		p.t.Errorf("no such route: %s", route)
	}
	return map[string]bool{"accepted": true}
}

func (p *platform) digest(name string) string {
	if content, exists := p.files[name]; exists {
		return digestOf([]byte(content))
	}
	return ""
}

// compare does what the platform's plan_sync does.
func (p *platform) compare(request syncRequest) syncResponse {
	p.mutex.Lock()
	defer p.mutex.Unlock()
	p.rules = request.Rules
	p.skipped = request.Skipped
	for _, file := range request.Contents {
		p.files[file.Path] = file.Content
	}
	answer := syncResponse{Conflicts: p.conflicts}
	names := map[string]bool{}
	for name := range p.files {
		names[name] = true
	}
	for name := range request.Files {
		names[name] = true
	}
	for name := range names {
		here, there := p.digest(name), request.Files[name]
		content, exists := p.files[name]
		switch {
		case slices.Contains(request.Skipped, name):
		case here == there:
			p.synced[name] = here
		case there != p.synced[name] && there == "":
			delete(p.files, name)
		case there != p.synced[name]:
			answer.Send = append(answer.Send, name)
		case exists:
			answer.Write = append(answer.Write, fileToWrite{Path: name, Content: content, ExpectedDigest: there})
		default:
			answer.Delete = append(answer.Delete, fileToDelete{Path: name, ExpectedDigest: there})
		}
	}
	return answer
}

func (p *platform) file(name string) string {
	p.mutex.Lock()
	defer p.mutex.Unlock()
	return p.files[name]
}

// ask gives the cli an operation, and returns its result.
func (p *platform) ask(asked operation) operationResult {
	p.t.Helper()
	asked.ID = testConnection
	if asked.TimeoutSeconds == 0 {
		asked.TimeoutSeconds = 10
	}
	p.operations <- asked
	select {
	case result := <-p.results:
		return result
	case <-time.After(20 * time.Second):
		p.t.Fatalf("no result of %+v", asked)
		return operationResult{}
	}
}

// screen is what the person reads.
type screen struct {
	mutex sync.Mutex
	text  bytes.Buffer
}

func (s *screen) Write(data []byte) (int, error) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	return s.text.Write(data)
}

func (s *screen) String() string {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	return s.text.String()
}

// eventually waits for something that another goroutine does.
func eventually(t *testing.T, what string, happened func() bool) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for !happened() {
		if time.Now().After(deadline) {
			t.Fatalf("it never happened: %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func faster(t *testing.T) {
	t.Helper()
	old := normalPace
	normalPace = pace{scan: 20 * time.Millisecond, sync: time.Hour, settle: time.Millisecond, retry: time.Millisecond}
	t.Cleanup(func() { normalPace = old })
	withViperValue(t, "max_retries", 0)
}

// start runs the command as the person does, and returns the folder, what it
// says, and a function that presses Ctrl-C.
func start(t *testing.T, p *platform, f *folder) (*screen, func() error) {
	t.Helper()
	faster(t)
	output := &screen{}
	ctx, cancel := context.WithCancel(context.Background())
	ended := make(chan error, 1)
	go func() { ended <- connect(ctx, f.path, "abc", true, strings.NewReader(""), &reporter{output: output}) }()
	stop := func() error {
		cancel()
		select {
		case err := <-ended:
			ended <- err
			return err
		case <-time.After(20 * time.Second):
			t.Fatal("the command didn't end")
			return nil
		}
	}
	t.Cleanup(func() { _ = stop() })
	eventually(t, "connected", func() bool {
		return strings.Contains(output.String(), "Connected.") || len(ended) > 0
	})
	return output, stop
}

func TestAnAppFromBeginningToEnd(t *testing.T) {
	permissions := `{"permissions":{"allow":["Edit(./**)","Bash(git status*)"],"ask":["Edit(CLAUDE.md)"],"deny":["Edit(locked/**)","Read(locked/**)","Bash(sudo *)"]}}`
	p := newPlatform(t, map[string]string{"docs/Design.md": "# Goals", permissionsPath: permissions, ".gitignore": "secret.txt\n"})
	f := newFolder(t)
	put(t, f, "mine.md", "my own notes")
	output, stop := start(t, p, f)

	// both sides have every file, and the rules arrived.
	if get(t, f, "docs/Design.md") != "# Goals" || get(t, f, permissionsPath) != permissions || p.file("mine.md") != "my own notes" {
		t.Error("the sides differ")
	}
	if len(p.rules.Deny) != 3 || strings.Contains(output.String(), "\x1b") {
		t.Errorf("rules %+v, output %q", p.rules, output)
	}

	// what the person changes and deletes reaches the project.
	put(t, f, "docs/Design.md", "# New goals")
	if err := os.Remove(filepath.Join(f.path, "mine.md")); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the changes arrive", func() bool { return p.file("docs/Design.md") == "# New goals" && p.file("mine.md") == "" })

	// App Builder's files.
	old, current, none := digestOf([]byte("# Goals")), digestOf([]byte("# New goals")), ""
	tests := []struct {
		name  string
		asked operation
		want  string
	}{
		{"read", operation{Kind: "read", Path: "docs/Design.md"}, statusDone},
		{"read the rules", operation{Kind: "read", Path: permissionsPath}, statusDone},
		{"read nothing", operation{Kind: "read", Path: "none.md"}, statusFailed},
		{"read a denied file", operation{Kind: "read", Path: "locked/a"}, statusDenied},
		{"read outside", operation{Kind: "read", Path: "../x"}, statusRefused},
		{"write an old version", operation{Kind: "write", Path: "docs/Design.md", Content: "x", ExpectedDigest: &old}, statusChanged},
		{"write", operation{Kind: "write", Path: "docs/Design.md", Content: "# Better", ExpectedDigest: &current}, statusDone},
		{"write a new file", operation{Kind: "write", Path: "src/a.yaml", Content: "a: 1", ExpectedDigest: &none}, statusDone},
		{"write a new file again", operation{Kind: "write", Path: "src/a.yaml", Content: "a: 2", ExpectedDigest: &none}, statusChanged},
		{"write without asking", operation{Kind: "write", Path: "CLAUDE.md", Content: "x"}, statusAsk},
		{"write a denied file", operation{Kind: "write", Path: "locked/a", IsApproved: true}, statusDenied},
		{"write the rules", operation{Kind: "write", Path: permissionsPath, Content: "{}", IsApproved: true}, statusRefused},
		{"write git's files", operation{Kind: "write", Path: ".git/hooks/pre-commit", IsApproved: true}, statusRefused},
		{"delete", operation{Kind: "delete", Path: "src/a.yaml"}, statusDone},
		{"delete again", operation{Kind: "delete", Path: "src/a.yaml", ExpectedDigest: &old}, statusDone},
		{"an allowed command", operation{Kind: "bash", Command: "git status"}, statusDone},
		{"a denied command", operation{Kind: "bash", Command: "ls; sudo ls", IsApproved: true}, statusDenied},
		{"another command", operation{Kind: "bash", Command: "ls"}, statusAsk},
		{"an approved command", operation{Kind: "bash", Command: "ls", IsApproved: true, IsAlways: true}, statusDone},
		{"a remembered command", operation{Kind: "bash", Command: "ls"}, statusDone},
		{"something new", operation{Kind: "fly"}, statusRefused},
	}
	for _, test := range tests {
		if got := p.ask(test.asked); got.Status != test.want {
			t.Errorf("%s: %+v, want %s", test.name, got, test.want)
		}
	}
	if get(t, f, "docs/Design.md") != "# Better" {
		t.Error("the file wasn't written")
	}
	eventually(t, "the rule arrives", func() bool { return strings.Contains(p.file(permissionsPath), "Bash(ls)") })

	if err := stop(); err != nil {
		t.Errorf("the command failed: %v", err)
	}
	if !p.ended || !strings.Contains(output.String(), "Your files stay") {
		t.Errorf("it didn't disconnect: %s", output)
	}

	// the same folder connects again without a question, and to no other project.
	if known, exists, _ := f.readMarker(); !exists || known.ProjectID != "abc" {
		t.Errorf("marker %+v", known)
	}
	err := connect(context.Background(), f.path, "other", false, strings.NewReader(""), &reporter{output: io.Discard})
	if err == nil || !strings.Contains(err.Error(), "belongs to another") {
		t.Errorf("another project: %v", err)
	}
}

func TestFilesThatCannotBeWritten(t *testing.T) {
	p := newPlatform(t, map[string]string{".gitignore": "ignored.md\n", "ignored.md": "theirs", ".claude/settings.json": "{}", "a.md": "a"})
	p.conflicts = []string{"both.md"}
	f := newFolder(t)
	put(t, f, "ignored.md", "mine")
	put(t, f, ".gitignore", "ignored.md\n")
	output, _ := start(t, p, f)
	if get(t, f, "ignored.md") != "mine" || get(t, f, "a.md") != "a" {
		t.Error("the files are wrong")
	}
	slices.Sort(p.skipped)
	if !slices.Equal(p.skipped, []string{".claude/settings.json", "ignored.md"}) {
		t.Errorf("skipped = %v", p.skipped)
	}
	for _, text := range []string{"ignored.md was left alone", "settings.json was left alone", "both.md changed both"} {
		if strings.Count(output.String(), text) != 1 {
			t.Errorf("%q isn't said once: %s", text, output)
		}
	}
}

func TestDeletedInTheProject(t *testing.T) {
	p := newPlatform(t, map[string]string{"a.md": "a", "b.md": "b"})
	f := newFolder(t)
	_, stop := start(t, p, f)
	if err := stop(); err != nil {
		t.Fatal(err)
	}
	p.mutex.Lock()
	delete(p.files, "a.md")
	p.mutex.Unlock()
	start(t, p, f)
	if _, err := os.Stat(filepath.Join(f.path, "a.md")); err == nil {
		t.Error("the file wasn't deleted")
	}
}

func TestLosingTheConnection(t *testing.T) {
	p := newPlatform(t, map[string]string{})
	f := newFolder(t)
	output, stop := start(t, p, f)
	p.mutex.Lock()
	p.refusals["next"] = []string{"outage", "expired"}
	p.mutex.Unlock()
	eventually(t, "connected again", func() bool { return strings.Contains(output.String(), "Connected again") })
	if !strings.Contains(output.String(), "can't be reached") || p.connects != 2 {
		t.Errorf("%d connections: %s", p.connects, output)
	}
	p.mutex.Lock()
	p.refusals["sync"] = []string{"outage", "expired"}
	p.mutex.Unlock()
	put(t, f, "a.md", "a")
	eventually(t, "the change arrives", func() bool { return p.file("a.md") == "a" })
	p.mutex.Lock()
	p.refusals["next"] = []string{"replaced"}
	p.mutex.Unlock()
	eventually(t, "the refusal is used", func() bool {
		p.mutex.Lock()
		defer p.mutex.Unlock()
		return len(p.refusals["next"]) == 0
	})
	time.Sleep(100 * time.Millisecond)
	if err := stop(); err == nil || err.Error() != "It was replaced." {
		t.Errorf("the command ended with %v", err)
	}
	if p.ended {
		t.Error("it disconnected the other folder")
	}
}

func TestReconnectingFails(t *testing.T) {
	p := newPlatform(t, nil)
	p.refusals["connect"] = []string{"outage", "not_found"}
	faster(t)
	current := newSession(newFolder(t), "abc", &reporter{output: io.Discard})
	expired := &cmd.APIError{Status: http.StatusConflict, Code: codeExpired}
	if err := current.recover(context.Background(), "x", expired); err != nil {
		t.Errorf("an outage ends the session: %v", err)
	}
	if err := current.recover(context.Background(), "x", expired); err == nil {
		t.Error("a project that is gone doesn't end the session")
	}
}

func TestRulesThatAreNotFollowed(t *testing.T) {
	output := &screen{}
	f := newFolder(t)
	current := newSession(f, "abc", &reporter{output: output})
	put(t, f, permissionsPath, "{")
	current.rules()
	put(t, f, permissionsPath, `{"permissions":{"allow":["Bash"]}}`)
	if got := current.rules(); len(got.Allow) != 1 {
		t.Errorf("rules() = %+v", got)
	}
	git(t, f, "add", "--force", permissionsPath)
	if got := current.rules(); len(got.Allow) != 0 {
		t.Errorf("rules that came with the repository are followed: %+v", got)
	}
	current.rules()
	text := output.String()
	if !strings.Contains(text, "valid JSON") || strings.Count(text, "somebody else's") != 1 {
		t.Errorf("it said %s", text)
	}
}

func TestReasonsNotToConnect(t *testing.T) {
	p := newPlatform(t, map[string]string{})
	f := newFolder(t)
	try := func(projectID, reply string) string {
		if err := connect(context.Background(), f.path, projectID, false, strings.NewReader(reply), &reporter{output: io.Discard}); err != nil {
			return err.Error()
		}
		return ""
	}
	if got := try(" ", ""); !strings.Contains(got, "--project") {
		t.Errorf("without a project: %s", got)
	}
	put(t, f, "a.md", "a")
	if got := try("abc", "\n"); got != "nothing was changed" {
		t.Errorf("without agreeing: %s", got)
	}
	p.refusals["connect"] = []string{"not_found"}
	if got := try("abc", "Yes\n"); !strings.Contains(got, "not_found") {
		t.Errorf("no such project: %s", got)
	}
	if _, exists, _ := f.readMarker(); exists {
		t.Error("a folder that wasn't connected has a marker")
	}
	p.refusals["sync"] = []string{"invalid"}
	if got := try("abc", "y\n"); !strings.Contains(got, "invalid") {
		t.Errorf("the comparison fails: %s", got)
	}
	put(t, f, markerPath, "{")
	if got := try("abc", ""); !strings.Contains(got, markerPath) {
		t.Errorf("a broken marker: %s", got)
	}
	withViperValue(t, "timeout", time.Second)
	if got := try("abc", ""); !strings.Contains(got, "--timeout") {
		t.Errorf("a short timeout: %s", got)
	}
	if err := connect(context.Background(), string(filepath.Separator), "abc", false, nil, &reporter{output: io.Discard}); err == nil {
		t.Error("a short timeout is refused first")
	}
}

func TestOnlyWhatFitsIsSent(t *testing.T) {
	f := newFolder(t)
	current := newSession(f, "abc", &reporter{output: io.Discard})
	send := []string{"none.md"}
	for i := range maximumSentFiles + 5 {
		name := strings.Repeat("a", i+1)
		put(t, f, name, "x")
		send = append(send, name)
	}
	request, err := current.describe(send)
	if err != nil || len(request.Contents) != maximumSentFiles {
		t.Errorf("%d files, %v", len(request.Contents), err)
	}
}

func TestTheCommand(t *testing.T) {
	cmd.SetExitFunc(func(int) { panic("exit") })
	t.Cleanup(func() { cmd.SetExitFunc(nil) })
	defer func() {
		if recover() == nil {
			t.Error("a failure doesn't exit")
		}
	}()
	connectCmd.Run(connectCmd, []string{t.TempDir()})
}
