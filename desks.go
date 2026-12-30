package main

import (
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/mattn/go-runewidth"
)

type avatar struct {
	shirt, skin, hair tcell.Color
	cut               string
	phase             int
}

func appearance(id string) avatar {
	var seed uint32
	for _, c := range id {
		seed = seed*31 + uint32(c)
	}
	n := int(seed & 0x7fffffff)
	cuts := []string{"▗██▖", "▄███", "▟██▙", "▗▟█▙"}
	return avatar{
		shirts[n%len(shirts)], faces[n/7%len(faces)], hair[n/31%len(hair)],
		cuts[n/127%len(cuts)], n % 47,
	}
}

func (f *frame) desk(d station, p worker) {
	x, y, end := d.x, d.y, d.x+d.width-1
	mx, mw := x+8, d.width-12
	center := mx + mw/2
	active := p.ID != ""
	frameColor, leg, key := rim, dim, rim
	if active {
		frameColor, leg, key = gray, wood, gray
	}
	// Office chair.
	f.put(x, y+3, "▐", dim)
	f.put(x, y+4, "▐▄▄▄▄", dim)
	f.put(x, y+5, "╰─┬─╯", dim)
	f.put(x+1, y+6, "━┷━", dim)

	// Monitor and stand.
	f.put(mx, y, "╭"+strings.Repeat("─", mw-2)+"╮", frameColor)
	for row := 1; row <= 2; row++ {
		f.put(mx, y+row, "│", frameColor)
		f.paint(mx+1, y+row, strings.Repeat(" ", mw-2), rim, glass)
		f.put(mx+mw-1, y+row, "│", frameColor)
	}
	f.put(mx, y+3, "╰"+strings.Repeat("─", mw-2)+"╯", frameColor)
	f.put(center, y+3, "┬", frameColor)
	f.put(mx+mw-3, y+3, "·", dim)

	// Table, keyboard and PC tower.
	f.put(mx, y+4, "┏"+strings.Repeat("━", end-mx-1)+"┓", leg)
	f.put(mx+1, y+4, "▀▀▀▀", key)
	f.put(center, y+4, "┷", frameColor)
	for row := 5; row <= 6; row++ {
		f.put(mx, y+row, "┃", leg)
		f.put(end, y+row, "┃", leg)
	}
	f.put(end-6, y+5, "▐   ▌", dim)
	f.put(end-6, y+6, "▐▄▄▄▌", dim)
	f.put(end-4, y+5, "─", dim)
	if !active {
		return
	}
	a := appearance(p.ID)
	f.put(end-4, y+5, "●", mint)
	f.put(mx+mw-3, y+3, "●", mint)
	f.monitor(mx+1, y+1, mw-2, p, a)
	f.seated(x, y, a, p.Finished)

	// Coffee mug and a little rising steam.
	f.put(end-2, y+3, "█", a.shirt)
	f.put(end-1, y+3, "◗", a.shirt)
	switch ((f.tick + a.phase) / 6) % 5 {
	case 0, 1:
		f.put(end-2, y+2, "~", gray)
	case 2:
		f.put(end-2, y+1, "˙", dim)
	case 3:
		f.put(end-1, y+1, "˙", rim)
	}
}

func (f *frame) monitor(x, y, width int, p worker, a avatar) {
	// Keep the end of the ID: the beginning of a Codex UUID is time-based.
	id := []rune(base(p.ID))
	label := string(id[max(0, len(id)-4):])
	tag := runewidth.StringWidth(label)
	inset := 1
	if width < 16 {
		inset = 0
	}
	space := width - inset - 3
	if width >= 18 && width-tag-5 >= runewidth.StringWidth(p.Project) {
		f.paint(x+width-tag-1, y, label, gray, glass)
		space = width - tag - 5
	} else {
		// Move the tag to the bezel on narrow displays.
		f.put(x+width-tag-2, y-1, " "+label+" ", gray)
	}
	f.paint(x+inset, y, "●", a.shirt, glass)
	f.paint(x+inset+2, y, runewidth.Truncate(p.Project, space, "…"), white, glass)
	if p.Finished {
		f.paint(x+inset, y+1, "✓ finish", mint, glass)
		return
	}
	f.paint(x+inset, y+1, "›", mint, glass)
	work := runewidth.Truncate(p.Activity, width-2-inset, "…")
	f.paint(x+2+inset, y+1, work, white, glass)
	if n := runewidth.StringWidth(work); n < width-2-inset && ((f.tick+a.phase)/5)%2 == 0 {
		f.paint(x+2+inset+n, y+1, "▏", mint, glass)
	}
}

func (f *frame) head(x, y int, a avatar, left, rest bool) {
	eyes := "• •"
	if rest || (f.tick+a.phase)%43 < 2 {
		eyes = "˘ ˘"
	}
	f.put(x, y, a.cut, a.hair)
	if left {
		f.paint(x, y+1, eyes, floor, a.skin)
		f.paint(x+3, y+1, "▐", a.hair, a.skin)
	} else {
		f.paint(x, y+1, "▌", a.hair, a.skin)
		f.paint(x+1, y+1, eyes, floor, a.skin)
	}
}

func (f *frame) seated(x, y int, a avatar, rest bool) {
	if rest {
		f.head(x+1, y+1, a, false, true)
		f.put(x+1, y+3, "▟██▙", a.shirt)
		f.put(x+1, y+4, "▀███", a.shirt)
		f.put(x+5, y+4, "╰╸", a.skin)
	} else {
		f.head(x+2, y+1, a, false, false)
		f.put(x+2, y+3, "▟██▙", a.shirt)
		f.put(x+2, y+4, "▀██▛", a.shirt)
		f.put(x+8, y+4, "┲", wood)
		if (f.tick+a.phase)%6 < 3 {
			f.put(x+6, y+3, "╲", a.shirt)
			f.put(x+7, y+4, "╰", a.skin)
		} else {
			f.put(x+6, y+4, "╰─", a.skin)
		}
	}
	f.put(x+5, y+5, "╲", gray)
	f.put(x+5, y+6, "╰╸", gray)
}

func (f *frame) walk(d station, p worker, progress float64, left bool) {
	a := appearance(p.ID)
	// Walk across the aisle, in front of the desk legs. Step up into the
	// chair during the last part of the trip, clear of the neighbor's PC.
	x := -4 + int(float64(d.x+6)*min(1.0, progress/0.8))
	y := d.y + 3
	if progress > 0.85 {
		y--
	}
	if progress > 0.95 {
		y--
	}
	if x < 3 {
		for j := d.y + 3; j <= d.y+7; j++ {
			f.put(0, j, " ", rim)
		}
	}
	f.head(x, y, a, left, false)
	f.put(x, y+2, "▟██▙", a.shirt)
	f.put(x, y+3, "▘██▝", a.shirt)
	steps := []string{"╱  ╲", " ╷╷ ", " ╱╲ ", " ╷╷ "}
	f.put(x, y+4, steps[(f.tick+a.phase)%len(steps)], gray)
}
