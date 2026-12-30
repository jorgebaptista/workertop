package main

import (
	"reflect"
	"testing"
	"time"
)

func TestDemoTimeline(t *testing.T) {
	if demoDuration != 30*time.Second {
		t.Fatalf("demo lasts %s", demoDuration)
	}
	start := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	var r room
	for second := 0; second < 30; second++ {
		elapsed := time.Duration(second) * time.Second
		now := start.Add(elapsed)
		r.arrange(demo(elapsed, 4).workers, 4, now)
		website, docs := r.seats[1], r.seats[3]
		switch second {
		case 0:
			if r.seats[0].Activity != "go test" || website.Project != "website" || r.seats[2].Project != "api" || docs.ID != "" {
				t.Fatalf("unexpected opening seats: %+v", r)
			}
		case 2:
			if docs.Project != "docs" || !docs.arrival.Equal(now) {
				t.Fatal("docs should walk in at 2s")
			}
		case 5:
			if r.outside != 1 || !website.Finished || docs.Activity != "edit README.md" {
				t.Fatal("one worker should be outside while docs edits and website is finished")
			}
		case 7:
			if website.exiting.Project != "website" || website.Project != "atlas" || !website.arrival.Equal(now.Add(walkTime)) {
				t.Fatal("atlas should walk in when website leaves")
			}
		case 12:
			if r.seats[0].Activity != "reading task" || !r.seats[0].arrival.IsZero() || website.Activity != "edit lib.rs" {
				t.Fatal("workertop should resume at the same desk while atlas works")
			}
		case 14:
			if docs.exiting.Project != "docs" || docs.ID != "" {
				t.Fatal("docs should leave")
			}
		case 16:
			if docs.Project != "cli" || !docs.arrival.Equal(now) {
				t.Fatal("cli should walk in")
			}
		case 23:
			if website.Project != "website" || !website.arrival.Equal(now) {
				t.Fatal("website should return")
			}
		case 27:
			if docs.exiting.Project != "cli" || docs.ID != "" {
				t.Fatal("cli should leave the last desk empty")
			}
		}
	}
}

func TestDemoLoopsWithoutReseating(t *testing.T) {
	for n := 1; n <= 12; n++ {
		var r room
		opening := demo(0, n)
		peakOutside := 0
		for sec := 0; sec <= 30; sec++ {
			elapsed := time.Duration(sec) * time.Second
			now := time.Unix(0, 0).Add(elapsed)
			s := demo(elapsed, n)
			r.arrange(s.workers, n, now)
			peakOutside = max(peakOutside, r.outside)
			if sec == 29 || sec == 30 {
				if !reflect.DeepEqual(opening, s) {
					t.Fatalf("%d seats: closing scene differs from opening at %ds", n, sec)
				}
				for i, p := range opening.workers {
					if r.seats[i].worker != p || now.Sub(r.seats[i].arrival) < walkTime {
						t.Fatalf("%d seats: opening worker %s did not get back to seat %d", n, p.Project, i)
					}
				}
				for _, s := range r.seats {
					if s.exiting.ID != "" && now.Sub(s.exit) < walkTime {
						t.Fatalf("%d seats: someone is still walking at the cut", n)
					}
				}
			}
		}
		if peakOutside != 1 {
			t.Fatalf("%d seats: expected one waiting worker, got %d", n, peakOutside)
		}
	}
}
