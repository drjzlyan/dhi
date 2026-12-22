package kit

import (
	"strings"
	"testing"

	"github.com/drjzlyan/dhi/internal/ansi"
	"github.com/drjzlyan/dhi/internal/tui/theme"
)

// F-188: the cursor lives in a fixed gutter, so no author moves; without
// Nav there is neither a gutter nor a marker.
func TestTranscriptCursorGutter(t *testing.T) {
	theme.SwapForTest(t, theme.Dark())
	tr := &Transcript{Width: 60, Nav: true, Rows: []TrnRow{{Author: "scout", Text: "one"}, {Author: "scout", Text: "two"}}}
	for at := -1; at < 2; at++ {
		tr.CursorAt = at
		for i, l := range tr.View() {
			l = ansi.Strip(l)
			if ansi.Width(l[:strings.Index(l, "scout")]) != 2 {
				t.Errorf("cursor %d row %d: author moved: %q", at, i, l)
			}
			if strings.Contains(l, theme.GlyphCursor) != (i == at) {
				t.Errorf("cursor %d row %d: marker wrong: %q", at, i, l)
			}
		}
	}
	tr.Nav, tr.CursorAt = false, 0
	if l := ansi.Strip(tr.View()[0]); !strings.HasPrefix(l, "scout") {
		t.Errorf("a read-only transcript marked its first row: %q", l)
	}
}

// F-188: the last two action hints outlast a droppable segment.
func TestStatusLineKeepsAnActionBeforeSetup(t *testing.T) {
	theme.SwapForTest(t, theme.Dark())
	sl := DefaultStatusLine("Workspace")
	sl.Left = append(sl.Left, StatusSegment{Text: " ◆ 1 waiting "}, StatusSegment{Text: " setup 5/8 ", Drop: 1, Key: "setup"})
	sl.Hints = []string{"enter open", "a assign", "T take it"}
	sl.Width = 72
	if v := ansi.Strip(sl.View()); !strings.Contains(v, "open") || strings.Contains(v, "setup") {
		t.Fatalf("72 cols: %q", v)
	}
}

// F-188: an outcome too long for the row is clipped, never dropped.
func TestStatusLineClipsALongFlash(t *testing.T) {
	theme.SwapForTest(t, theme.Dark())
	sl := DefaultStatusLine("Workspace")
	sl.Left = append(sl.Left, StatusSegment{Text: " setup 5/8 ", Drop: 1})
	sl.Flash = "✗ handed over, but your agents can't start: no coding agent is chosen for atlas"
	sl.Width = 72
	v := sl.View()
	if p := ansi.Strip(v); !strings.Contains(p, "✗ handed over, but your agents can't start") || !strings.Contains(p, "…") {
		t.Fatalf("72 cols: %q", p)
	}
	if ansi.Width(v) != 72 {
		t.Fatalf("width %d", ansi.Width(v))
	}
}
