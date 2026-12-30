package main

import "time"

const walkTime = 1500 * time.Millisecond

type seat struct {
	worker
	arrival    time.Time
	titleStart time.Time
	exiting    worker
	exit       time.Time
}

type room struct {
	seats   []seat
	outside int
	loaded  bool
}

// Reconcile by thread ID, not activity order. The sort order of a snapshot
// changes constantly, but people should only move when a desk opens up.
func (r *room) arrange(people []worker, count int, now time.Time) {
	remaining := make(map[string]worker, len(people))
	for _, p := range people {
		remaining[p.ID] = p
	}
	resized := len(r.seats) != count
	if resized {
		seats := make([]seat, count)
		copy(seats, r.seats)
		r.seats = seats
	}
	for i := range r.seats {
		s := &r.seats[i]
		if resized || now.Sub(s.exit) >= walkTime {
			s.exiting = worker{}
		}
		if s.ID == "" {
			continue
		}
		if p, ok := remaining[s.ID]; ok {
			if p.Title != s.Title {
				s.titleStart = now
			}
			s.worker = p
			delete(remaining, s.ID)
		} else {
			if !resized && now.Sub(s.arrival) >= walkTime {
				s.exiting, s.exit = s.worker, now
			}
			s.worker = worker{}
		}
	}
	free := 0
	for _, p := range people {
		if _, ok := remaining[p.ID]; !ok {
			continue
		}
		for free < count && r.seats[free].ID != "" {
			free++
		}
		if free == count {
			break
		}
		s := &r.seats[free]
		s.worker = p
		s.titleStart = now
		s.arrival = time.Time{}
		if r.loaded && !resized {
			s.arrival = now
			if s.exiting.ID != "" {
				s.arrival = s.exit.Add(walkTime)
			}
			s.titleStart = s.arrival.Add(walkTime)
		}
		delete(remaining, p.ID)
	}
	r.outside = len(remaining)
	r.loaded = true
}

type station struct{ x, y, width int }

type layout struct {
	width, height int
	wall          bool
	desks         []station
}

// A station takes seven lines plus one walking lane. At 80x24 there are
// four stations and space for the back wall. Shorter terminals lose the
// wall before they lose a row of desks.
func plan(width, height, limit int) layout {
	l := layout{width: width, height: height}
	if width < 28 || height < 11 || limit < 1 {
		return l
	}
	space := height - 3 // top and bottom frame, footer
	maxCols := max(1, (width-2)/31)
	count := min(limit, maxCols*(space/8))
	minRows := (count + maxCols - 1) / maxCols
	l.wall = space-minRows*8 >= 5
	top := 1
	if l.wall {
		top += 5
		space -= 5
	}
	// Once all workers fit, use spare height for wider monitors. Balance
	// the rows so a final desk doesn't end up alone in a long aisle.
	maxRows := space / 8
	minCols := (count + maxRows - 1) / maxRows
	target := max(minCols, (width-2)/36)
	rows := (count + target - 1) / target
	cols := (count + rows - 1) / rows
	cell := (width - 2) / cols
	size := min(43, max(26, cell-2))
	for n := 0; n < count; n++ {
		row, col := n/cols, n%cols
		inRow := min(cols, count-row*cols)
		x := 1 + (width-2-inRow*cell)/2 + col*cell + (cell-size)/2
		y := top + row*8 + (space-rows*8)*(row+1)/(rows+1)
		l.desks = append(l.desks, station{x, y, size})
	}
	return l
}
