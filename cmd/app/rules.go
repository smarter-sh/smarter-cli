/*
Copyright © 2026 Lawrence McDaniel <lpm0073@gmail.com>
Website: https://lawrencemcdaniel.com>
*/

package app

import (
	"encoding/json"
	"regexp"
	"strings"
)

// The permissions of .claude/settings.local.json, which say what App Builder
// may do on this computer. A denied thing is never done, an allowed one is done
// without asking, and for anything else the person is asked first. Claude Code
// reads the same file.
//
// The platform reads its copy the same way, only to know when to ask.
// testdata/command-permissions.json, a copy of the platform's own, keeps both
// decisions about commands the same.

type decision string

const (
	allow decision = "allow"
	ask   decision = "ask"
	deny  decision = "deny"
)

type rules struct {
	Allow []string `json:"allow"`
	Ask   []string `json:"ask"`
	Deny  []string `json:"deny"`
}

// noRules has no rule, so that everything is asked. Its lists are empty, not
// null, in JSON.
func noRules() rules {
	return rules{Allow: []string{}, Ask: []string{}, Deny: []string{}}
}

// parseRules reads the rules from the file's text.
func parseRules(text []byte) (rules, error) {
	settings := struct {
		Permissions rules `json:"permissions"`
	}{Permissions: noRules()}
	if err := json.Unmarshal(text, &settings); err != nil {
		return noRules(), err
	}
	found := settings.Permissions
	for _, list := range []*[]string{&found.Allow, &found.Ask, &found.Deny} {
		if *list == nil {
			*list = []string{}
		}
	}
	return found, nil
}

var (
	// a tool's name, then a pattern in parentheses, e.g. Bash(git status*).
	rulePattern = regexp.MustCompile(`^(\w+)\((.*)\)$`)

	// each of these ends a command, starts another one inside it, or writes its
	// output to a file.
	shellCharacters = regexp.MustCompile("[;&|<>(){}`$\n\r]")

	// git's options that write a file, or run another program.
	gitEscapes = regexp.MustCompile(`(?:^|\s)(?:--output|--ext-diff|--textconv|--upload-pack|--exec|-c|-O)`)
)

// patternOf returns the pattern of a rule about a tool. A rule that is only the
// tool's name is about everything that the tool does.
func patternOf(rule, tool string) (pattern string, isEverything, ok bool) {
	if rule == tool {
		return "", true, true
	}
	parts := rulePattern.FindStringSubmatch(rule)
	if parts == nil || parts[1] != tool {
		return "", false, false
	}
	return parts[2], false, true
}

// matchesCommand reports whether a rule is about a single command. A * in the
// rule stands for any text.
func matchesCommand(rule, command string) bool {
	pattern, isEverything, ok := patternOf(rule, "Bash")
	if !ok || isEverything {
		return ok
	}
	// Claude Code also writes "git status:*" for "git status" and anything after it.
	pattern = strings.ReplaceAll(pattern, ":*", "*")
	literals := strings.Split(pattern, "*")
	for i, literal := range literals {
		literals[i] = regexp.QuoteMeta(literal)
	}
	return regexp.MustCompile(`(?s)^` + strings.Join(literals, ".*") + `$`).MatchString(command)
}

// singleCommands takes a command line apart where the shell would, and makes
// the spaces between words single.
func singleCommands(command string) []string {
	var commands []string
	for _, part := range shellCharacters.Split(command, -1) {
		if words := strings.Join(strings.Fields(part), " "); words != "" {
			commands = append(commands, words)
		}
	}
	return commands
}

// isPlain reports whether a command line does one thing, which its first words
// say.
func isPlain(command string) bool {
	return !shellCharacters.MatchString(command) && !gitEscapes.MatchString(command)
}

func anyMatches(list []string, matches func(rule string) bool) bool {
	for _, rule := range list {
		if matches(rule) {
			return true
		}
	}
	return false
}

// decideCommand returns what the rules say of a command line. It is denied if
// a rule denies any command in it, and allowed only if it is a single one.
func (r rules) decideCommand(command string) decision {
	commands := singleCommands(command)
	for _, single := range commands {
		if anyMatches(r.Deny, func(rule string) bool { return matchesCommand(rule, single) }) {
			return deny
		}
	}
	if !isPlain(command) || len(commands) != 1 {
		return ask
	}
	matches := func(rule string) bool { return matchesCommand(rule, commands[0]) }
	if anyMatches(r.Ask, matches) {
		return ask
	}
	if anyMatches(r.Allow, matches) {
		return allow
	}
	return ask
}

// canRemember reports whether a rule for exactly this command can be added: a
// * in it would make the rule one for other commands too.
func canRemember(command string) bool {
	return isPlain(command) && len(singleCommands(command)) == 1 && !strings.Contains(command, "*")
}

// matchesFile reports whether a rule about Read or Edit names a file. Its
// pattern has the form of a .gitignore's. A rule that denies ignores case, as
// the disks of macOS and Windows do.
func matchesFile(rule, tool, path string, ignoreCase bool) bool {
	pattern, isEverything, ok := patternOf(rule, tool)
	if !ok || isEverything {
		return ok
	}
	expression := filePattern(strings.TrimPrefix(pattern, "./"))
	if expression == "" {
		return false
	}
	if ignoreCase {
		expression = "(?i)" + expression
	}
	compiled, err := regexp.Compile(expression)
	return err == nil && compiled.MatchString(path)
}

// filePattern turns a .gitignore's pattern into a regular expression. A pattern
// with a slash starts at the folder's root, one without matches at any depth,
// and either also covers everything in a folder that it names.
func filePattern(pattern string) string {
	isFolder := strings.HasSuffix(pattern, "/")
	pattern = strings.TrimSuffix(pattern, "/")
	if pattern == "" || strings.HasPrefix(pattern, "!") || strings.HasPrefix(pattern, "#") {
		return ""
	}
	var expression strings.Builder
	expression.WriteString("^")
	if !strings.Contains(pattern, "/") {
		expression.WriteString("(?:.*/)?")
	}
	rest := strings.TrimPrefix(pattern, "/")
	for rest != "" {
		switch {
		case strings.HasPrefix(rest, "**/"):
			expression.WriteString("(?:.*/)?")
			rest = rest[3:]
		case strings.HasPrefix(rest, "**"):
			expression.WriteString(".*")
			rest = rest[2:]
		case rest[0] == '*':
			expression.WriteString("[^/]*")
			rest = rest[1:]
		case rest[0] == '?':
			expression.WriteString("[^/]")
			rest = rest[1:]
		default:
			end := strings.IndexAny(rest, "*?")
			if end < 0 {
				end = len(rest)
			}
			expression.WriteString(regexp.QuoteMeta(rest[:end]))
			rest = rest[end:]
		}
	}
	if isFolder {
		expression.WriteString("/.*$")
	} else {
		expression.WriteString("(?:/.*)?$")
	}
	return expression.String()
}

// decideFile returns what the rules say of reading ("Read") or changing
// ("Edit") a file.
func (r rules) decideFile(tool, path string) decision {
	if anyMatches(r.Deny, func(rule string) bool { return matchesFile(rule, tool, path, true) }) {
		return deny
	}
	matches := func(rule string) bool { return matchesFile(rule, tool, path, false) }
	if anyMatches(r.Ask, matches) {
		return ask
	}
	if anyMatches(r.Allow, matches) {
		return allow
	}
	return ask
}
