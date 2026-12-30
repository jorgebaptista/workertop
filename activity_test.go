package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestActivity(t *testing.T) {
	tests := []struct{ event, label string }{
		{`{"type":"event_msg","payload":{"type":"task_started"}}`, "thinking"},
		{`{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"private"}]}}`, "reading task"},
		{`{"type":"response_item","payload":{"type":"function_call","name":"exec_command","arguments":"{\"cmd\":\"cd /tmp && go test ./...\"}"}}`, "go test"},
		{`{"type":"response_item","payload":{"type":"function_call","name":"shell","arguments":{"command":["zsh","-lc","git status --porcelain"]}}}`, "git status"},
		{`{"type":"response_item","payload":{"type":"custom_tool_call","name":"exec","input":"text(await tools.exec_command({cmd:'npm run build'}))"}}`, "npm build"},
		{`{"type":"response_item","payload":{"type":"custom_tool_call","name":"exec","input":"text(await tools.apply_patch('*** Begin Patch\n*** Update File: internal/main.go\n'))"}}`, "edit main.go"},
		{`{"type":"response_item","payload":{"type":"custom_tool_call","name":"apply_patch","input":"*** Begin Patch\n*** Add File: src/site.js\n"}}`, "edit site.js"},
		{`{"type":"event_msg","payload":{"type":"exec_command_end","command":["/bin/bash","-lc","rg 'private' docs"]}}`, "searching code"},
		{`{"type":"event_msg","payload":{"type":"item_completed","item":{"type":"CommandExecution","command":["/bin/zsh","-lc","cat ./src/room.go"],"aggregated_output":"private"}}}`, "read room.go"},
		{`{"type":"event_msg","payload":{"type":"item_completed","item":{"type":"FileChange","changes":{"/tmp/app.vue":{"type":"update"}}}}}`, "edit app.vue"},
		{`{"type":"event_msg","payload":{"type":"patch_apply_begin","changes":[{"path":"src/layout.rs","diff":"private"}]}}`, "edit layout.rs"},
		{`{"type":"event_msg","payload":{"type":"item_completed","item":{"type":"Reasoning","raw_content":"private"}}}`, "thinking"},
		{`{"type":"event_msg","payload":{"type":"item_completed","item":{"type":"AgentMessage","phase":"commentary"}}}`, "writing reply"},
		{`{"type":"event_msg","payload":{"type":"item_completed","item":{"type":"AgentMessage","phase":"final_answer"}}}`, "finish"},
		{`{"type":"response_item","payload":{"type":"message","role":"assistant","phase":"final_answer"}}`, "finish"},
		{`{"type":"event_msg","payload":{"type":"turn_aborted"}}`, "finish"},
		{`{"type":"event_msg","payload":{"type":"task_complete","last_agent_message":"private"}}`, "finish"},
	}
	now := time.Now()
	for _, tt := range tests {
		var w cursor
		w.consume([]byte(tt.event), now)
		if w.Activity != tt.label || w.Finished != (tt.label == "finish") || !w.Updated.Equal(now) {
			t.Errorf("for %s got %+v, want %q", tt.event, w, tt.label)
		}
	}
}

func TestActivityDoesNotExposeContent(t *testing.T) {
	var w cursor
	for _, row := range []string{
		`{"type":"response_item","payload":{"type":"function_call","name":"exec_command","arguments":"{\"cmd\":\"curl -H 'Authorization: private' example.test\"}"}}`,
		`{"type":"response_item","payload":{"type":"custom_tool_call_output","output":"private"}}`,
		`{"type":"response_item","payload":{"type":"message","role":"developer","content":[{"text":"private"}]}}`,
		`{"type":"world_state","payload":{"type":"task_complete"}}`,
		`{"type":"event_msg","payload":{"type":"token_count"}}`,
	} {
		w.consume([]byte(row), time.Now())
	}
	if w.Activity != "fetching data" {
		t.Errorf("result or housekeeping replaced current action: %+v", w)
	}
	w.consume([]byte(`{"type":"event_msg","payload":{"type":"item_completed","item":{"type":"CommandExecution","command":"echo 'private'"}}}`), time.Now())
	if w.Activity != "running command" {
		t.Errorf("unexpected shell label %q", w.Activity)
	}
}

func TestBaseName(t *testing.T) {
	for _, name := range []string{"/tmp/project/", `C:\Users\me\project`, "/tmp/pro\u001bject\n", "/tmp/pro\u202eject"} {
		if got := base(name); got != "project" {
			t.Errorf("base(%q) = %q", name, got)
		}
	}
}

func TestResponseHeaderAndRestart(t *testing.T) {
	var w cursor
	end := time.Date(2026, 1, 1, 13, 0, 0, 0, time.UTC)
	for _, row := range []string{
		`{"type":"session_meta","payload":{"id":"a","cwd":"/private/path/code"}}`,
		`{"type":"turn_context","payload":{"cwd":"/private/path/site"}}`,
		`{"type":"event_msg","timestamp":"2026-01-01T13:00:00Z","payload":{"type":"task_complete"}}`,
		`{"type":"event_msg","payload":{"type":"token_count"}}`,
		`{"type":"response_item","payload":{"type":"function_call_output","output":"private"}}`,
		`{"type":"event_msg","payload":{"type":"thread_settings_applied"}}`,
	} {
		w.consume([]byte(row), end.Add(time.Minute))
	}
	if !w.Finished || w.ID != "a" || w.Project != "site" || !w.Updated.Equal(end) {
		t.Fatalf("finished state changed: %+v", w)
	}
	w.consume([]byte(`{"type":"event_msg","payload":{"type":"task_started"}}`), end.Add(time.Minute))
	out, _ := json.Marshal(w)
	if w.ID != "a" || w.Finished || !w.Updated.After(end) || strings.Contains(string(out), "private") {
		t.Fatalf("bad resumed worker: %+v", w)
	}
}

func TestShellLabels(t *testing.T) {
	for cmd, want := range map[string]string{
		"cat > src/app.go <<'EOF'":          "edit app.go",
		"sed -i '' 's/old/new/' src/app.go": "edit app.go",
		"cat src/nested/app.go":             "read app.go",
		"git diff --stat":                   "git diff",
		"rg -n 'secret term' src":           "searching code",
		"cd src && cargo test -q":           "cargo test",
		"pnpm run lint":                     "pnpm lint",
		"python3 tools/private.py":          "running Python",
	} {
		if got := shellLabel(cmd); got != want {
			t.Errorf("%s: got %q, want %q", cmd, got, want)
		}
	}
}
