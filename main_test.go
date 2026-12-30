package main

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
)

func TestTerminal(t *testing.T) {
	for _, test := range []struct {
		name string
		demo bool
		want []string
	}{
		{"demo", true, []string{"workertop demo", "website", "go test", "q quit"}},
		{"live", false, []string{"workertop", "example", "1234", "reading task", "1 working outside the room"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			screen := tcell.NewSimulationScreen("UTF-8")
			if err := screen.Init(); err != nil {
				t.Fatal(err)
			}
			defer screen.Fini()
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			events := make(chan tcell.Event)
			updates := make(chan snapshot)
			go func() {
				if !test.demo {
					s := snapshot{workers: []worker{
						{ID: "test-1234", Project: "example", Activity: "reading task"},
						{ID: "two"}, {ID: "three"}, {ID: "four"}, {ID: "five"},
					}}
					select {
					case updates <- s:
					case <-ctx.Done():
						return
					}
				}
				for _, key := range []*tcell.EventKey{
					tcell.NewEventKey(tcell.KeyCtrlL, 0, 0),
					tcell.NewEventKey(tcell.KeyRune, 'q', 0),
				} {
					select {
					case events <- key:
					case <-ctx.Done():
						return
					}
				}
			}()
			if err := showOffice(ctx, screen, events, updates, 8, test.demo); err != nil {
				t.Fatal(err)
			}
			if ctx.Err() != nil {
				t.Fatal("terminal did not quit on q")
			}
			cells, _, _ := screen.GetContents()
			var text strings.Builder
			for _, cell := range cells {
				text.WriteString(string(cell.Runes))
			}
			for _, part := range test.want {
				if !strings.Contains(text.String(), part) {
					t.Errorf("missing %q in %s", part, text.String())
				}
			}
		})
	}
}
