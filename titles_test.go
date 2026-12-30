package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestTitleChangesWithoutActivity(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	home := t.TempDir()
	index := filepath.Join(home, "session_index.jsonl")
	r := logReader{root: filepath.Join(home, "sessions")}
	path := filepath.Join(r.root, "2024", "rollout-abc.jsonl")
	writeLog(t, path, now, meta+record(now, "task_complete"))
	check := func(title string, at time.Time) {
		t.Helper()
		s := r.scan(at)
		if len(s.workers) != 1 || s.notice != "" {
			t.Fatalf("unexpected snapshot: %+v", s)
		}
		w := s.workers[0]
		if w.Title != title || w.Project != "workertop" || w.ID != "abc" || !w.Updated.Equal(now) || !w.Finished {
			t.Errorf("wanted %q on the finished worker, got %+v", title, w)
		}
	}
	check("", now)
	later := now.Add(time.Minute)
	writeLog(t, index, later, "bad row\n"+`{"id":"other","thread_name":"Other thread"}`+"\n"+`{"id":"abc","thread_name":"Build a Codex worker room"}`+"\n")
	check("Build a Codex worker room", later)
	// New names can be appended across two writes, without any log updates.
	writeLog(t, index, later, `{"id":"abc","thread_name":"Fix`)
	check("Build a Codex worker room", later)
	writeLog(t, index, later, ` the layout"}`+"\n")
	check("Fix the layout", later)
	replacement := index + ".tmp"
	writeLog(t, replacement, later, `{"id":"abc","thread_name":"  Read\n   foo/bar\tfiles\u001b\u202e "}`+"\n")
	if err := os.Rename(replacement, index); err != nil {
		t.Fatal(err)
	}
	check("Read foo/bar files", later)
	if err := os.Remove(index); err != nil {
		t.Fatal(err)
	}
	check("", later)
	writeLog(t, index, later, `{"id":"abc","thread_name":"Later name"}`+"\n")
	check("Later name", later)
	if s := r.scan(now.Add(idleLimit)); len(s.workers) != 0 {
		t.Fatalf("title refresh revived an expired session: %+v", s)
	}
}

func TestTitlesFollowThreadID(t *testing.T) {
	home := t.TempDir()
	r := logReader{root: filepath.Join(home, "sessions") + string(os.PathSeparator)}
	now := time.Now()
	for _, id := range []string{"abc", "def", "ghi"} {
		writeLog(t, filepath.Join(r.root, id+".jsonl"), now, strings.Replace(meta, "abc", id, 1)+record(now, "task_started"))
	}
	writeLog(t, filepath.Join(home, "session_index.jsonl"), now, `{"id":"abc","thread_name":"First task"}
{"id":"def","thread_name":"Second task"}
{"id":"ghi","message":"private prompt"}
`)
	expected := map[string]string{"abc": "First task", "def": "Second task", "ghi": ""}
	s := r.scan(now)
	if len(s.workers) != len(expected) {
		t.Fatalf("missing workers: %+v", s)
	}
	for _, w := range s.workers {
		if w.Project != "workertop" || w.Title != expected[w.ID] {
			t.Fatalf("wrong title: %+v", w)
		}
	}
}

func TestSpawnedWorkerTitleWhileRunningAndAfterRestart(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	home := t.TempDir()
	index := filepath.Join(home, "session_index.jsonl")
	r := logReader{root: filepath.Join(home, "sessions")}
	child := filepath.Join(r.root, "child.jsonl")
	writeLog(t, index, now, `{"id":"abc","thread_name":"Parent task"}`+"\n")
	writeLog(t, filepath.Join(r.root, "parent.jsonl"), now, meta+record(now, "task_started"))
	writeLog(t, child, now, "")
	early := logReader{root: r.root}
	early.scan(now)
	r.scan(now)
	writeLog(t, child, now, `{"ordinal":0,"type":"session_meta","payload":{"id":"child","session_id":"abc","cwd":"/projects/site","agent_path":"/root/review_ui","agent_nickname":"Ada","subagent_history_start_ordinal":5}}
`)
	check := func(reader *logReader, wantTitle, wantActivity string) {
		t.Helper()
		s := reader.scan(now)
		if len(s.workers) != 2 || s.notice != "" {
			t.Fatalf("expected separate parent and child: %+v", s)
		}
		for _, w := range s.workers {
			if w.ID == "abc" && w.Title == "Parent task" && w.Activity == "thinking" {
				continue
			}
			if w.ID != "child" || w.Project != "site" || w.Title != wantTitle || w.Activity != wantActivity {
				t.Fatalf("wanted %q, %q on child, got %+v", wantTitle, wantActivity, w)
			}
		}
	}
	check(&r, "review_ui", "starting")
	// A fork copies the parent's header, context and events after the child's
	// header. Those records can arrive over multiple polls.
	writeLog(t, child, now, `{"ordinal":1,"type":"session_meta","payload":{"id":"abc","cwd":"/projects/workertop"}}
{"ordinal":2,"type":"turn_context","payload":{"cwd":"/projects/other"}}
{"ordinal":3,"type":"event_msg","payload":{"type":"task_complete"}}
`)
	check(&r, "review_ui", "starting")
	writeLog(t, child, now, `{"ordinal":4,"type":"response_item","payload":{"output":"`+strings.Repeat("x", maxTail)+`"}}
{"ordinal":5,"type":"event_msg","payload":{"type":"task_started"}}
`)
	check(&r, "review_ui", "thinking")
	check(&early, "review_ui", "thinking")
	check(&logReader{root: r.root}, "review_ui", "thinking")
	writeLog(t, index, now, `{"id":"child","thread_name":"Review the layout"}`+"\n")
	check(&r, "Review the layout", "thinking")
	writeLog(t, index, now, `{"id":"child","thread_name":""}`+"\n")
	writeLog(t, child, now, record(now, "task_complete"))
	check(&r, "review_ui", "finish")
}

func TestSpawnedWorkerMetadata(t *testing.T) {
	now := time.Now()
	for _, tt := range []struct{ fields, title string }{
		{`"source":{"subagent":{"thread_spawn":{"agent_path":"/root/api/check_tests","agent_nickname":"Ada"}}}`, "check_tests"},
		{`"source":{"subagent":{"thread_spawn":{"agent_nickname":"Ada"}}}`, "Ada"},
		{`"agent_nickname":"  A\u001bda\n "`, "Ada"},
		{`"agent_role":"explorer"`, "explorer"},
		{`"source":"vscode","agent_path":"/root"`, ""},
	} {
		r := logReader{root: filepath.Join(t.TempDir(), "sessions")}
		// Older records may lack ordinals. Keep the first session's ID.
		header := `{"type":"session_meta","payload":{"id":"own","cwd":"/projects/own",` + tt.fields + "}}\n"
		writeLog(t, filepath.Join(r.root, "own.jsonl"), now, header+meta+record(now, "task_started"))
		s := r.scan(now)
		if len(s.workers) != 1 || s.workers[0].ID != "own" || s.workers[0].Project != "own" || s.workers[0].Title != tt.title {
			t.Errorf("for %s want title %q and original identity, got %+v", tt.fields, tt.title, s)
		}
	}
}

func TestTaskOnMonitor(t *testing.T) {
	now := time.Now()
	w := worker{ID: "test-0123", Project: "workertop", Title: "Build a Codex worker room", Activity: "go test"}
	for _, width := range []int{80, 84, 120} {
		l := plan(width, 24, 8)
		var r room
		r.arrange([]worker{w}, len(l.desks), now)
		text := rendered(l, r, now, 0)
		for _, part := range []string{"● workertop", "0123", w.Title, "› go test"} {
			if !strings.Contains(text, part) {
				t.Fatalf("missing %q at width %d:\n%s", part, width, text)
			}
		}
	}
}

func TestScrollingTitle(t *testing.T) {
	now := time.Now()
	l := plan(28, 11, 1)
	var r room
	w := worker{ID: "test-0123", Project: "workertop", Title: "Build a Codex worker room", Activity: "go test"}
	r.arrange([]worker{w}, 1, now)
	start := rendered(l, r, now, 0)
	if !strings.Contains(start, "Build a Codex…") || !strings.Contains(start, w.Project) || !strings.Contains(start, "0123") {
		t.Fatalf("missing initial title, repo, or id:\n%s", start)
	}
	w.Finished, w.Activity = true, "finish"
	r.arrange([]worker{w}, 1, now.Add(5*time.Second))
	end := rendered(l, r, now.Add(6*time.Second), 60)
	if !strings.Contains(end, "worker room") || !strings.Contains(end, "✓ finish") {
		t.Fatalf("activity change reset the title:\n%s", end)
	}
	w.Title = "Ship an update today"
	r.arrange([]worker{w}, 1, now.Add(6*time.Second))
	if got := rendered(l, r, now.Add(6*time.Second), 60); !strings.Contains(got, "Ship an updat…") {
		t.Fatalf("renamed title didn't restart:\n%s", got)
	}
}

func TestTitleStaysInsideMonitor(t *testing.T) {
	const left, width = 6, 14
	for _, title := range []string{"修复工作区标题显示问题", "Ajout d’une icône à la fenêtre", "Atualizar o botão de início", "Emoji 🧑🏽‍💻 test 🚀", strings.Repeat("🇵🇹", 12)} {
		f := frame{layout: layout{width: 64, height: 1}, cells: make([]pixel, 64)}
		for tick := 0; tick < 35; tick++ {
			clear(f.cells)
			f.title(left, 0, width, cleanTitle(title), time.Duration(tick)*300*time.Millisecond)
			for i, p := range f.cells {
				if (i < left || i >= left+width) && p != (pixel{}) {
					t.Fatalf("title %q overflowed at tick %d, cell %d", title, tick, i)
				}
			}
		}
	}
}
