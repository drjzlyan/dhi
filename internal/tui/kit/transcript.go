package kit

import (
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/mattn/go-runewidth"

	"github.com/drjzlyan/dhi/internal/ansi"
	"github.com/drjzlyan/dhi/internal/tui/theme"
)

// TrnAuthor identifies who authored a transcript row. Human rows
// render in plain text, agent rows on the brand accent, system rows
// muted (F-026 P1e).
type TrnAuthor int

const (
	TrnHuman TrnAuthor = iota
	TrnAgent
	TrnSystem
	// TrnAlert is a runtime event the human must act on (F-072): the
	// body reads in the warning colour.
	TrnAlert
)

// TrnRow is one transcript row. At drives the HH:MM stamp and the day
// divider (rows carry their own times — never the wall clock — so
// renders stay deterministic); Sep renders a separator banner above
// the row ("new messages"); Markdown routes the text through the
// injected Markdown seam (nil = raw text, never silent).
type TrnRow struct {
	Author   string
	Kind     TrnAuthor
	Text     string
	Thread   bool // threaded reply: ↳ prefix
	Markdown bool
	At       time.Time
	Sep      string
	// Suffix is styled metadata (an edit note, reactions, a pin) placed
	// after the body's last line, or on its own line when it won't fit —
	// kept out of Text so markdown never parses it.
	Suffix string
}

// Transcript renders channel/thread transcripts for every surface
// (workspace CHANNELS, editor chat, ideator CHAT, reviewer threads):
// day dividers, author-styled prefixes, timestamps, thread tags, and
// word-wrapped text at a shared text column. Pure render — scroll and
// cursors stay with the surface via Scroller.
type Transcript struct {
	Rows     []TrnRow
	Width    int
	Nav      bool                                    // rows are navigable: a fixed two-cell gutter holds the marker (F-188)
	CursorAt int                                     // with Nav: the TrnRow index carrying the marker; -1 = none
	Skip     int                                     // lines scrolled into the cursor row when it is taller than Tail
	Tail     int                                     // visible lines; 0 = all; the window follows CursorAt
	Markdown func(markdown string, width int) string // injected seam

	over int
}

// authorW is the padded author-label width across the row set —
// thread tags ("↳ ") included, so thread rows keep the same column.
func (t *Transcript) authorW() int {
	w := 0
	for _, r := range t.Rows {
		label := r.Author
		if r.Thread {
			label = "↳ " + label
		}
		if n := runeWidth(label); n > w {
			w = n
		}
	}
	return clamp(w, 3, 40)
}

// textCol is the first text column: author + stamp + slack, budgeted
// so the cursor marker eats the slack — author labels never clip.
func (t *Transcript) textCol() int {
	col := t.authorW() + 8
	if t.Width > 0 && col > t.Width-8 {
		col = clamp(t.Width-8, 6, t.Width)
	}
	return col
}

// Over is how many lines of the cursor row did not fit in Tail at the last
// View: how far Skip can go.
func (t *Transcript) Over() int { return t.over }

// View renders the wrapped transcript lines. Empty row sets return nil
// so surfaces keep their own empty states.
func (t *Transcript) View() []string {
	if len(t.Rows) == 0 {
		return nil
	}
	col := t.textCol()
	textW := clamp(t.Width-col-2, 4, t.Width)
	var out []string
	firstLineOf := make([]int, len(t.Rows))
	t.over = 0
	prevDay := ""
	for ri, r := range t.Rows {
		marker := ""
		if t.Nav {
			marker = "  " // reserved, so the author never moves with the cursor
			if ri == t.CursorAt {
				marker = theme.AccentText().Render(theme.GlyphCursor) + " "
			}
		}
		if !r.At.IsZero() {
			day := r.At.Format("Mon Jan 2")
			if day != prevDay {
				out = append(out, dividerLine(day, t.Width, theme.TextMuted()))
				prevDay = day
			}
		}
		if r.Sep != "" {
			out = append(out, dividerLine(r.Sep, t.Width, theme.WarningText()))
		}
		author := r.Author
		if r.Thread {
			author = "↳ " + author
		}
		stamp := ""
		if !r.At.IsZero() {
			stamp = r.At.Format("15:04")
		}
		// The label clips into the fixed prefix budget (thread tags
		// included) so every row's text starts at the same column; the
		// gutter comes out of the label budget.
		labelW := col - 6
		if marker != "" {
			labelW = col - 8
		}
		label := ClipEllipsis(author, clamp(labelW, 1, col-6))
		prefix := marker + authorStyle(r).Render(padTo(label, labelW)) +
			theme.TextMuted().Render(" "+stamp)
		indent := strings.Repeat(" ", col+2)
		firstLineOf[ri] = len(out)
		for i, tl := range t.textLines(r, textW) {
			if i == 0 {
				out = append(out, prefix+"  "+tl)
				continue
			}
			out = append(out, indent+tl)
		}
	}

	// Tail window: chats show the latest (F-026 P3). The window follows
	// the cursor row's first line so `k`-nav into older messages keeps
	// its target visible — a cursor can never vanish into the clipped
	// block invisibly.
	if t.Tail > 0 && t.Nav && t.CursorAt >= 0 && t.CursorAt < len(firstLineOf) {
		end := len(out)
		if t.CursorAt+1 < len(firstLineOf) {
			end = firstLineOf[t.CursorAt+1]
		}
		t.over = max(end-firstLineOf[t.CursorAt]-t.Tail, 0)
	}
	if t.Tail > 0 && t.Tail < len(out) {
		from := clamp(len(out)-t.Tail, 0, len(out)-1)
		if t.Nav && t.CursorAt >= 0 && t.CursorAt < len(firstLineOf) {
			cur := clamp(firstLineOf[t.CursorAt], 0, len(out)-1)
			if cur < from {
				from = cur
			}
			if over := t.Over(); over > 0 {
				from = clamp(cur+min(t.Skip, over), 0, len(out)-1)
			}
			if cur >= from+t.Tail {
				from = cur - t.Tail + 1
			}
		}
		to := clamp(from+t.Tail, 0, len(out))
		out = out[from:to]
	}
	return out
}

// textLines renders one row's text: markdown through the seam (block
// content keeps its line structure), word-wrapped prose otherwise.
func (t *Transcript) textLines(r TrnRow, textW int) []string {
	out, rendered := t.bodyLines(r, textW)
	if r.Suffix == "" {
		return out
	}
	// Prose takes the suffix on its last line when it fits; rendered
	// markdown (which may end in a code block) gets it on its own line.
	last := strings.TrimRight(ansi.Strip(out[len(out)-1]), " ")
	if !rendered && runeWidth(last)+1+runeWidth(r.Suffix) <= textW {
		out[len(out)-1] = padTo(clip(out[len(out)-1], runeWidth(last))+" "+r.Suffix, textW)
		return out
	}
	return append(out, padTo(r.Suffix, textW))
}

// bodyLines renders the text; rendered reports the markdown path.
func (t *Transcript) bodyLines(r TrnRow, textW int) (lines []string, rendered bool) {
	text := r.Text
	if r.Markdown && t.Markdown != nil {
		// The seam returns lines already styled and wrapped to textW;
		// "" means plain prose, wrapped below.
		if md := t.Markdown(text, textW); md != "" {
			var out []string
			for _, l := range strings.Split(md, "\n") {
				out = append(out, padTo(clip(l, textW), textW))
			}
			return out, true
		}
	}
	// Bodies read in the primary text color; who spoke is carried by the
	// author label's color (F-055) — an all-accent transcript is hard to
	// read and leaves the accent meaning nothing.
	st := theme.TextStyle()
	switch r.Kind {
	case TrnSystem:
		st = theme.TextMuted()
	case TrnAlert:
		st = theme.WarningText()
	}
	if strings.TrimSpace(text) == "" {
		return []string{""}, false
	}
	var out []string
	for _, l := range strings.Split(strings.TrimRight(text, "\n"), "\n") {
		if strings.TrimSpace(strings.ReplaceAll(l, " ", "")) == "" {
			out = append(out, st.Render(strings.Repeat(" ", textW)))
			continue
		}
		for _, w := range WrapWords(l, textW) {
			if w == "" {
				continue
			}
			out = append(out, st.Render(padTo(w, textW)))
		}
	}
	return out, false
}

// WrapWords breaks text at spaces to fit width, hard-breaking tokens
// longer than width (the F-016 contract, one shared implementation).
func WrapWords(text string, width int) []string {
	width = clamp(width, 1, 4096)
	var out []string
	for _, para := range strings.Split(text, "\n") {
		words := strings.Fields(para)
		if len(words) == 0 {
			out = append(out, "")
			continue
		}
		line := ""
		for _, w := range words {
			if runeWidth(w) > width {
				if line != "" {
					out = append(out, line)
					line = ""
				}
				rs := []rune(w)
				tw := 0
				start := 0
				for i, r := range rs {
					rw := runewidth.RuneWidth(r)
					if tw+rw > width && i > start {
						out = append(out, string(rs[start:i]))
						start = i
						tw = 0
					}
					tw += rw
				}
				out = append(out, string(rs[start:]))
				continue
			}
			if line == "" {
				line = w
			} else if runeWidth(line)+1+runeWidth(w) <= width {
				line += " " + w
			} else {
				out = append(out, line)
				line = w
			}
		}
		if line != "" {
			out = append(out, line)
		}
	}
	return out
}

// authorStyle colors a transcript author label by who spoke: you in the
// brand accent, each agent in its own stable color (F-064 — a floor of
// four agents reads as four voices, not one violet wall), system lines
// muted.
func authorStyle(r TrnRow) lipgloss.Style {
	switch r.Kind {
	case TrnHuman:
		return theme.AccentText()
	case TrnAgent:
		return lipgloss.NewStyle().Foreground(theme.AuthorColor(r.Author)).Bold(true)
	case TrnAlert:
		return theme.WarningText().Bold(true)
	}
	return theme.TextMuted()
}

// dividerLine is a full-width rule with a label ("── Fri Oct 9 ─────"):
// a quiet separator on the transcript's own background, not a band.
func dividerLine(label string, w int, labelSt lipgloss.Style) string {
	lead := "── "
	rest := w - runeWidth(lead) - runeWidth(label) - 1
	if rest < 0 {
		return labelSt.Render(ClipEllipsis(label, w))
	}
	return theme.RuleText().Render(lead) + labelSt.Render(label) + " " +
		theme.RuleText().Render(strings.Repeat("─", rest))
}
