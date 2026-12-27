package office

import (
	"fmt"

	"github.com/drjzlyan/dhi/internal/ansi"
	"github.com/drjzlyan/dhi/internal/tui/theme"
)

type drawer struct {
	*canvas
	o     *Office
	l     layout
	pal   theme.OfficePalette
	zones []Zone
}

var (
	white = rgb{R: 255, G: 255, B: 255}
	ink   = rgb{R: 0x24, G: 0x1c, B: 0x2c}
)

func (d *drawer) zone(x, y, w, h int, s Spot, agent string) {
	top := max(y, 0) / 2
	d.zones = append(d.zones, Zone{X: x, Y: top, W: w, H: (min(y+h, d.h)+1)/2 - top, Spot: s, Agent: agent})
}

func (d *drawer) sign(col, row int, s string) {
	bg := theme.ToRGB(theme.Current.Accent)
	d.label(col, row, d.w, s, on(bg), true, &bg)
}

// on is the readable text colour for a background.
func on(bg rgb) rgb {
	if theme.ContrastRatio(white, bg) >= theme.ContrastRatio(ink, bg) {
		return white
	}
	return ink
}

func plural(n int, s string) string {
	if n != 1 {
		s += "s"
	}
	return fmt.Sprintf("%d %s", n, s)
}

// room is the floor: long, quiet planks.
func (d *drawer) room() {
	p := d.pal
	for y := d.l.wall; y < d.h; y++ {
		plank := y / 6
		for x := range d.w {
			v := p.Floor
			if plank%2 == 1 {
				v = p.FloorAlt
			}
			if y%6 == 5 || (x+plank*37)%74 == 0 {
				v = p.Seam
			}
			d.set(x, y, v)
		}
	}
	d.tint(0, d.l.wall, d.w, 2, p.Shadow, 0.5)
}

func (d *drawer) wall() {
	p, l := d.pal, d.l
	d.rect(0, 0, d.w, l.wall, p.Wall)
	d.rect(0, 0, d.w, 1, p.WallTop)
	d.rect(0, l.wall-1, d.w, 1, p.Skirting)
	h := l.wall - 3 // of everything that hangs here

	// Bookshelf: what the crew has learned.
	d.rect(2, 2, 27, h, p.DeskEdge)
	books := []rgb{p.Pot, p.Glass, p.Leaf, p.DeskTop, p.RugEdge, p.Paper, p.LeafDark, p.Metal}
	shelf := (h - 3) / 2
	for s := range 2 {
		y := 3 + s*(shelf+1)
		d.rect(3, y, 25, shelf, theme.Mix(p.DeskEdge, rgb{}, 0.45))
		for x := range 25 {
			if (x*7+s*3)%11 == 0 {
				continue
			}
			bh := shelf - (x*5+s)%2
			d.rect(3+x, y+shelf-bh, 1, bh, books[(x*3/2+s*5)%len(books)])
		}
	}
	d.zone(2, 1, 27, l.wall, SpotLibrary, "")

	rx := l.reviewX()
	if n := (rx - 32) / 17; n > 0 { // windows, spread over the gap
		gap := (rx - 30 - n*14) / (n + 1)
		for i := range n {
			d.window(30+gap+i*(14+gap), h)
		}
	}
	d.reviewScreen(rx, h)
	d.taskWall(l.rightX, h)
}

func (d *drawer) window(x, h int) {
	top, bottom, night := theme.OfficeSky(d.o.last.Hour)
	d.rect(x, 2, 14, h-1, d.pal.Metal)
	gh := h - 3
	for y := range gh {
		d.rect(x+1, 3+y, 12, 1, theme.Mix(top, bottom, float64(y)/float64(gh-1)))
	}
	if night {
		d.set(x+4, 4, white)
		d.set(x+10, 5, theme.Mix(white, top, 0.4))
	} else {
		cx := (d.o.tick/14 + x) % 24 // a slow cloud
		for i := range 5 {
			if q := cx + i - 5; q >= 0 && q < 12 {
				d.set(x+1+q, 4, theme.Mix(white, top, 0.2))
				if i > 0 && i < 4 {
					d.set(x+1+q, 3, theme.Mix(white, top, 0.4))
				}
			}
		}
	}
	for i := range 6 { // the city
		bh := 2 + (i*5+x)%4
		d.rect(x+1+i*2, 3+gh-bh, 2, bh, theme.Mix(bottom, rgb{R: 20, G: 20, B: 45}, 0.72))
		if night && (i+x+d.o.tick/50)%3 != 0 {
			d.set(x+1+i*2+i%2, 4+gh-bh, rgb{R: 255, G: 214, B: 120})
		}
	}
	d.rect(x+6, 3, 1, gh, d.pal.Metal)
	d.rect(x-1, 1+h, 16, 1, d.pal.WallTop)
}

// reviewScreen shows a diff that scrolls while somebody reviews.
func (d *drawer) reviewScreen(x, h int) {
	busy := false
	for _, a := range d.o.last.Agents {
		busy = busy || a.State == Reviewing
	}
	p := d.pal
	d.rect(x, 1, 27, h+1, p.Frame)
	d.rect(x+1, 2, 25, h-1, p.Screen)
	add, del := theme.ToRGB(theme.Current.Success), theme.ToRGB(theme.Current.Danger)
	roll := 0
	if busy {
		roll = d.o.tick / 5
	}
	for i := range (h - 1) / 2 {
		k := i + roll
		c := theme.Mix(p.Metal, p.Screen, 0.5)
		switch k % 5 {
		case 1, 2:
			c = add
		case 3:
			c = del
		}
		if !busy {
			c = theme.Mix(c, p.Screen, 0.5)
		}
		d.rect(x+3+(k%3)*2, 3+i*2, 5+(k*7)%14, 1, c)
	}
	d.zone(x, 1, 27, h+2, SpotReview, "")
}

// taskWall is the board: a note per card, a column per lane.
func (d *drawer) taskWall(x, h int) {
	p, w := d.pal, d.l.rightW-1
	d.rect(x, 1, w, h+1, p.MetalDark)
	d.rect(x+1, 2, w-2, h-1, p.Paper)
	cur := theme.Current
	notes := []rgb{theme.ToRGB(cur.TextMuted), theme.ToRGB(cur.Info), theme.ToRGB(cur.Accent), theme.ToRGB(cur.Success)}
	lane := (w - 2) / 4
	per := (lane - 1) / 3
	place := func(i, k int) (int, int) {
		return x + 3 + i*lane + (k%per)*3, 3 + (k/per)*3
	}
	most := per * ((h - 2) / 3)
	for i, n := range d.o.last.Board {
		lx := x + 1 + i*lane
		if i > 0 {
			d.rect(lx, 2, 1, h-1, theme.Mix(p.Paper, p.MetalDark, 0.35))
		}
		for k := range min(n-d.o.landing(i), most) {
			nx, ny := place(i, k)
			d.rect(nx, ny, 2, 2, notes[i])
			d.set(nx+1, ny+1, theme.Mix(notes[i], rgb{}, 0.2))
		}
	}
	d.cards(func(i int) (int, int) {
		return place(i, min(max(d.o.last.Board[i]-1, 0), most-1))
	}, notes)
	d.zone(x, 1, w, h+2, SpotBoard, "")
}

// rug is the floor of the meeting room.
func (d *drawer) rug() {
	p := d.pal
	x, y, w, h := d.l.meeting()
	d.rect(x, y, w, h, p.RugEdge)
	d.rect(x+1, y+1, w-2, h-2, p.Rug)
	if w >= 36 && h >= 30 { // plants in the corners
		for _, px := range []int{x + 2, x + w - 7} {
			d.sprite(px, y+h-9, []string{"..L..", ".LlL.", "LlLlL", ".lLl.", "..l..", ".OOO.", ".OOO."},
				map[byte]rgb{'L': p.Leaf, 'l': p.LeafDark, 'O': p.Pot})
		}
	}
	d.zone(x, y, w, h, SpotMeeting, "")
}

func (d *drawer) table() {
	p := d.pal
	x, y, w, h := d.l.meeting()
	top, both := d.l.tableTop()
	ty := top + 12
	d.tint(x+3, ty+5, w-5, 2, p.Shadow, 0.5)
	d.rect(x+2, ty, w-4, 4, p.DeskTop)
	d.rect(x+2, ty+4, w-4, 2, p.DeskEdge)
	for i := range (w - 6) / 7 {
		d.rect(x+5+i*7, ty+1, 3, 2, p.Paper)
	}
	s := "meeting room"
	if n := d.o.last.Sessions; n > 0 {
		s = plural(n, "ideation")
	}
	if !both {
		d.label(x+2, (y+h-4)/2, w-4, s, on(p.Rug), false, &p.Rug)
	} else {
		d.label(x+2, (ty+4)/2, w-4, " "+s+" ", white, false, &p.DeskEdge)
	}
}

// desk is drawn in front of its owner.
func (d *drawer) desk(at point, a *Agent) {
	p := d.pal
	x, y := at.x-1, at.y+12
	d.tint(x+1, y+6, deskW-1, 1, p.Shadow, 0.5)
	// The screen stands beside the person and faces you.
	sx := x + 14
	d.rect(sx, y-8, 10, 7, p.Frame)
	d.rect(sx+1, y-7, 8, 5, p.Screen)
	d.rect(sx+4, y-1, 2, 1, p.MetalDark)
	d.rect(x, y, deskW, 2, p.DeskTop)
	d.rect(x, y+2, deskW, 4, p.Desk)
	d.rect(x, y+5, deskW, 1, p.DeskEdge)
	if a == nil { // a free desk: waiting for the next hire
		d.rect(sx+1, y-7, 8, 5, p.ScreenDim)
		return
	}
	look := theme.LookFor(a.ID)
	home := d.o.actors[a.ID] != nil && d.o.actors[a.ID].pos == at
	d.code(sx+1, y-7, *a, home)
	d.rect(x+3, y, 8, 1, p.MetalDark) // keyboard
	if home && a.State == Working {   // both hands fly over it
		t := d.o.tick
		d.rect(x+3+t%2, y-t%2, 2, 1, look.Skin)
		d.rect(x+8+(t/2)%2, y-(t+1)%2, 2, 1, look.Skin)
	}
	d.rect(x+12, y-1, 2, 2, look.Cape) // their mug
	if home {                          // still warm
		up := (d.o.tick/3 + len(a.ID)) % 4
		d.tint(x+12+up%2, y-3-up, 1, 1, white, 0.45-0.1*float64(up))
	}
	bg, fg, name := p.Desk, white, a.Name
	if a.ID == d.o.last.Selected {
		bg, name = theme.ToRGB(theme.Current.Accent), "▸ "+name
		fg = on(bg)
	}
	if ansi.Width(name) > 17 {
		name = ansi.Clip(name, 16) + "…"
	}
	row := (y + 2) / 2
	d.label(x+1, row, 19, " "+name+" ", fg, true, &bg)
	mark, c := stateMark(a.State)
	d.label(x+deskW-3, row, 1, mark, c, true, &p.Desk)
	d.zone(x, at.y, deskW, unitH, SpotAgent, a.ID)
}

// stateMark is the state on the name plate: a shape, not only a colour.
func stateMark(s State) (string, rgb) {
	switch s {
	case Ready:
		return "○", white
	case Queued:
		return "+", white
	case Asking:
		return "!", rgb{R: 0xff, G: 0xec, B: 0x9a}
	default:
		return "●", rgb{R: 0xb6, G: 0xf5, B: 0xa8}
	}
}

// code fills an agent's screen: lines run by while it works.
func (d *drawer) code(x, y int, a Agent, home bool) {
	look := theme.LookFor(a.ID)
	if !home || a.State != Working {
		d.rect(x+1, y+1, 1, 1, look.Shirt) // a calm prompt
		if d.o.tick/6%2 == 0 {
			d.rect(x+3, y+1, 2, 1, theme.Mix(look.Shirt, white, 0.3))
		}
		return
	}
	cols := []rgb{look.Shirt, theme.ToRGB(theme.Current.Info), theme.ToRGB(theme.Current.Success), d.pal.Metal}
	roll := d.o.tick / 3
	for i := range 3 {
		k := roll + i
		in := (k * 3) % 3
		n := 2 + (k*5)%4
		d.rect(x+1+in, y+i*2, n, 1, cols[k%len(cols)])
		if n < 4 {
			d.rect(x+2+in+n, y+i*2, 2, 1, cols[(k+1)%len(cols)])
		}
	}
}

func (d *drawer) agent(a Agent, act *actor) {
	t := d.o.tick
	look := theme.LookFor(a.ID)
	seed := int(look.Hair.R) + len(a.ID)*13
	walking := len(act.path) > 0
	x, y := act.pos.x, act.pos.y
	if walking { // they are quick: streaks trail behind
		for i := range 4 {
			w := 5 + (i*3+t)%5
			sx := x - w
			if act.dx < 0 {
				sx = x + personW
			}
			if act.dx != 0 {
				d.tint(sx, y+4+i*3, w, 1, look.Cape, 0.55)
			}
		}
	}
	d.tint(x+2, y+personH-1, 8, 1, d.pal.Shadow, 0.7)
	person(d.canvas, x, y, look, pose{step: act.step, walking: walking, dx: act.dx,
		blink: (t+seed)%37 < 2, hand: !walking && a.State == Asking, wave: t/4%2 == 1,
		nod: !walking && nods(a.State, t+seed)}, d.pal.Rim)
	if act.room || walking {
		d.zone(x, y, personW, personH, SpotAgent, a.ID)
	}
}

// nods is the small movement of somebody who sits still: a breath, or the
// rhythm of typing.
func nods(s State, t int) bool {
	if s == Working {
		return t%11 < 3
	}
	return t%16 < 6
}

// bubble is what the agent is doing, over its head.
func (d *drawer) bubble(a Agent, act *actor) {
	s := a.Doing
	bg := d.pal.Paper
	if len(act.path) > 0 || s == "" || a.State == Ready {
		return
	}
	if a.State == Asking {
		bg = rgb{R: 0xff, G: 0xd8, B: 0x5e}
	}
	limit := deskW - 3
	if act.room {
		limit = aisleW - 1 // the neighbour's head is right there
	}
	if ansi.Width(s) > limit-2 {
		s = ansi.Clip(s, limit-3) + "…"
	}
	s = " " + s + " "
	n := ansi.Width(s)
	d.label(min(max(act.pos.x, 0), d.w-n), max(act.pos.y/2-1, 0), n, s, ink, false, &bg)
}

// yourDesk is where requests wait for you.
func (d *drawer) yourDesk() {
	p, l := d.pal, d.l
	w := deskW + 1
	x, y := l.rightX+(l.rightW-w)/2, l.youY+8
	accent := theme.ToRGB(theme.Current.Accent)
	d.tint(x+1, y+8, w-1, 1, p.Shadow, 0.5)
	d.rect(x+9, y-7, 13, 7, p.Frame)
	d.rect(x+10, y-6, 11, 5, accent)
	d.rect(x+11, y-5, 9, 3, p.Screen)
	d.rect(x+15, y, 2, 1, p.MetalDark)
	d.rect(x, y, w, 2, p.DeskTop)
	d.rect(x, y+2, w, 6, p.Desk)
	d.rect(x, y+7, w, 1, p.DeskEdge)
	n := d.o.last.Waiting
	for i := range min(n, 4) { // the tray
		d.rect(x+2, y-1-i, 5, 1, theme.Mix(p.Paper, p.Metal, float64(i%2)*0.4))
	}
	text, bg, fg := " your desk ", p.Desk, white
	if n > 0 {
		text, bg, fg = fmt.Sprintf(" ◆ %d waiting for you ", n), rgb{R: 0xff, G: 0xd8, B: 0x5e}, ink
	}
	d.label(x+1, (y+4)/2, w-2, text, fg, true, &bg)
	d.zone(x, y-8, w, youH-1, SpotYou, "")
}
