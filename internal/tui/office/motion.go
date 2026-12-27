package office

import (
	"sort"

	"github.com/drjzlyan/dhi/internal/tui/theme"
)

// The office has two clocks. People and cards move on motion frames, twice
// as often as the tick that typing, blinking and the sky follow, so a walk
// is smooth and nothing else speeds up because of it.

// slide is a card on its way to another lane of the task wall.
type slide struct {
	from, to int
	age      int
}

const (
	slideFrames = 16 // about 0.8 s
	cheerFrames = 20 // about 1 s more for a card that reached done
	maxSlides   = 4  // more cards at once move without a show
	doneLane    = 3
)

// Step moves the simulation one tick.
func (o *Office) Step() {
	o.tick++
	o.frame()
	o.frame()
}

// StepHalf moves people and cards by one frame, half a tick.
func (o *Office) StepHalf() {
	if o.half = !o.half; !o.half {
		o.tick++
	}
	o.frame()
}

func (o *Office) frame() {
	for _, a := range o.actors {
		a.walk()
	}
	kept := o.slides[:0]
	for _, s := range o.slides {
		s.age++
		if s.age < slideFrames || s.to == doneLane && s.age < slideFrames+cheerFrames {
			kept = append(kept, s)
		}
	}
	o.slides = kept
}

// walk goes one frame along the path, slower at both ends.
func (a *actor) walk() {
	left := speed
	if a.step == 0 || a.remaining() <= speed {
		left = 1
	}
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

func (a *actor) remaining() int {
	n, at := 0, a.pos
	for _, p := range a.path {
		n += abs(p.x-at.x) + abs(p.y-at.y)
		at = p
	}
	return n
}

// moveCards starts a slide for every card whose lane changed since the last
// scene. show is false when there is nothing to compare with.
func (o *Office) moveCards(lanes map[string]int, show bool) {
	if show {
		var ids []string
		for id, to := range lanes {
			if from, known := o.lanes[id]; known && from != to {
				ids = append(ids, id)
			}
		}
		sort.Strings(ids)
		if len(ids)+len(o.slides) <= maxSlides {
			for _, id := range ids {
				o.slides = append(o.slides, slide{from: o.lanes[id], to: lanes[id]})
			}
		}
	} else {
		o.slides = nil
	}
	o.lanes = lanes
}

// landing is how many cards are still on their way to a lane.
func (o *Office) landing(lane int) int {
	n := 0
	for _, s := range o.slides {
		if s.to == lane && s.age < slideFrames {
			n++
		}
	}
	return n
}

// cards draws the cards on their way over the wall, and a short cheer where
// one reached done. at is where the newest card of a lane hangs.
func (d *drawer) cards(at func(lane int) (x, y int), notes []rgb) {
	for i, s := range d.o.slides {
		x1, y1 := at(s.to)
		if s.age >= slideFrames { // sparks fly from the card that got done
			r := (s.age - slideFrames) / 3
			cols := []rgb{notes[2], notes[3], notes[1], {R: 0xff, G: 0xd8, B: 0x5e}}
			for k, v := range [8]point{{1, 0}, {1, 1}, {0, 1}, {-1, 1}, {-1, 0}, {-1, -1}, {0, -1}, {1, -1}} {
				if r > 0 && (k+s.age/3)%4 != 0 {
					d.set(x1+v.x*(r+1), y1+v.y*r, cols[(k+i)%len(cols)])
				}
			}
			continue
		}
		x0, y0 := at(s.from)
		t := float64(s.age) / slideFrames
		t = t * t * (3 - 2*t) // slow, quick, slow
		x, y := x0+int(float64(x1-x0)*t+0.5), y0+int(float64(y1-y0)*t+0.5)
		if s.age > 2 && s.age < slideFrames-3 {
			y-- // lifted off the wall
			d.tint(x, y+3, 3, 1, d.pal.Shadow, 0.4)
		}
		d.rect(x, y, 3, 3, theme.Mix(notes[s.to], white, 0.25))
		d.set(x+1, y+1, theme.Mix(notes[s.to], rgb{}, 0.25))
	}
}
