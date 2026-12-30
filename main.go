package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/gdamore/tcell/v2"
)

func main() {
	limit := flag.Int("max", 8, "maximum number of desks (also limited by terminal size)")
	path := flag.String("sessions", "", "directory containing Codex session logs (defaults to $CODEX_HOME/sessions or ~/.codex/sessions)")
	demoMode := flag.Bool("demo", false, "loop a 30-second office scene without reading Codex logs")
	once := flag.Bool("once", false, "exit after one 30-second scene (use with --demo)")
	flag.Usage = func() {
		fmt.Fprint(os.Stderr, "Usage: workertop [options]\n\nWatch Codex sessions in a tiny office. Press q or Esc to quit.\n\n")
		flag.PrintDefaults()
	}
	flag.Parse()
	if *limit < 1 || flag.NArg() != 0 || (*once && !*demoMode) {
		flag.Usage()
		os.Exit(2)
	}
	if *path == "" && !*demoMode {
		home := os.Getenv("CODEX_HOME")
		if home == "" {
			user, err := os.UserHomeDir()
			if err != nil {
				fmt.Fprintln(os.Stderr, "Cannot find your home directory. Use --sessions to choose a directory.")
				os.Exit(1)
			}
			home = filepath.Join(user, ".codex")
		}
		*path = filepath.Join(home, "sessions")
	}
	if err := run(*limit, *path, *demoMode, *once); err != nil {
		fmt.Fprintln(os.Stderr, "workertop:", err)
		os.Exit(1)
	}
}

func run(limit int, path string, demoMode, once bool) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	screen, err := tcell.NewScreen()
	if err != nil {
		return err
	}
	if err := screen.Init(); err != nil {
		return err
	}
	defer screen.Fini()
	screen.HideCursor()
	events := make(chan tcell.Event, 8)
	go screen.ChannelEvents(events, ctx.Done())
	updates := make(chan snapshot)
	if !demoMode {
		go (&logReader{root: path}).watch(ctx, updates)
	} else if once {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, demoDuration)
		defer cancel()
	}
	return showOffice(ctx, screen, events, updates, limit, demoMode)
}

func showOffice(ctx context.Context, screen tcell.Screen, events <-chan tcell.Event, updates <-chan snapshot, limit int, demoMode bool) error {
	const beat = 100 * time.Millisecond
	ticker := time.NewTicker(beat)
	defer ticker.Stop()
	start := time.Now()
	var f frame
	var office room
	var previous []pixel
	var current snapshot
	ready := demoMode
	changed, walking := false, false
	resize := true
	lastDemo := -1
	for {
		now := time.Now()
		if resize {
			w, h := screen.Size()
			f.layout = plan(w, h, limit)
			f.cells = make([]pixel, w*h)
			previous = make([]pixel, w*h)
			lastDemo = -1
		}
		elapsed := now.Sub(start)
		f.tick = int(elapsed / beat)
		at := now
		if second := int(elapsed / time.Second); demoMode && second != lastDemo {
			current = demo(elapsed, len(f.desks))
			lastDemo = second
			at = start.Add(elapsed.Truncate(time.Second))
			changed = true
		}
		if resize || changed {
			office.arrange(current.workers, len(f.desks), at)
			office.loaded = ready
			changed = false
		}
		if moving := f.draw(office, now, demoMode, current.notice); moving != walking {
			walking = moving
			if walking {
				ticker.Reset(time.Second / 30)
			} else {
				ticker.Reset(beat)
			}
		}
		dirty := false
		for i, cell := range f.cells {
			if cell != previous[i] && cell.ch != 0 {
				dirty = true
				style := tcell.StyleDefault.Foreground(cell.fg).Background(cell.bg)
				screen.SetContent(i%f.width, i/f.width, cell.ch, nil, style)
			}
		}
		f.cells, previous = previous, f.cells
		if resize {
			screen.Sync()
			resize = false
		} else if dirty {
			screen.Show()
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		case current = <-updates:
			ready, changed = true, true
		case event, ok := <-events:
			if !ok {
				return nil
			}
			switch e := event.(type) {
			case *tcell.EventResize:
				resize = true
			case *tcell.EventKey:
				if e.Key() == tcell.KeyCtrlC || e.Key() == tcell.KeyEscape || e.Rune() == 'q' || e.Rune() == 'Q' {
					return nil
				}
				if e.Key() == tcell.KeyCtrlL {
					resize = true
				}
			case *tcell.EventError:
				return e
			}
		}
	}
}

// Keep filesystem latency off the animation loop.
func (r *logReader) watch(ctx context.Context, updates chan<- snapshot) {
	timer := time.NewTicker(time.Second)
	defer timer.Stop()
	for {
		next := r.scan(time.Now())
		select {
		case updates <- next:
		case <-ctx.Done():
			return
		}
		select {
		case <-timer.C:
		case <-ctx.Done():
			return
		}
	}
}
