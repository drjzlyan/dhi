package office

import "github.com/drjzlyan/dhi/internal/tui/theme"

// People are 12 pixels wide and 17 tall, feet at the bottom row. Letters:
// H/h hair, S/s skin, E eye, W eye white, M mouth, C/c shirt, K/k cape,
// P trousers, B shoes, X/x accessory.

const (
	personW = 12
	personH = 17
)

// hair is drawn over the head (rows 0-8), one per style.
var hair = [theme.OfficeHairStyles][]string{
	{ // short
		"...HHHHHH...",
		"..HHhhHHHH..",
		"..HHHHHHHH..",
		"..HH....HH..",
		"..H......H..",
	},
	{ // bun
		"....HHHH....",
		"...HHhHHH...",
		"..HHHHHHHH..",
		"..HHhhHHHH..",
		"..HH....HH..",
		"..H......H..",
	},
	{ // long
		"...HHHHHH...",
		"..HHhhHHHH..",
		".HHHHHHHHHH.",
		".HHH....HHH.",
		".HH......HH.",
		".HH......HH.",
		".HH......HH.",
		".HH......HH.",
		".hH......Hh.",
	},
	{ // curly
		"..HhHHhHHh..",
		".HHHhHHHhHH.",
		".hHHHHHHHHh.",
		".HHh....hHH.",
		".Hh......hH.",
		".HH......HH.",
	},
	{ // spiky
		"..H..HH..H..",
		"..HHHHHHHH..",
		"..HhHHhHHH..",
		"..HH.HH.HH..",
		"..H......H..",
	},
	{ // side part
		"...HHHHHHH..",
		"..hhHHHHHHH.",
		"..HHHHHHHHH.",
		"..H..HHHHHH.",
		".........HH.",
		".........H..",
	},
	{ // shaved
		"............",
		"...hhhhhh...",
		"..hHHHHHHh..",
		"..h......h..",
	},
}

var head = []string{
	"............",
	"...SSSSSS...",
	"..SSSSSSSS..",
	"..SSSSSSSS..",
	"..SSSSSSSS..",
	".SSESSSSESS.",
	"..SSSSSSSS..",
	"..SSSMMSSS..",
	"...sSSSSs...",
}

var headBlink = replaceRow(head, 5, ".SSsSSSSsSS.")

var extras = [5][]string{
	nil,
	{"", "", "", "", "", "..XEXXXXEX..", "..XXX..XXX.."},                                     // glasses
	{"...XXXXXX...", "..X......X..", "", "", ".XX......XX.", ".XX......XX.", ".XX......XX."}, // headphones
	{"", "", "", "", "..xxxxxxxx..", ".xXXXXXXXXx.", "..xxxxxxxx.."},                         // visor
	{"", "", "", "", "", "", "..HSSSSSSH..", "..HHHMMHHH..", "...HHHHHH..."},                 // beard
}

var torso = []string{
	"...CCSSCC...",
	"..CCCCCCCC..",
	".CCcCCCCcCC.",
	".CCcCCCCcCC.",
	".SScCCCCcSS.",
}

// torsoHand raises one arm: this person needs you.
var torsoHand = []string{
	"...CCSSCC.SS",
	"..CCCCCCCCCC",
	".CCcCCCCcCC.",
	".CCcCCCCc...",
	".SScCCCCc...",
}

// torsoWave is the other half of the wave.
var torsoWave = []string{
	"...CCSSCC..S",
	"..CCCCCCCCSS",
	".CCcCCCCcCC.",
	".CCcCCCCc...",
	".SScCCCCc...",
}

var legs = [4][]string{
	{"...PPPPPP...", "...PP..PP...", "...BB..BB..."},
	{"...PPPPPP...", "..PPP..PP...", "..BB...BB..."},
	{"...PPPPPP...", "...PP..PP...", "...BB..BB..."},
	{"...PPPPPP...", "...PP..PPP..", "...BB...BB.."},
}

// The cape hangs behind the shoulders and swings while walking.
var cape = [3][]string{
	{"..KKKKKKKK..", ".KKKKKKKKKK.", ".KKKKKKKKKK.", ".KKKKKKKKKK.", ".kKKKKKKKKk.", ".kKKKKKKKKk.", "..kKKKKKKk.."},
	{"..KKKKKKKK..", ".KKKKKKKKKK.", "KKKKKKKKKKK.", "KKKKKKKKKK..", "kKKKKKKKKK..", "kkKKKKKKK...", ".kkKKKKK...."},
	{"..KKKKKKKK..", ".KKKKKKKKKK.", ".KKKKKKKKKKK", "..KKKKKKKKKK", "..KKKKKKKKKk", "...KKKKKKKkk", "....KKKKKkk."},
}

func replaceRow(rows []string, i int, with string) []string {
	out := append([]string(nil), rows...)
	out[i] = with
	return out
}

type pose struct {
	step    int  // walking frame, 0 when standing
	walking bool // legs and cape move
	hand    bool // one arm up
	wave    bool // the raised arm leans out
	nod     bool // the head is a pixel lower
	blink   bool
	dx      int // direction of travel, for the cape
}

// person draws one person with a rim around them.
func person(c *canvas, x, y int, l theme.Look, p pose, rim rgb) {
	// Drawn on their own first: the rim follows the finished outline.
	const pad = 2
	own := &canvas{w: personW + 2*pad, h: personH + 2*pad}
	own.px = make([]rgb, own.w*own.h)
	figure(own, pad, pad, l, p)
	empty := rgb{}
	for j := range own.h {
		for i := range own.w {
			v := own.at(i, j)
			if v == empty {
				if j >= personH+pad || (own.at(i-1, j) == empty && own.at(i+1, j) == empty && own.at(i, j-1) == empty && own.at(i, j+1) == empty) {
					continue
				}
				v = theme.Mix(c.at(x+i-pad, y+j-pad), rim, 0.4)
			}
			c.set(x+i-pad, y+j-pad, v)
		}
	}
}

func figure(c *canvas, x, y int, l theme.Look, p pose) {
	ink := theme.RGB{R: 0x24, G: 0x1c, B: 0x2c}
	pal := map[byte]rgb{
		'H': l.Hair, 'h': l.HairLight, 'S': l.Skin, 's': l.SkinShade, 'E': ink, 'M': theme.Mix(l.SkinShade, ink, 0.35),
		'C': l.Shirt, 'c': l.ShirtDark, 'K': l.Cape, 'k': l.CapeDark,
		'P': theme.RGB{R: 0x34, G: 0x3a, B: 0x58}, 'B': theme.RGB{R: 0x1c, G: 0x1a, B: 0x28},
		'X': theme.Mix(ink, l.Shirt, 0.15), 'x': theme.Mix(l.Shirt, ink, 0.45),
	}
	if l.Extra == 3 {
		pal['X'] = theme.Mix(l.Cape, theme.RGB{R: 255, G: 255, B: 255}, 0.35)
	}
	leg := p.step / 2 % 4 // two motion frames per stride
	bob := 0
	if p.walking && leg%2 == 1 {
		bob = 1
	}
	swing := 0
	if p.walking {
		swing = 1
		if p.dx < 0 {
			swing = 2
		}
	}
	c.sprite(x, y+9-bob, cape[swing], pal)
	c.sprite(x, y+14, legs[leg], pal)
	body := torso
	if p.hand {
		body = torsoHand
		if p.wave {
			body = torsoWave
		}
	}
	c.sprite(x, y+9-bob, body, pal)
	if p.nod {
		bob--
	}
	h := head
	if p.blink {
		h = headBlink
	}
	c.sprite(x, y-bob, h, pal)
	if l.Extra == 1 || l.Extra == 3 || l.Extra == 4 {
		c.sprite(x, y-bob, extras[l.Extra], pal)
	}
	c.sprite(x, y-bob, hair[l.Style], pal)
	if l.Extra == 2 {
		c.sprite(x, y-bob, extras[2], pal)
	}
}
