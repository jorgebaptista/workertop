# workertop

A tiny animated terminal office for your local Codex sessions. Each worker's monitor shows the repo, the Codex task title, and the latest activity.

[![Workertop demo showing workers arriving, editing files, running tests, finishing, and leaving](docs/workertop.gif)](https://raw.githubusercontent.com/pereira0x/workertop/main/docs/workertop-demo.mp4)

[30-second demo in 1080p (MP4)](https://raw.githubusercontent.com/pereira0x/workertop/main/docs/workertop-demo.mp4)

## Install

You'll need Go 1.22.1 or later and a UTF-8 terminal.

```sh
go install github.com/pereira0x/workertop@latest
workertop
```

To run `workertop` from anywhere, make sure Go's binary directory is on your `PATH`. This is usually `~/go/bin` unless you've set `GOBIN` or `GOPATH`.

## Try the demo

```sh
workertop --demo --once    # Play for 30 seconds and exit
workertop --demo           # Loop until you quit
```

The demo uses simulated sessions and skips your local logs. The video shows an 84×24 terminal. On a larger screen, add `--max 4` for the same cast.

Press **q**, **Esc**, or **Ctrl+C** to exit.

## Watch live sessions

Run `workertop` alongside Codex. The monitor frame shows the project directory and the last four characters of the session ID. The task title appears in gold above the live activity. Long titles scroll, pausing at each end. When Codex starts a subagent, its monitor shows the assigned task name until Codex saves a title.

- Start a session and a worker walks in. Their monitor updates as Codex reads files, edits code, runs commands, or writes a reply.
- A completed or stopped turn displays `✓ finish`. A follow-up in the same thread wakes the worker at the same desk.
- After five minutes without activity the worker walks out. A waiting worker can then take the seat.
- The room fits four desks at 80×24 and up to eight by default. Resize the terminal to change the layout. Extra sessions appear in the footer as `X working outside the room`. The smallest room is 28×11.

```sh
workertop --max 3                     # Use at most three desks
workertop --sessions /path/to/logs    # Watch another sessions directory
```

## Local data

Workertop checks for changes to JSONL files under `$CODEX_HOME/sessions` or `~/.codex/sessions` once a second. It follows existing files and discovers new ones, including resumed sessions in older date folders. It never writes to the logs or connects to a server.

Workertop matches saved titles to session IDs in `session_index.jsonl`, next to the `sessions` directory. For subagents without a saved title, it reads the task name from the agent path (for example, `/root/review_ui` shows as `review_ui`), then tries the nickname or role. Renaming a thread updates its title without changing its seat or idle timer. Workertop never generates titles or falls back to displaying your prompt.

Activity labels are inferred from Codex events. If you're sharing your screen, remember that saved titles and project and file names are visible. Replies, full shell commands, and tool output stay off the display. Sessions that don't write local logs won't appear.

## Build from source

```sh
git clone https://github.com/pereira0x/workertop.git
cd workertop
go test ./...
go build -o workertop .
./workertop
```
