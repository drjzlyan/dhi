package office

import (
	"fmt"
	"math/rand"
	"reflect"
	"strings"
	"testing"

	"github.com/drjzlyan/dhi/internal/ansi"
	"github.com/drjzlyan/dhi/internal/tui/theme"
)

func crew(n int, st func(i int) State) Scene {
	s := Scene{Board: [4]int{9, 2, 1, 40}, Waiting: 2, Sessions: 1, News: 2, Hour: 22, Selected: "a0"}
	for i := range n {
		id := fmt.Sprintf("a%d", i)
		s.Agents = append(s.Agents, Agent{ID: id, Name: id, State: st(i), Doing: "edit a/very/long/path/to/users.go"})
	}
	return s
}

func settle(o *Office) {
	for range 400 {
		if o.Step(); !o.Moving() {
			return
		}
	}
}

func TestEveryRowIsAsWideAsAsked(t *testing.T) {
	for _, rows := range []int{MinRows, 33, 60} {
		for cols := MinCols; cols <= 240; cols += 7 {
			o := New()
			o.Set(crew(9, func(i int) State { return State(i % 7) }), cols, rows)
			o.Step()
			lines, zones := o.View()
			if len(lines) != rows {
				t.Fatalf("%dx%d: %d rows", cols, rows, len(lines))
			}
			for i, l := range lines {
				if w := ansi.Width(l); w != cols {
					t.Fatalf("%dx%d row %d is %d wide", cols, rows, i, w)
				}
			}
			for _, z := range zones {
				if z.H <= 0 || z.W <= 0 || z.Y < 0 || z.Y+z.H > rows || z.X+z.W > cols {
					t.Fatalf("%dx%d: zone outside the room: %+v", cols, rows, z)
				}
			}
		}
	}
}

// Whatever the mix of states, nobody who stands still covers anybody else.
func TestPeopleNeverOverlap(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	for _, size := range [][2]int{{92, 28}, {120, 28}, {120, 33}, {160, 40}, {220, 58}} {
		for round := range 60 {
			o := New()
			for range 3 { // states change under way, too
				o.Set(crew(1+r.Intn(20), func(int) State { return State(r.Intn(7)) }), size[0], size[1])
				settle(o)
			}
			var at []point
			for _, a := range o.actors {
				if a.pos.y < o.rows*2 {
					at = append(at, a.pos)
				}
			}
			for i, p := range at {
				for _, q := range at[i+1:] {
					if abs(p.x-q.x) < personW && abs(p.y-q.y) < personH {
						t.Fatalf("%v round %d: people at %v and %v overlap", size, round, p, q)
					}
				}
			}
		}
	}
}

func TestDesksStayPutAndPeopleComeBack(t *testing.T) {
	o := New()
	o.Set(crew(6, func(int) State { return Ready }), 120, 29)
	home := o.actors["a3"].pos
	for _, st := range []State{Reviewing, Learning, Asking, Queued, Working} {
		o.Set(crew(6, func(i int) State {
			if i == 3 {
				return st
			}
			return Ready
		}), 120, 29)
		settle(o)
		if away := st == Reviewing || st == Learning || st == Asking; (o.actors["a3"].pos != home) != away {
			t.Errorf("state %d: at %v, desk %v", st, o.actors["a3"].pos, home)
		}
	}
	if o.actors["a3"].pos != home {
		t.Error("did not return to the own desk")
	}
}

func TestPeopleOfOtherFloorsUseTheRooms(t *testing.T) {
	o := New()
	s := crew(12, func(i int) State {
		if i == 11 {
			return Meeting
		}
		return Ready
	})
	o.Set(s, 120, 29)
	if n := Floors(12, 120, 29); n != 2 {
		t.Fatalf("%d floors", n)
	}
	_, zones := o.View()
	if !hasAgent(zones, "a11") || hasAgent(zones, "a10") {
		t.Error("floor 1 shows who is in the meeting, not who sits upstairs")
	}
	o.ShowDesk("a10")
	o.Set(s, 120, 29)
	if _, zones = o.View(); o.Floor() != 1 || !hasAgent(zones, "a10") {
		t.Error("the desk's floor is not shown")
	}
	o.SetFloor(99)
	if o.Floor() != 1 {
		t.Error("went above the top floor")
	}
}

func hasAgent(zs []Zone, id string) bool {
	for _, z := range zs {
		if z.Agent == id {
			return true
		}
	}
	return false
}

func TestSamePictureForSameSteps(t *testing.T) {
	draw := func() []string {
		o := New()
		o.Set(crew(6, func(int) State { return Ready }), 120, 29)
		o.Set(crew(6, func(i int) State { return State(i) }), 120, 29)
		for range 9 {
			o.Step()
		}
		l, _ := o.View()
		return l
	}
	if !reflect.DeepEqual(draw(), draw()) {
		t.Error("the picture is not deterministic")
	}
	o := New()
	o.Set(crew(6, func(int) State { return Ready }), 120, 29)
	o.Set(crew(6, func(int) State { return Reviewing }), 120, 29)
	if !o.Moving() {
		t.Error("nobody walks")
	}
	if o.Settle(); o.Moving() || o.actors["a0"].pos != o.actors["a0"].goal {
		t.Error("Settle left somebody on the way")
	}
}

func TestEverySpotIsThere(t *testing.T) {
	o := New()
	o.Set(crew(3, func(int) State { return Ready }), MinCols, MinRows)
	lines, zones := o.View()
	got := map[Spot]bool{}
	for _, z := range zones {
		got[z.Spot] = true
	}
	for _, s := range []Spot{SpotAgent, SpotBoard, SpotReview, SpotMeeting, SpotLibrary, SpotYou, SpotNews} {
		if !got[s] {
			t.Errorf("no %s", s)
		}
	}
	if text := ansi.Strip(strings.Join(lines, "\n")); !strings.Contains(text, "2 waiting for you") || !strings.Contains(text, "▸ a0") {
		t.Errorf("signs missing:\n%s", text)
	}
}

// Every letter in the room meets WCAG AA on what is behind it.
func TestTextIsReadable(t *testing.T) {
	old := theme.Current
	defer func() { theme.Current = old }()
	for _, tk := range []theme.Tokens{theme.Dark(), theme.Light(), theme.HighContrast()} {
		theme.Current = tk
		for _, size := range [][2]int{{120, 29}, {200, 58}} {
			o := New()
			o.Set(crew(14, func(i int) State { return State(i % 7) }), size[0], size[1])
			l := layoutFor(size[0], size[1])
			d := &drawer{canvas: newCanvas(size[0], size[1]), o: o, l: l, pal: theme.Office()}
			d.table()
			d.yourDesk()
			for i := range o.last.Agents[:l.capacity()%15] {
				d.desk(l.seat(i), &o.last.Agents[i])
				d.bubble(o.last.Agents[i], o.actors[o.last.Agents[i].ID])
			}
			d.sign(31, 0, " floor 1 of 2 ")
			for _, g := range d.text {
				if g.r == 0 || g.r == ' ' {
					continue
				}
				if !g.own {
					t.Fatalf("%s: %q has no background of its own", tk.Name, g.r)
				}
				if c := theme.ContrastRatio(g.fg, g.bg); c < 4.5 {
					t.Errorf("%s: %q %v on %v is %.2f:1", tk.Name, g.r, g.fg, g.bg, c)
				}
			}
		}
	}
}
