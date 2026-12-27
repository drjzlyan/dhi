package office

import (
	"reflect"
	"testing"
)

func TestHalfStepsOnlySmoothTheWalk(t *testing.T) {
	start := func() *Office {
		o := New()
		o.Set(crew(6, func(int) State { return Ready }), 120, 29)
		o.Set(crew(6, func(int) State { return Reviewing }), 120, 29)
		return o
	}
	a, b := start(), start()
	for range 7 {
		a.Step()
		b.StepHalf()
		b.StepHalf()
	}
	la, _ := a.View()
	lb, _ := b.View()
	if a.tick != 7 || b.tick != 7 || !reflect.DeepEqual(la, lb) {
		t.Errorf("two half steps are not one step (ticks %d, %d)", a.tick, b.tick)
	}
}

func TestAWalkEasesInAndOut(t *testing.T) {
	a := &actor{pos: point{0, 0}, goal: point{20, 10}, path: []point{{20, 0}, {20, 10}}, placed: true}
	var by []int
	for len(a.path) > 0 {
		was := a.pos
		a.walk()
		by = append(by, abs(a.pos.x-was.x)+abs(a.pos.y-was.y))
	}
	if a.pos != a.goal || by[0] != 1 || by[1] != speed || by[len(by)-1] != 1 {
		t.Errorf("steps %v, ends at %v", by, a.pos)
	}
	for _, n := range by {
		if n > speed || n == 0 {
			t.Fatalf("a jump or a stall in %v", by)
		}
	}
}

func TestACardThatMovesSlidesOnce(t *testing.T) {
	o := New()
	scene := func(lanes map[string]int) Scene {
		s := crew(2, func(int) State { return Ready })
		s.Board, s.Lanes = [4]int{}, lanes
		for _, l := range lanes {
			s.Board[l]++
		}
		return s
	}
	o.Set(scene(map[string]int{"a": 0, "b": 1}), 120, 29)
	if o.Moving() {
		t.Fatal("cards that were there already slide")
	}
	done := scene(map[string]int{"a": 0, "b": doneLane, "new": 0})
	o.Set(done, 120, 29)
	o.Set(done, 120, 29) // drawn again before the next frame
	if len(o.slides) != 1 || o.landing(doneLane) != 1 {
		t.Fatalf("slides = %+v, want b once", o.slides)
	}
	frames := 0
	for o.Moving() {
		o.View()
		o.StepHalf()
		if frames++; frames > 200 {
			t.Fatal("the slide never ends")
		}
	}
	if frames != slideFrames+cheerFrames {
		t.Errorf("a card that got done moves for %d frames, want %d", frames, slideFrames+cheerFrames)
	}

	many := map[string]int{"a": 1, "b": 0, "new": 2}
	for _, id := range []string{"c", "d"} {
		many[id] = 0
	}
	o.Set(scene(many), 120, 29)
	all := map[string]int{}
	for id := range many {
		all[id] = doneLane
	}
	o.Settle()
	if o.Set(scene(all), 120, 29); o.Moving() {
		t.Error("a bulk move is a storm of cards")
	}
	o.Set(scene(map[string]int{"a": 0}), 120, 29)
	if o.Settle(); o.Moving() {
		t.Error("reduced motion still moves a card")
	}
	o.Set(scene(map[string]int{"a": 1}), 140, 40)
	if o.Moving() {
		t.Error("a resize animates the wall")
	}
}

func TestPeopleAtRestBreathe(t *testing.T) {
	for _, s := range []State{Ready, Working} {
		up, down := 0, 0
		for t := range 200 {
			if nods(s, t) {
				down++
			} else {
				up++
			}
		}
		if down == 0 || up <= down {
			t.Errorf("state %d: %d up, %d down", s, up, down)
		}
	}
}
