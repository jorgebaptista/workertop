package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/mattn/go-runewidth"
)

var (
	ink    = tcell.NewHexColor
	floor  = ink(0x101923)
	rim    = ink(0x405467)
	dim    = ink(0x5c7285)
	gray   = ink(0x93aab9)
	white  = ink(0xdbe7ec)
	mint   = ink(0x7ae2bb)
	gold   = ink(0xf6c783)
	wood   = ink(0xbf8e67)
	green  = ink(0x5faf87)
	glass  = ink(0x0a121a)
	shirts = []tcell.Color{ink(0x73c7eb), ink(0xd7a0ec), ink(0xf19c87), ink(0x86d8b0), ink(0xe4b970), ink(0x9caefa)}
	faces  = []tcell.Color{ink(0xf2bc8e), ink(0xe29d6e), ink(0xc98963), ink(0xf3cda9)}
	hair   = []tcell.Color{ink(0x956653), ink(0xd99251), ink(0x677086), ink(0xba7c67)}
)

type pixel struct {
	ch     rune
	fg, bg tcell.Color
}

type frame struct {
	layout
	cells []pixel
	tick  int
}

func (f *frame) paint(x, y int, text string, fg, bg tcell.Color) {
	f.paintWithin(x, y, text, fg, bg, 0, f.width)
}

func (f *frame) paintWithin(x, y int, text string, fg, bg tcell.Color, left, right int) {
	if y < 0 || y >= f.height {
		return
	}
	left, right = max(0, left), min(f.width, right)
	for _, ch := range text {
		w := runewidth.RuneWidth(ch)
		if w <= 0 {
			continue
		}
		if x+w > right {
			break
		}
		if x >= left {
			f.cells[y*f.width+x] = pixel{ch, fg, bg}
			if w == 2 {
				f.cells[y*f.width+x+1] = pixel{0, fg, bg}
			}
		}
		x += w
	}
}

func (f *frame) put(x, y int, text string, color tcell.Color) {
	f.paint(x, y, text, color, floor)
}

// A moving worker needs smoother playback than a blinking cursor.
func (f *frame) draw(r room, now time.Time, isDemo bool, notice string) (walking bool) {
	for i := range f.cells {
		f.cells[i] = pixel{' ', white, floor}
	}
	w, h := f.width, f.height
	if len(f.desks) == 0 {
		f.put(0, 0, "workertop", mint)
		f.put(0, 1, "needs 28×11", gray)
		if r.outside > 0 {
			f.put(0, 2, fmt.Sprintf("%d working outside the room", r.outside), gold)
		}
		return false
	}

	f.put(0, 0, "╭"+strings.Repeat("─", w-2)+"╮", rim)
	f.put(0, h-2, "╰"+strings.Repeat("─", w-2)+"╯", rim)
	for y := 1; y < h-2; y++ {
		f.put(0, y, "│", rim)
		f.put(w-1, y, "│", rim)
	}
	f.put(2, 0, " workertop ", mint)
	if isDemo {
		f.put(13, 0, "demo ", gold)
	}
	f.put(w-9, 0, now.Format(" 15:04 "), gray)
	if f.wall {
		f.backWall(now.Hour())
	}

	working, finished := 0, 0
	for i, d := range f.desks {
		s := r.seats[i]
		if s.ID == "" || now.Sub(s.arrival) < walkTime {
			f.desk(d, worker{}, 0)
		} else {
			f.desk(d, s.worker, now.Sub(s.titleStart))
		}
		if s.ID != "" {
			if s.Finished {
				finished++
			} else {
				working++
			}
		}
	}
	for i, d := range f.desks {
		s := r.seats[i]
		if t := now.Sub(s.exit); s.exiting.ID != "" && t >= 0 && t < walkTime {
			walking = true
			f.walk(d, s.exiting, 1-float64(t)/float64(walkTime), true)
		}
		if t := now.Sub(s.arrival); s.ID != "" && t >= 0 && t < walkTime {
			walking = true
			f.walk(d, s.worker, float64(t)/float64(walkTime), false)
		}
	}
	f.footer(working, finished, r.outside, notice)
	return walking
}

func (f *frame) footer(working, finished, outside int, notice string) {
	y, right := f.height-1, f.width-1
	var overflow string
	if outside > 0 {
		overflow = fmt.Sprintf("%d working outside the room", outside)
	}
	// The overflow count takes precedence over the key hint and totals.
	if right >= len(overflow)+10 {
		right -= 6
		f.put(right, y, "q", white)
		f.put(right+2, y, "quit", gray)
		right -= 3
	}
	if outside > 0 {
		start := max(0, right-len(overflow))
		f.put(start, y, overflow, gold)
		right = start - 2
	}
	available := right - 1
	if available < 1 {
		return
	}
	if notice != "" {
		f.put(1, y, runewidth.Truncate(notice, available, "…"), gold)
		return
	}
	if working+finished == 0 {
		f.put(1, y, runewidth.Truncate("waiting for Codex", available, "…"), gray)
		return
	}
	active := fmt.Sprintf("● %d working", working)
	done := fmt.Sprintf("✓ %d finished", finished)
	both := runewidth.StringWidth(active) + 2 + runewidth.StringWidth(done)
	if both <= available {
		f.put(1, y, active, mint)
		f.put(3+runewidth.StringWidth(active), y, done, gray)
	} else if finished == 0 && runewidth.StringWidth(active) <= available {
		f.put(1, y, active, mint)
	} else if working == 0 && runewidth.StringWidth(done) <= available {
		f.put(1, y, done, gray)
	} else if compact := fmt.Sprintf("● %d  ✓ %d", working, finished); runewidth.StringWidth(compact) <= available {
		f.put(1, y, compact, gray)
	}
}

// A window, two hanging lights and a shelf. Everything fits four rows.
func (f *frame) backWall(hour int) {
	mid := f.width / 2
	x := mid - 8
	sky, city, sun := ink(0x335774), ink(0x5f8bad), gold
	night := hour < 7 || hour >= 19
	if night {
		sky, city, sun = ink(0x1e2b4d), ink(0x485981), white
	}
	f.put(x, 1, "╭───────┬───────╮", dim)
	f.put(x, 4, "╰───────┴───────╯", dim)
	for j := 2; j <= 3; j++ {
		f.paint(x, j, "│       │       │", dim, sky)
	}
	f.paint(x+1, 3, "▂▅▃▃▆▂▁", city, sky)
	f.paint(x+9, 3, "▁▄▇▃▃▅▂", city, sky)
	if night {
		f.paint(x+3, 2, "·  ˚", white, sky)
		f.paint(x+12, 2, "◖", sun, sky)
	} else {
		// One full pass every 30 seconds, with clear sky at both ends.
		cloud := (f.tick/15)%20 - 3
		for i, ch := range []rune("▂▄▂") {
			at := i + cloud
			if at >= 1 && at <= 15 && at != 8 {
				f.paint(x+at, 2, string(ch), white, sky)
			}
		}
		f.paint(x+12, 2, "●", sun, sky)
	}
	if f.width >= 46 {
		for _, x := range []int{mid / 2, mid + mid/2} {
			f.put(x, 1, "│", dim)
			f.put(x-2, 2, "▄███▄", wood)
			f.put(x-1, 3, "▀▀▀", gold)
		}
	}
	if f.width >= 68 {
		f.put(5, 1, "╲│╱", green)
		f.put(4, 2, "▀╲│╱▀", mint)
		f.put(5, 3, "▐█▌", wood)
		f.put(3, 4, "╰━━━━━╯", dim)
		r := f.width - 12
		f.put(r, 2, "▗ ▆ ", shirts[0])
		f.put(r, 3, "█▌█", shirts[0])
		f.put(r+1, 3, "▍", gold)
		f.put(r+3, 2, "▌╲", shirts[2])
		f.put(r+3, 3, "▌ ╲", shirts[2])
		f.put(r-1, 4, "╰━━━━━━╯", dim)
	}
}
