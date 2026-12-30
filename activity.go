package main

import (
	"encoding/json"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"
)

// A worker is the public state of one thread. Never keep a transcript, tool
// output, prompt, or intermediate reasoning in the display model.
type worker struct {
	ID, Project, Title, Activity string
	Updated                      time.Time
	Finished                     bool
}

type event struct {
	Timestamp string `json:"timestamp"`
	Ordinal   uint64 `json:"ordinal"`
	Type      string `json:"type"`
	Payload   item   `json:"payload"`
}

type item struct {
	agentInfo
	Source       json.RawMessage `json:"source"`
	HistoryStart uint64          `json:"subagent_history_start_ordinal"`

	Type      string          `json:"type"`
	ID        string          `json:"id"`
	SessionID string          `json:"session_id"`
	Cwd       string          `json:"cwd"`
	Role      string          `json:"role"`
	Phase     string          `json:"phase"`
	Name      string          `json:"name"`
	Tool      string          `json:"tool"`
	Input     string          `json:"input"`
	Arguments json.RawMessage `json:"arguments"`
	Command   json.RawMessage `json:"command"`
	Changes   json.RawMessage `json:"changes"`
	Item      *item           `json:"item"`
}

func (c *cursor) consume(line []byte, modified time.Time) {
	var e event
	if json.Unmarshal(line, &e) != nil {
		return
	}
	// A spawned thread can include the parent's rollout after its own
	// header. Only the first header belongs to this file, even on older
	// rollouts without ordinals.
	if e.Ordinal > 0 && e.Ordinal < c.historyStart {
		return
	}
	w := &c.worker
	p := e.Payload
	at, err := time.Parse(time.RFC3339Nano, e.Timestamp)
	if err != nil {
		at = modified
	}
	if e.Type == "session_meta" || e.Type == "turn_context" {
		if e.Type == "session_meta" {
			if c.haveMeta {
				return
			}
			c.haveMeta = true
			c.historyStart = p.HistoryStart
			w.Title = p.agentTitle()
			if p.ID != "" {
				w.ID = p.ID
			} else if p.SessionID != "" {
				w.ID = p.SessionID
			}
			if w.Updated.IsZero() {
				w.update("starting", at)
			}
		}
		if p.Cwd != "" {
			w.Project = base(p.Cwd)
		}
		return
	}
	if e.Type != "event_msg" && e.Type != "response_item" {
		return
	}
	if (p.Type == "item_completed" || p.Type == "item_started") && p.Item != nil {
		p = *p.Item
	}
	// Both CLI event names (snake_case) and desktop item names (PascalCase)
	// occur, sometimes side by side in the same rollout.
	switch strings.ToLower(strings.ReplaceAll(p.Type, "_", "")) {
	case "taskstarted", "turnstarted":
		w.update("thinking", at)
	case "usermessage":
		w.update("reading task", at)
	case "agentreasoning", "reasoning":
		w.update("thinking", at)
	case "message", "agentmessage":
		if p.Role == "user" {
			w.update("reading task", at)
		} else if p.Role == "assistant" || p.Role == "" {
			if p.Phase == "final_answer" {
				w.update("finish", at)
			} else {
				w.update("writing reply", at)
			}
		}
	case "taskcomplete", "taskcompleted", "turncomplete", "turncompleted", "turnaborted", "turnfailed", "taskaborted":
		w.update("finish", at)
	case "commandexecution", "execcommandbegin", "execcommandend":
		w.update(commandLabel(p.Command), at)
	case "filechange", "patchapplybegin", "patchapplyend":
		w.update(changeLabel(p.Changes), at)
	case "functioncall", "customtoolcall", "mcptoolcall", "mcptoolcallbegin", "mcptoolcallend":
		w.update(p.toolLabel(), at)
	case "websearchcall", "websearchbegin", "websearchend":
		w.update("searching web", at)
	case "imageview", "viewimagetoolcall":
		w.update("viewing image", at)
	case "contextcompaction", "contextcompacted":
		w.update("compacting", at)
	case "functioncalloutput", "customtoolcalloutput", "tokencount":
		// Keep the useful label while a command runs or its result comes in.
		if !w.Finished {
			w.update("", at)
		}
	}
}

func (w *worker) update(label string, at time.Time) {
	if label != "" || w.Activity == "" {
		if label == "" {
			label = "working"
		}
		w.Activity, w.Finished = label, label == "finish"
	}
	w.Updated = at
}

func base(path string) string {
	name := filepath.Base(strings.ReplaceAll(strings.TrimSpace(path), `\`, "/"))
	return strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) {
			return -1
		}
		return r
	}, name)
}

func changeLabel(raw json.RawMessage) string {
	var changes map[string]json.RawMessage
	if json.Unmarshal(raw, &changes) == nil && len(changes) > 0 {
		names := make([]string, 0, len(changes))
		for name := range changes {
			names = append(names, base(name))
		}
		sort.Strings(names)
		return "edit " + names[0]
	}
	var files []struct{ Path string }
	if json.Unmarshal(raw, &files) == nil && len(files) > 0 {
		return "edit " + base(files[0].Path)
	}
	return "editing files"
}

var (
	wrappedTool = regexp.MustCompile(`tools\.([A-Za-z0-9_]+)\s*\(`)
	wrappedCmd  = regexp.MustCompile(`\b(?:cmd|command)["']?\s*:\s*(?:String\.raw)?["'\x60]([^\r\n"'\x60]+)`)
	patchFile   = regexp.MustCompile(`\*\*\* (?:Add|Update|Delete) File: ([^\r\n]+)`)
	redirect    = regexp.MustCompile(`(?:^|\s)>>?\s*["']?([\w./-]+)`)
)

func (p item) toolLabel() string {
	name := p.Name
	if p.Tool != "" {
		name = p.Tool
	}
	if name == "exec" {
		if m := wrappedTool.FindStringSubmatch(p.Input); m != nil {
			name = m[1]
		}
	}
	switch name {
	case "shell", "shell_command", "exec_command":
		var args struct{ Cmd, Command json.RawMessage }
		raw := p.Arguments
		var text string
		if json.Unmarshal(raw, &text) == nil {
			raw = json.RawMessage(text)
		}
		if json.Unmarshal(raw, &args) == nil {
			if len(args.Cmd) != 0 {
				return commandLabel(args.Cmd)
			}
			return commandLabel(args.Command)
		}
		if m := wrappedCmd.FindStringSubmatch(p.Input); m != nil {
			return shellLabel(m[1])
		}
		return "running command"
	case "apply_patch":
		if m := patchFile.FindStringSubmatch(p.Input); m != nil {
			return "edit " + base(m[1])
		}
		return "editing files"
	case "write_stdin", "wait", "wait_agent":
		return ""
	case "view_image":
		return "viewing image"
	case "update_plan":
		return "planning"
	case "spawn_agent", "create_thread", "send_message", "send_message_to_thread":
		return "coordinating"
	case "request_user_input", "request_user_input_async":
		return "asking user"
	case "send_message_to_user_async":
		return "writing update"
	}
	switch {
	case strings.Contains(name, "imagegen"):
		return "making image"
	case strings.Contains(name, "web__"), strings.Contains(name, "web_search"):
		return "searching web"
	case strings.Contains(name, "github"):
		return "using GitHub"
	case strings.Contains(name, "browser"):
		return "browsing"
	}
	return "using tools"
}

func commandLabel(raw json.RawMessage) string {
	var cmd string
	if json.Unmarshal(raw, &cmd) == nil {
		return shellLabel(cmd)
	}
	var argv []string
	if json.Unmarshal(raw, &argv) == nil {
		if len(argv) >= 3 && known(base(argv[0]), "sh bash zsh fish dash") && strings.HasPrefix(argv[1], "-") && strings.Contains(argv[1], "c") {
			return shellLabel(argv[2])
		}
		return shellLabel(strings.Join(argv, " "))
	}
	return "running command"
}

// Describe the operation without printing arbitrary shell text, arguments,
// environment variables, or output. This is a labeler, not a shell parser.
func shellLabel(cmd string) string {
	for _, part := range strings.FieldsFunc(cmd, func(r rune) bool {
		return strings.ContainsRune(";&|\n", r)
	}) {
		fields := strings.Fields(part)
		if len(fields) == 0 {
			continue
		}
		bin := base(fields[0])
		switch bin {
		case "cd", "env", "export", "set":
			continue
		case "ls", "pwd", "tree":
			return "listing files"
		case "grep", "rg", "ag", "find", "fd":
			return "searching code"
		case "cat", "head", "tail", "less", "sed", "bat", "wc":
			if m := redirect.FindStringSubmatch(part); m != nil && m[1] != "/dev/null" {
				return "edit " + base(m[1])
			}
			for i := len(fields) - 1; i > 0; i-- {
				arg := strings.Trim(fields[i], "'\"")
				if !strings.HasPrefix(arg, "-") && strings.Contains(arg, ".") && !strings.ContainsAny(arg, "$=`<>:") {
					if bin == "sed" && strings.HasPrefix(fields[1], "-i") {
						return "edit " + base(arg)
					}
					return "read " + base(arg)
				}
			}
			return "reading files"
		case "git":
			if len(fields) > 1 && known(fields[1], "status diff log show branch restore switch add commit push fetch pull checkout rebase merge blame grep ls-files") {
				return "git " + fields[1]
			}
			return "using git"
		case "go", "cargo", "npm", "pnpm", "yarn", "bun", "make", "deno", "dotnet", "uv":
			for _, arg := range fields[1:] {
				if known(arg, "test check build fmt vet clippy lint install dev start typecheck tidy pytest publish") {
					return bin + " " + arg
				}
			}
			return "running " + bin
		case "pytest", "jest", "vitest":
			return "running tests"
		case "python", "python3":
			return "running Python"
		case "node", "ruby", "java", "swift", "docker":
			return "running " + bin
		case "gofmt", "prettier", "rustfmt":
			return "formatting"
		case "curl", "wget":
			return "fetching data"
		}
	}
	return "running command"
}

func known(word, words string) bool {
	return strings.Contains(" "+words+" ", " "+word+" ")
}
