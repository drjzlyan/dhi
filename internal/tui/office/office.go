// Package office draws the crew as a living office (F-208): every agent is a
// person at a desk, and where they stand and what they do is what the agent
// is really doing. Nothing here is invented: a free agent sits ready, it
// never wanders off or takes a break.
//
// Office is a small simulation. The caller hands it the crew's state, calls
// Step on every tick while it is on screen, and draws it with View. The same
// state and the same number of steps always give the same picture.
package office

import (
	"fmt"
	"sort"

	"github.com/drjzlyan/dhi/internal/tui/theme"
)

// State is what an agent is doing; it decides where the person is.
type State uint8

// States.
const (
	Ready     State = iota // at the desk, free
	Queued                 // at the desk, a request is waiting
	Working                // at the desk, typing
	Reviewing              // at the review screen
	Meeting                // at the meeting table
	Learning               // at the bookshelf, writing down what it learned
	Asking                 // at your desk, waiting for your answer
)

// Agent is one person in the office.
type Agent struct {
	ID, Name string
	State    State
	Doing    string // a few words, shown over the head
}

// Scene is what the office shows. Agents keep their desk by their place in
// the list, so its order must not follow their state.
type Scene struct {
	Agents   []Agent
	Board    [4]int // cards per lane
	Waiting  int    // things waiting for you
	Sessions int    // ideation sessions
	News     int    // finished work you have not seen
	Selected string // agent id
	Hour     int    // local hour, for the windows
}

// Spot is a place you can click.
type Spot string

// Spots.
const (
	SpotAgent   Spot = "agent"
	SpotBoard   Spot = "board"
	SpotReview  Spot = "review"
	SpotMeeting Spot = "meeting"
	SpotLibrary Spot = "library"
	SpotYou     Spot = "you"
	SpotNews    Spot = "news"
)

// Zone is a clickable rectangle in cells.
type Zone struct {
	X, Y, W, H int
	Spot       Spot
	Agent      string
}

// The smallest view the office can draw; below it the caller shows a list.
const (
	MinCols = 92
	MinRows = 28
)

const (
	corridor = 8  // pixels between the wall and the first desks
	deskW    = 24 // pixels
	unitW    = 25
	unitH    = 18
	aisleW   = 13
	youH     = 18
	speed    = 3 // pixels per step: nobody here strolls
)

type point struct{ x, y int }

type actor struct {
	pos    point
	path   []point
	goal   point
	step   int
	dx     int
	placed bool
	room   bool // the goal is a shared room, not the own desk
}

// Office keeps where everybody is between frames.
type Office struct {
	tick   int
	actors map[string]*actor
	cols   int
	rows   int
	floor  int
	drawn  int // the floor people were last placed for
	last   Scene
}

// New is an empty office.
func New() *Office { return &Office{actors: map[string]*actor{}} }

type layout struct {
	w, h         int
	wall         int // height of the back wall
	perRow, rows int
	pitchX       int
	pitchY       int
	aisle        int // x of the walkway between the desks and the right side
	rightX       int
	rightW       int
	youY         int
}

func layoutFor(cols, rows int) layout {
	l := layout{w: cols, h: rows * 2, wall: 14, rightW: 26}
	if cols >= 150 {
		l.rightW = 38
	}
	if l.h >= 72 {
		l.wall = 16
	}
	l.rightX = cols - l.rightW
	l.aisle = l.rightX - aisleW
	l.perRow = max((l.aisle-1)/unitW, 1)
	free := l.h - l.wall - corridor
	l.rows = max(free/unitH, 1)
	// Spare room spreads the desks out. Rows stay on whole cells.
	l.pitchX = min((l.aisle-1)/l.perRow, unitW+9)
	l.pitchY = min(free/l.rows, unitH+8) &^ 1
	l.youY = l.h - youH
	return l
}

func (l layout) capacity() int { return l.perRow * l.rows }

// seat is where the person at desk i stands (top left of the sprite).
func (l layout) seat(i int) point {
	return point{2 + (i%l.perRow)*l.pitchX, l.wall + corridor + (i/l.perRow)*l.pitchY}
}

func (l layout) reviewX() int { return l.rightX - 29 }

// meeting is the ideation room.
func (l layout) meeting() (x, y, w, h int) {
	y = l.wall + 2
	return l.rightX, y, l.rightW - 1, l.youY - y - 2
}

// tableTop is where the people behind the table stand, and whether there is
// room for a second row in front of it.
func (l layout) tableTop() (int, bool) {
	_, y, _, h := l.meeting()
	if two := 2*personH + 1; h >= two+3 {
		return y + (h-two)/2, true
	}
	return y + max((h-21)/2, 1), false
}

// slots are the places in a shared room; who does not fit works from the
// own desk.
func (l layout) slots(s State) []point {
	var out []point
	stand := l.wall + corridor - personH // in the corridor, clear of the desks
	switch s {
	case Reviewing:
		for i := range 2 {
			out = append(out, point{l.reviewX() + 1 + i*13, stand})
		}
	case Learning:
		for i := range 2 {
			out = append(out, point{3 + i*13, stand})
		}
	case Meeting:
		x, _, w, _ := l.meeting()
		y, both := l.tableTop()
		for i := range (w + 1) / 13 {
			out = append(out, point{x + i*13, y})
		}
		if both {
			for i := range (w + 1) / 13 {
				out = append(out, point{x + i*13, y + personH + 1})
			}
		}
	case Asking:
		for y := l.youY; y >= l.wall+corridor; y -= personH + 1 {
			out = append(out, point{l.aisle, y})
		}
	}
	return out
}

// Floors is how many floors of desks a crew of n needs at this size.
func Floors(n, cols, rows int) int {
	c := layoutFor(cols, rows).capacity()
	return max((n+c-1)/c, 1)
}

// PerRow is how many desks stand side by side.
func (o *Office) PerRow() int { return layoutFor(max(o.cols, MinCols), max(o.rows, MinRows)).perRow }

// Floor is the floor on screen, from 0.
func (o *Office) Floor() int { return o.floor }

// SetFloor shows floor f.
func (o *Office) SetFloor(f int) {
	if o.cols > 0 {
		o.floor = min(max(f, 0), Floors(len(o.last.Agents), o.cols, o.rows)-1)
	}
}

// ShowDesk shows the floor agent id sits on.
func (o *Office) ShowDesk(id string) {
	if o.cols == 0 {
		return
	}
	for i, a := range o.last.Agents {
		if a.ID == id {
			o.SetFloor(i / layoutFor(o.cols, o.rows).capacity())
		}
	}
}

// Set takes the crew's current state and sends people where it puts them.
func (o *Office) Set(s Scene, cols, rows int) {
	jump := cols != o.cols || rows != o.rows
	o.last, o.cols, o.rows = s, cols, rows
	l := layoutFor(cols, rows)
	o.floor = min(o.floor, Floors(len(s.Agents), cols, rows)-1)
	jump = jump || o.floor != o.drawn
	o.drawn = o.floor
	stairs := point{l.aisle, l.h + 2} // people of another floor come and go here

	// Who is already in a room keeps their place in it.
	taken := map[point]bool{}
	goals := map[string]point{}
	for _, a := range s.Agents {
		if act := o.actors[a.ID]; act != nil && !jump {
			for _, p := range l.slots(a.State) {
				if p == act.goal && !taken[p] {
					goals[a.ID], taken[p] = p, true
				}
			}
		}
	}
	known := map[string]bool{}
	for i, a := range s.Agents {
		known[a.ID] = true
		goal, room := goals[a.ID]
		if !room {
			for _, p := range l.slots(a.State) {
				if !taken[p] {
					goal, room, taken[p] = p, true, true
					break
				}
			}
		}
		if !room {
			goal = stairs
			if i/l.capacity() == o.floor {
				goal = l.seat(i % l.capacity())
			}
		}
		act := o.actors[a.ID]
		if act == nil {
			act = &actor{}
			o.actors[a.ID] = act
		}
		act.room = room
		switch {
		case jump || !act.placed: // no walk across a room that just changed
			act.pos, act.goal, act.path, act.placed = goal, goal, nil, true
		case act.goal != goal:
			act.goal, act.path = goal, l.route(act.pos, goal)
		}
	}
	for id := range o.actors {
		if !known[id] {
			delete(o.actors, id)
		}
	}
}

// route goes along the row to the walkway, along it, and to the goal.
func (l layout) route(from, to point) []point {
	if from.y == to.y {
		return []point{to}
	}
	return []point{{l.aisle, from.y}, {l.aisle, to.y}, to}
}

// Step moves the simulation one tick.
func (o *Office) Step() {
	o.tick++
	for _, a := range o.actors {
		left := speed
		for left > 0 && len(a.path) > 0 {
			t := a.path[0]
			dx, dy := t.x-a.pos.x, t.y-a.pos.y
			switch {
			case dx != 0:
				m := clampAbs(dx, left)
				a.pos.x += m
				a.dx = sign(m)
				left -= abs(m)
			case dy != 0:
				m := clampAbs(dy, left)
				a.pos.y += m
				a.dx = 0
				left -= abs(m)
			default:
				a.path = a.path[1:]
			}
		}
		if len(a.path) > 0 && a.pos != a.goal {
			a.step++
		} else {
			a.step, a.path = 0, nil
		}
	}
}

// Settle puts everyone where they are going (reduced motion).
func (o *Office) Settle() {
	for _, a := range o.actors {
		a.pos, a.path, a.step = a.goal, nil, 0
	}
}

// Moving reports whether somebody is walking.
func (o *Office) Moving() bool {
	for _, a := range o.actors {
		if len(a.path) > 0 {
			return true
		}
	}
	return false
}

func clampAbs(v, n int) int { return min(max(v, -n), n) }
func abs(v int) int         { return max(v, -v) }
func sign(v int) int        { return min(max(v, -1), 1) }

// View draws the last scene set: one string per row and what is clickable,
// topmost last.
func (o *Office) View() ([]string, []Zone) {
	if o.cols == 0 {
		return nil, nil
	}
	l := layoutFor(o.cols, o.rows)
	d := &drawer{canvas: newCanvas(o.cols, o.rows), o: o, l: l, pal: theme.Office()}
	d.room()
	d.wall()
	d.rug()

	// Back to front: a person is drawn before the desk in front of them.
	type layer struct {
		y    int
		draw func()
	}
	var ls []layer
	first := o.floor * l.capacity()
	for i := range l.capacity() {
		var a *Agent
		if first+i < len(o.last.Agents) {
			a = &o.last.Agents[first+i]
		}
		seat := l.seat(i)
		ls = append(ls, layer{seat.y + personH, func() { d.desk(seat, a) }})
	}
	for _, a := range o.last.Agents {
		act := o.actors[a.ID]
		if act == nil || act.pos.y >= l.h {
			continue
		}
		y := act.pos.y + personH - 1
		if len(act.path) > 0 {
			y-- // passing behind whoever sits there
		}
		ls = append(ls, layer{y, func() { d.agent(a, act) }})
	}
	my, _ := l.tableTop()
	ls = append(ls, layer{my + personH, d.table}, layer{l.h, d.yourDesk})
	sort.SliceStable(ls, func(i, j int) bool { return ls[i].y < ls[j].y })
	for _, x := range ls {
		x.draw()
	}
	for _, a := range o.last.Agents {
		if act := o.actors[a.ID]; act != nil && act.pos.y < l.h {
			d.bubble(a, act)
		}
	}
	if n := Floors(len(o.last.Agents), o.cols, o.rows); n > 1 {
		d.sign(31, 0, fmt.Sprintf(" floor %d of %d · pgup/pgdn ", o.floor+1, n))
	}
	if n := o.last.News; n > 0 {
		s := fmt.Sprintf(" ✓ %s · w ", plural(n, "new result"))
		d.sign(58, 0, s)
		d.zone(58, 0, len([]rune(s)), 2, SpotNews, "")
	}
	return d.lines(), d.zones
}
