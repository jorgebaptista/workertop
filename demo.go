package main

import (
	"fmt"
	"time"
)

const demoDuration = 30 * time.Second

type cue struct {
	second int
	action string
}

// Each cue describes what a Codex session is doing from that second on.
// An empty action removes it. The regular room handles walking, waiting for
// a free seat and waking up for another task, just as it does with real logs.
func demo(elapsed time.Duration, capacity int) snapshot {
	second := int(elapsed % demoDuration / time.Second)
	var result snapshot
	add := func(id int, project, title string, cues ...cue) {
		action := ""
		for _, c := range cues {
			if second < c.second {
				break
			}
			action = c.action
		}
		if action == "" {
			return
		}
		result.workers = append(result.workers, worker{
			ID:       fmt.Sprintf("demo-%04x", (id+1)*0x402b%65536),
			Project:  project,
			Title:    title,
			Activity: action,
			Finished: action == "finish",
		})
	}

	// Start mid-task and return to the same seats and actions by 0:30.
	if capacity >= 3 {
		add(0, "workertop", "Build a Codex worker room",
			cue{0, "go test"}, cue{3, "git diff"}, cue{6, "writing reply"}, cue{8, "finish"},
			cue{12, "reading task"}, cue{14, "read room.go"}, cue{17, "edit room.go"},
			cue{20, "go test"}, cue{23, "edit main.go"}, cue{26, "go build"}, cue{29, "go test"})
	}
	add(1, "website", "Refresh the homepage",
		cue{0, "edit hero.css"}, cue{2, "npm build"}, cue{4, "finish"}, cue{7, ""},
		cue{23, "reading task"}, cue{24, "read app.tsx"}, cue{26, "edit app.tsx"}, cue{29, "edit hero.css"})
	if capacity >= 4 {
		add(2, "api", "Fix login redirects",
			cue{0, "edit auth.py"}, cue{1, "running tests"}, cue{5, "git diff"},
			cue{7, "read routes.py"}, cue{10, "edit routes.py"}, cue{13, "running tests"},
			cue{17, "writing reply"}, cue{20, "finish"}, cue{24, "reading task"},
			cue{26, "read auth.py"}, cue{28, "edit auth.py"})
	}
	// Keep one open desk for the first arrival even in a larger terminal.
	extras := [...]struct{ name, title, file, test string }{
		{"garden", "Sort plant cards", "index.js", "npm test"}, {"tide", "Load tide charts", "data.py", "running tests"},
		{"notebook", "Add page previews", "view.ts", "npm lint"}, {"orbit", "Sync the audio", "audio.rs", "cargo test"},
	}
	for i := 0; i < capacity-4; i++ {
		p := extras[i%len(extras)]
		offset := i % 4
		add(i+6, p.name, p.title,
			cue{0, "read " + p.file}, cue{1 + offset, "edit " + p.file}, cue{6 + offset, p.test},
			cue{9 + offset, "git diff"}, cue{13 + offset, "finish"}, cue{17 + offset, "reading task"},
			cue{20 + offset, "searching code"}, cue{25 + offset, "read " + p.file})
	}

	// Atlas waits outside until website leaves. Docs and CLI take turns at
	// the last desk, with enough time between visits for the full walk out.
	if capacity >= 2 {
		add(3, "docs", "Write the setup guide", cue{2, "read README.md"}, cue{5, "edit README.md"}, cue{8, "git diff"},
			cue{11, "finish"}, cue{14, ""})
		add(5, "cli", "Add a quiet flag", cue{16, "read flags.go"}, cue{20, "edit flags.go"}, cue{22, "go test"},
			cue{24, "finish"}, cue{27, ""})
	}
	add(4, "atlas", "Speed up map loading", cue{5, "reading task"}, cue{10, "read lib.rs"}, cue{12, "edit lib.rs"},
		cue{15, "cargo test"}, cue{18, "finish"}, cue{21, ""})
	return result
}
