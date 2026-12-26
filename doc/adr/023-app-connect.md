# ADR-023: Connecting a Folder to App Builder

## Status

Accepted

## Context

Smarter App Builder, the assistant in the web console, designs an app with a person and writes its files. The files belong on the person's computer, in a git repository, where App Builder also needs to run commands. A browser can't do either, and the platform can't reach a computer behind a router. The platform's side is its ADR-052.

This command lets a server ask a person's computer to write files and to run commands, so it matters more than anything else here what it refuses.

## Decision

- `smarter app connect <folder> --project <id>` runs until Ctrl-C. It is the only command that does.
- The cli makes every request, with the person's api key, through `cmd.APIRequest` (ADR-008), to `/api/v1/cli/app/` (ADR-003). It asks for the next thing to do, and the platform answers as soon as there is one, or after about 24 seconds.
- **This computer decides.** The rules in the folder's `.claude/settings.local.json`, which Claude Code reads too, say which commands run without asking and which never do. The person is asked in the chat about every other one. A denied command doesn't run even if the platform says that the person agreed.
- A command line with a shell operator, a redirection or a substitution is taken apart: each part can deny it, and none can allow it.
- Whatever the rules say, the command never writes to `.git`, `.smarter`, `.claude` or `.env`, never follows a symbolic link, and never leaves the folder, which it opens as an `os.Root`. The platform may write the rules once, into a folder that has none. Rules that are committed to the repository aren't followed, because they may be somebody else's.
- A file is written only if it is still as App Builder last read it. A file that changed on both sides is left alone on both.
- `testdata/command-permissions.json` is a copy of the platform's cases, so that both sides decide the same about a command.
- With `--json_lines`, a program runs the command, e.g. the Smarter extension of VS Code. It prints one JSON object per line to stdout: an `event` (`connecting`, `connected`, `unreachable`, `activity`, `notice`, `disconnected` or `failed`), a `message` for the person, the `project` and the `folder`, and the `code` of a failure. It asks nothing: for a folder that has files, it fails with the code `folder_has_files`, and the program asks and passes `--yes`. It disconnects when its input is closed, so it doesn't outlive a program that crashed.
- A program passes the api key in `SMARTER_API_KEY`, because other programs can read a command line. The commands that App Builder runs then don't get that variable.

## Alternatives Considered

- A websocket. It would answer a little sooner, and needs a dependency, and a proxy that lets it through. Requests work wherever the other commands do.
- A separate program. People would have to install and update two.
- Rules on the platform. A mistake or a break-in there would then reach every computer.

## Consequences

- **Positive:**
  - The rules are a file that the person can read, and the same one that Claude Code uses.
  - Nothing listens on the person's computer.
- **Negative:**
  - A command that the person agrees to has all of their own rights. It isn't run in a sandbox.
  - The rules match a command's text. A deny rule stops the commands that it names, not every way to do the same.
  - Each connected folder keeps one request to the platform open.

## Related ADRs

- [ADR-003: The CLI API Only](003-cli-api-only.md)
- [ADR-008: HTTP Transport](008-http-transport.md)
- [ADR-016: Security](016-security.md)
- [ADR-018: One Package per Verb](018-package-per-verb.md)
