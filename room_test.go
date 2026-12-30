package main

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestSeatingAndOverflow(t *testing.T) {
	now := time.Now()
	a := worker{ID: "a", Activity: "thinking"}
	b := worker{ID: "b", Activity: "go build"}
	c := worker{ID: "c", Activity: "git diff"}
	var r room
	r.arrange([]worker{a}, 2, now)
	if !r.seats[0].arrival.IsZero() || r.seats[1].ID != "" {
		t.Fatalf("unexpected start: %+v", r)
	}
	r.arrange([]worker{b, a, c}, 2, now)
	if r.seats[0].ID != "a" || r.seats[1].ID != "b" || !r.seats[1].arrival.Equal(now) || r.outside != 1 {
		t.Fatalf("newcomer displaced seated worker: %+v", r)
	}
	now = now.Add(2 * walkTime)
	a.Activity, a.Finished = "finish", true
	r.arrange([]worker{c, b, a}, 2, now)
	if !r.seats[0].Finished || r.seats[1].ID != "b" || r.outside != 1 {
		t.Fatalf("finish should keep the same seat: %+v", r)
	}
	r.arrange([]worker{c, b}, 2, now)
	if r.seats[0].exiting.ID != "a" || r.seats[0].ID != "c" || r.outside != 0 || !r.seats[0].arrival.Equal(now.Add(walkTime)) {
		t.Fatalf("missing exit or backfill: %+v", r)
	}
	r.arrange([]worker{c, b}, 1, now.Add(2*walkTime))
	if len(r.seats) != 1 || r.outside != 1 || r.seats[0].ID != "c" {
		t.Fatalf("bad shrink: %+v", r)
	}
	r.arrange([]worker{b, c}, 3, now.Add(2*walkTime))
	if len(r.seats) != 3 || r.outside != 0 || r.seats[0].ID != "c" || r.seats[1].ID != "b" {
		t.Fatalf("bad expansion: %+v", r)
	}
}

func TestLayout(t *testing.T) {
	for _, test := range []struct{ width, height, max, count int }{
		{80, 24, 8, 4}, {120, 40, 8, 8}, {100, 21, 8, 6}, {120, 40, 2, 2},
		{28, 11, 8, 1}, {27, 20, 8, 0}, {80, 10, 8, 0},
	} {
		l := plan(test.width, test.height, test.max)
		if len(l.desks) != test.count {
			t.Errorf("%+v planned %d desks", test, len(l.desks))
		}
	}
	for w := 28; w <= 240; w++ {
		for h := 11; h <= 80; h++ {
			l := plan(w, h, 8)
			for i, d := range l.desks {
				if d.x < 1 || d.x+d.width >= w || d.y < 1 || d.y+7 >= h-2 || (l.wall && d.y < 6) {
					t.Fatalf("desk outside %dx%d frame: %+v", w, h, d)
				}
				if i > 0 {
					prev := l.desks[i-1]
					if d.y == prev.y && d.x < prev.x+prev.width || d.y > prev.y && d.y < prev.y+8 {
						t.Fatalf("overlap in %dx%d: %+v and %+v", w, h, d, prev)
					}
				}
			}
		}
	}
}

func rendered(l layout, r room, now time.Time, tick int) string {
	f := frame{layout: l, cells: make([]pixel, l.width*l.height), tick: tick}
	f.draw(r, now, false, "")
	var buf strings.Builder
	for i, cell := range f.cells {
		if i > 0 && i%l.width == 0 {
			buf.WriteByte('\n')
		}
		if cell.ch != 0 {
			buf.WriteRune(cell.ch)
		}
	}
	return buf.String()
}

func TestFrames(t *testing.T) {
	now := time.Now()
	l := plan(80, 24, 1)
	var r room
	r.arrange(nil, 1, now)
	if empty := rendered(l, r, now, 0); !strings.Contains(empty, "waiting for Codex") {
		t.Fatal(empty)
	}
	p := worker{ID: "session-dead", Project: "repo", Activity: "go test"}
	r.arrange([]worker{p}, 1, now)
	walking := rendered(l, r, now.Add(walkTime/2), 1)
	if !strings.Contains(walking, "▘██▝") || strings.Contains(walking, "go test") {
		t.Fatalf("new worker should be walking:\n%s", walking)
	}
	now = now.Add(2 * walkTime)
	working := rendered(l, r, now, 2)
	for _, text := range []string{"workertop", "repo", "dead", "go test", "1 working", "q quit"} {
		if !strings.Contains(working, text) {
			t.Errorf("missing %q:\n%s", text, working)
		}
	}
	p.Finished = true
	r.arrange([]worker{p, {ID: "another"}, {ID: "more"}}, 1, now)
	done := rendered(l, r, now, 3)
	if !strings.Contains(done, "✓ finish") || !strings.Contains(done, "2 working outside the room") {
		t.Fatal(done)
	}
	r.arrange(nil, 1, now)
	leaving := rendered(l, r, now.Add(walkTime/2), 4)
	if !strings.Contains(leaving, "▘██▝") || strings.Contains(leaving, "repo") {
		t.Fatalf("missing exit animation:\n%s", leaving)
	}
	if empty := rendered(l, r, now.Add(2*walkTime), 5); strings.Contains(empty, "▘██▝") {
		t.Fatalf("worker didn't leave:\n%s", empty)
	}
}

func TestNarrowAndWideText(t *testing.T) {
	now := time.Now()
	for _, w := range []int{0, 5, 27, 28, 29, 30, 31, 34, 36, 37, 42, 55, 64, 80, 95, 96, 110, 160} {
		l := plan(w, 24, 1)
		var r room
		p := worker{ID: "worker-abcd", Project: "项目文件夹 with a very long name", Activity: "edit メイン.go"}
		r.arrange([]worker{p}, len(l.desks), now)
		text := rendered(l, r, now, 1)
		if w < 28 {
			continue
		}
		lines := strings.Split(text, "\n")
		if !strings.HasSuffix(lines[len(lines)-1], "q quit ") {
			t.Fatalf("%d: overlapping footer %q", w, lines[len(lines)-1])
		}
		if !strings.Contains(text, "abcd") || !strings.Contains(text, "项目") {
			t.Fatalf("%d: missing tag or project\n%s", w, text)
		}
		for _, n := range []int{1, 15, 100} {
			r.outside = n
			if !strings.Contains(rendered(l, r, now, 1), fmt.Sprintf("%d working outside the room", n)) {
				t.Fatalf("missing count at width %d and %d outside", w, n)
			}
		}
	}
}

func TestTallRoomUsesWiderMonitors(t *testing.T) {
	l := plan(130, 45, 8)
	if len(l.desks) != 8 || l.desks[0].width < 36 || !l.wall {
		t.Fatalf("spare height not used to fit wider PCs: %+v", l)
	}
}
