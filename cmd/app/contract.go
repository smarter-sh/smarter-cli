/*
Copyright © 2026 Lawrence McDaniel <lpm0073@gmail.com>
Website: https://lawrencemcdaniel.com>
*/

package app

// The JSON that this command and the platform exchange. The platform's
// smarter.apps.frontoffice.appbuilder.folder.contract is the authority, and its
// OpenAPI document publishes it.

const (
	contractVersion = 1

	maximumFileLength    = 60_000 // characters
	maximumPathLength    = 255
	maximumFolderFiles   = 2_000
	maximumSentFiles     = 50
	maximumSentBytes     = 1_000_000
	maximumOutputLength  = 30_000
	maximumMessageLength = 2_000
	maximumNameLength    = 100
)

// The codes of the platform's refusals.
const (
	codeExpired = "expired"
)

// What became of an operation.
const (
	statusDone    = "done"
	statusAsk     = "ask"
	statusDenied  = "denied"
	statusRefused = "refused"
	statusChanged = "changed"
	statusFailed  = "failed"
	statusTimeout = "timeout"
)

type connectRequest struct {
	ProjectID       string `json:"projectId"`
	ContractVersion int    `json:"contractVersion"`
	ClientVersion   string `json:"clientVersion"`
	FolderID        string `json:"folderId"`
	FolderName      string `json:"folderName"`
	Computer        string `json:"computer"`
}

type connectResponse struct {
	ConnectionID string `json:"connectionId"`
	ProjectName  string `json:"projectName"`
	Files        int    `json:"files"`
	IsNewFolder  bool   `json:"isNewFolder"`
}

type connectedRequest struct {
	ProjectID    string `json:"projectId"`
	ConnectionID string `json:"connectionId"`
}

type folderFile struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

type gitChange struct {
	Path string `json:"path"`
	Code string `json:"code"`
}

type gitState struct {
	Branch     string      `json:"branch"`
	Remote     string      `json:"remote"`
	Ahead      int         `json:"ahead"`
	Behind     int         `json:"behind"`
	HasCommits bool        `json:"hasCommits"`
	Changes    []gitChange `json:"changes"`
}

type syncRequest struct {
	connectedRequest
	Files    map[string]string `json:"files"`
	Skipped  []string          `json:"skipped"`
	Contents []folderFile      `json:"contents"`
	Rules    rules             `json:"rules"`
	Git      gitState          `json:"git"`
}

type fileToWrite struct {
	Path           string `json:"path"`
	Content        string `json:"content"`
	ExpectedDigest string `json:"expectedDigest"`
}

type fileToDelete struct {
	Path           string `json:"path"`
	ExpectedDigest string `json:"expectedDigest"`
}

type syncResponse struct {
	Write     []fileToWrite  `json:"write"`
	Delete    []fileToDelete `json:"delete"`
	Send      []string       `json:"send"`
	Conflicts []string       `json:"conflicts"`
}

type operation struct {
	ID      string `json:"id"`
	Kind    string `json:"kind"`
	Path    string `json:"path"`
	Content string `json:"content"`
	// ExpectedDigest is the digest that the file must have, empty if there must
	// be no file, or nil to check nothing.
	ExpectedDigest *string `json:"expectedDigest"`
	Command        string  `json:"command"`
	IsApproved     bool    `json:"isApproved"`
	IsAlways       bool    `json:"isAlways"`
	TimeoutSeconds int     `json:"timeoutSeconds"`
}

type nextResponse struct {
	Operation *operation `json:"operation"`
}

type operationResult struct {
	Status   string  `json:"status"`
	Message  string  `json:"message"`
	Content  *string `json:"content"`
	ExitCode *int    `json:"exitCode"`
	Output   string  `json:"output"`
}

type resultRequest struct {
	connectedRequest
	OperationID string          `json:"operationId"`
	Result      operationResult `json:"result"`
}
