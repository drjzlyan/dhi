package theme

import (
	"hash/fnv"
	"image/color"
)

// RGB is one opaque pixel of the office scene (F-208).
type RGB struct{ R, G, B uint8 }

// RGBA implements color.Color.
func (c RGB) RGBA() (r, g, b, a uint32) {
	return color.RGBA{c.R, c.G, c.B, 255}.RGBA()
}

func pixel(v uint32) RGB { return RGB{uint8(v >> 16), uint8(v >> 8), uint8(v)} }

// Mix blends a towards b by t (0..1).
func Mix(a, b RGB, t float64) RGB {
	f := func(x, y uint8) uint8 { return uint8(float64(x) + (float64(y)-float64(x))*t) }
	return RGB{f(a.R, b.R), f(a.G, b.G), f(a.B, b.B)}
}

// ToRGB converts a theme token to a pixel.
func ToRGB(c color.Color) RGB {
	if c == nil {
		return RGB{}
	}
	r, g, b, _ := c.RGBA()
	return RGB{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8)}
}

// OfficePalette colours the office scene. The room follows the theme; the
// people keep their own colours in every theme.
type OfficePalette struct {
	Floor, FloorAlt, Seam, Rug, RugEdge       RGB
	Rim                                       RGB // a person's outline, so dark hair never melts into the room
	Wall, WallTop, Skirting, Shadow           RGB
	Desk, DeskTop, DeskEdge, Metal, MetalDark RGB
	Screen, ScreenDim, Frame, Glass           RGB
	Leaf, LeafDark, Pot, Paper                RGB
	Night                                     bool // the room is dark: screens glow
}

// Office is the scene palette for the current theme.
func Office() OfficePalette {
	bg := ToRGB(Current.Bg)
	light := int(bg.R)+int(bg.G)+int(bg.B) > 384
	p := OfficePalette{
		Floor: pixel(0x5b4a63), FloorAlt: pixel(0x604f69), Seam: pixel(0x524259), Rug: pixel(0x3f4a78), RugEdge: pixel(0x5f6fae),
		Wall: pixel(0x33335a), WallTop: pixel(0x4a4a7c), Skirting: pixel(0x201f38), Shadow: pixel(0x352a3a), Rim: pixel(0x8d7b98),
		Desk: pixel(0x8a5a3c), DeskTop: pixel(0xb97d52), DeskEdge: pixel(0x64402b), Metal: pixel(0x8b90a8), MetalDark: pixel(0x4b4f68),
		Screen: pixel(0x101426), ScreenDim: pixel(0x1b2036), Frame: pixel(0x0b0d18), Glass: pixel(0x5b7aa8),
		Leaf: pixel(0x5fb56a), LeafDark: pixel(0x3c8250), Pot: pixel(0xc46a4a), Paper: pixel(0xf2ead8), Night: true,
	}
	if light {
		p.Floor, p.FloorAlt, p.Seam = pixel(0xe2cfb4), pixel(0xe8d7be), pixel(0xd2bc9d)
		p.Rug, p.RugEdge = pixel(0xb9cfe0), pixel(0x8fb0c9)
		p.Wall, p.WallTop, p.Skirting, p.Shadow = pixel(0xf3ede2), pixel(0xfbf7ef), pixel(0xc9b9a2), pixel(0xc9b394)
		p.Rim, p.Night = pixel(0x8a7457), false
	}
	return p
}

// Look is how one agent appears. It comes from the agent's id, so the same
// person looks the same everywhere and after every restart.
type Look struct {
	Skin, SkinShade  RGB
	Hair, HairLight  RGB
	Shirt, ShirtDark RGB
	Cape, CapeDark   RGB
	Style            int // hair style, 0..OfficeHairStyles-1
	Extra            int // 0 none, 1 glasses, 2 headphones, 3 visor, 4 beard
}

// OfficeHairStyles is how many hair styles the scene can draw.
const OfficeHairStyles = 7

var (
	officeSkins  = []uint32{0xffd9b8, 0xf2bf94, 0xe0a070, 0xc07f50, 0x935a36, 0x6b3f28}
	officeHairs  = []uint32{0x2a2130, 0x5b3423, 0xe0ab45, 0xc4472f, 0x5a6fd6, 0xe06aa8, 0xc9ccd8, 0x2f9c8c}
	officeShirts = []uint32{0xf2a33a, 0x4fb3d9, 0xe4607a, 0x6fc27a, 0xa983e8, 0xf0d35a, 0x46c2a8, 0xf08a5a, 0x7f9cf5, 0xd98ac8}
)

// lookSalt is chosen so the names DHI hands out first look least alike.
const lookSalt = "6543"

// LookFor is the appearance of the agent with this id.
func LookFor(id string) Look {
	h := fnv.New64a()
	_, _ = h.Write([]byte(lookSalt + id))
	v := h.Sum64()
	v ^= v >> 29 // spread short ids over all the choices below
	v *= 0xbf58476d1ce4e5b9
	v ^= v >> 32
	pick := func(n int) int { i := int(v % uint64(n)); v /= uint64(n); return i }
	black := RGB{}
	skin, hair := pixel(officeSkins[pick(len(officeSkins))]), pixel(officeHairs[pick(len(officeHairs))])
	si := pick(len(officeShirts))
	shirt := pixel(officeShirts[si])
	cape := pixel(officeShirts[(si+3+pick(4))%len(officeShirts)])
	return Look{
		Skin: skin, SkinShade: Mix(skin, pixel(0x7a2f2a), 0.28),
		Hair: hair, HairLight: Mix(hair, pixel(0xffffff), 0.22),
		Shirt: shirt, ShirtDark: Mix(shirt, black, 0.28),
		Cape: cape, CapeDark: Mix(cape, black, 0.35),
		Style: pick(OfficeHairStyles), Extra: pick(5),
	}
}

// ContrastRatio is the WCAG contrast between two pixels.
func ContrastRatio(a, b RGB) float64 { return ratio(a, b) }

// OfficeSky is the view from the window at an hour of the day.
func OfficeSky(hour int) (top, bottom RGB, night bool) {
	switch {
	case hour < 5 || hour >= 21:
		return pixel(0x0d1030), pixel(0x272a5a), true
	case hour < 8:
		return pixel(0x5a5fa8), pixel(0xf6b38a), false
	case hour < 17:
		return pixel(0x5fb0ea), pixel(0xc4e6fa), false
	default:
		return pixel(0x4a3f86), pixel(0xf58a5c), false
	}
}
