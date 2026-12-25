package office

import (
	"strconv"
	"strings"

	"github.com/drjzlyan/dhi/internal/ansi"
	"github.com/drjzlyan/dhi/internal/tui/theme"
)

type rgb = theme.RGB

// canvas is a pixel grid drawn with half blocks: one cell is one pixel wide
// and two tall, which makes pixels about square. Text sits on top in whole
// cells and keeps the pixels behind it as its background.
type canvas struct {
	w, h int // pixels; h is even
	px   []rgb
	text []glyph // w × h/2
}

type glyph struct {
	r    rune
	fg   rgb
	bg   rgb
	own  bool // bg is set, not the pixels behind
	bold bool
}

func newCanvas(cols, rows int) *canvas {
	return &canvas{w: cols, h: rows * 2, px: make([]rgb, cols*rows*2), text: make([]glyph, cols*rows)}
}

func (c *canvas) set(x, y int, v rgb) {
	if x >= 0 && y >= 0 && x < c.w && y < c.h {
		c.px[y*c.w+x] = v
	}
}

func (c *canvas) at(x, y int) rgb {
	if x < 0 || y < 0 || x >= c.w || y >= c.h {
		return rgb{}
	}
	return c.px[y*c.w+x]
}

func (c *canvas) rect(x, y, w, h int, v rgb) {
	for j := y; j < y+h; j++ {
		for i := x; i < x+w; i++ {
			c.set(i, j, v)
		}
	}
}

// tint blends a rectangle towards v: shadows and light.
func (c *canvas) tint(x, y, w, h int, v rgb, t float64) {
	for j := y; j < y+h; j++ {
		for i := x; i < x+w; i++ {
			c.set(i, j, theme.Mix(c.at(i, j), v, t))
		}
	}
}

// sprite draws rows of palette letters; '.' and ' ' are clear.
func (c *canvas) sprite(x, y int, rows []string, pal map[byte]rgb) {
	for j, row := range rows {
		for i := 0; i < len(row); i++ {
			if v, ok := pal[row[i]]; ok {
				c.set(x+i, y+j, v)
			}
		}
	}
}

// label writes text at cell (col, row), clipped to max cells.
func (c *canvas) label(col, row, limit int, s string, fg rgb, bold bool, bg *rgb) {
	n := 0
	for _, r := range s {
		if n >= limit {
			break
		}
		if ansi.Width(string(r)) != 1 {
			r = '·' // the grid is one cell per rune
		}
		x := col + n
		n++
		if x < 0 || x >= c.w || row < 0 || row >= c.h/2 {
			continue
		}
		g := glyph{r: r, fg: fg, bold: bold}
		if bg != nil {
			g.bg, g.own = *bg, true
		}
		c.text[row*c.w+x] = g
	}
}

// lines renders the canvas, one string per cell row.
func (c *canvas) lines() []string {
	out := make([]string, c.h/2)
	for row := range out {
		var b strings.Builder
		var fg, bg rgb
		var bold bool
		first := true
		for x := 0; x < c.w; x++ {
			top, bottom := c.px[row*2*c.w+x], c.px[(row*2+1)*c.w+x]
			r, f, g, bd := '▀', top, bottom, false
			if t := c.text[row*c.w+x]; t.r != 0 {
				r, f, bd = t.r, t.fg, t.bold
				if g = theme.Mix(top, bottom, 0.5); t.own {
					g = t.bg
				}
			} else if top == bottom {
				r = ' '
				if !first {
					f = fg // a blank needs no new foreground
				}
			}
			if first || bd != bold {
				if bd {
					b.WriteString("\x1b[1m")
				} else if !first {
					b.WriteString("\x1b[22m")
				}
			}
			if first || f != fg {
				sgr(&b, 38, f)
			}
			if first || g != bg {
				sgr(&b, 48, g)
			}
			fg, bg, bold, first = f, g, bd, false
			b.WriteRune(r)
		}
		b.WriteString("\x1b[0m")
		out[row] = b.String()
	}
	return out
}

func sgr(b *strings.Builder, layer int, c rgb) {
	b.WriteString("\x1b[")
	b.WriteString(strconv.Itoa(layer))
	b.WriteString(";2;")
	b.WriteString(strconv.Itoa(int(c.R)))
	b.WriteByte(';')
	b.WriteString(strconv.Itoa(int(c.G)))
	b.WriteByte(';')
	b.WriteString(strconv.Itoa(int(c.B)))
	b.WriteByte('m')
}
