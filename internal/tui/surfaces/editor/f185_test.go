package editor

import (
	"fmt"
	"strings"
	"testing"

	"github.com/drjzlyan/dhi/internal/agentkit/crew"
	"github.com/drjzlyan/dhi/internal/ansi"
	"github.com/drjzlyan/dhi/internal/search"
)

// F-185: a crew that cannot start names its reason and opens the step
// that fixes it, never "pick a team".
func TestCtrlAWithACrewThatCannotStart(t *testing.T) {
	m, spy := newStartEditor(t)
	m.crew = crew.Problem{Why: "no coding agent is chosen for atlas", Fix: "cli"}
	m.HandleKey("ctrl+a")
	if strings.Join(spy.ran, ",") != "cli" {
		t.Fatalf("ran = %v, want the coding-agent step", spy.ran)
	}
	tt, ok := m.TakeToast()
	if !ok || !strings.Contains(tt.Title, "can't start") || !strings.Contains(tt.Detail, "atlas") {
		t.Fatalf("toast = %+v", tt)
	}
	if got := m.noAgents(); !strings.Contains(got, "atlas") || strings.Contains(got, "no agents yet") {
		t.Fatalf("noAgents = %q", got)
	}
}

// F-186: a card owns the keys, so the view's hints and the shell's digits
// stay out of its way.
func TestCardsWithholdHintsAndCaptureKeys(t *testing.T) {
	m := newEditor(t)
	if _, h := m.Hints(); len(h) == 0 || m.CapturesInput() {
		t.Fatalf("baseline: hints %v captures %v", h, m.CapturesInput())
	}
	m.trustCard = &trustAsk{dir: "/x"}
	if _, h := m.Hints(); len(h) != 0 {
		t.Fatalf("hints under the trust card: %v", h)
	}
	if !m.CapturesInput() {
		t.Fatal("the shell would take digits typed at the card")
	}
	m.HandleKey("n")
	if _, h := m.Hints(); len(h) == 0 {
		t.Fatal("hints did not return with the card closed")
	}
}

func newLiveSearch(t *testing.T, n int) (*Model, *scriptedSearcher) {
	t.Helper()
	m := newEditor(t)
	ss := &scriptedSearcher{}
	for i := 0; i < n; i++ {
		ss.hits = append(ss.hits, search.Hit{Path: vpathAbs(t, m.ws, "alpha/src/main.go"), Line: i + 1, Text: "needle"})
	}
	m.searcher = ss
	m.HandleKey("s")
	return m, ss
}

// F-187: typing searches once it pauses; a tick another key overtook, one
// after esc, and a single character start nothing.
func TestSearchRunsAsYouType(t *testing.T) {
	m, ss := newLiveSearch(t, 2)
	m.HandleKey("n")
	m.onSearchTick(m.searchSeq)
	if ss.lastCtx != nil && m.searching {
		t.Fatal("one character started a search")
	}
	m.HandleKey("e")
	stale := m.searchSeq
	m.HandleKey("e")
	m.onSearchTick(stale)
	if m.searching {
		t.Fatal("an overtaken tick started a search")
	}
	m.onSearchTick(m.searchSeq)
	if !m.searching || m.mode != modeSearchQuery || m.lastQueryText != "nee" {
		t.Fatalf("searching=%v mode=%v q=%q", m.searching, m.mode, m.lastQueryText)
	}
	for _, h := range ss.hits {
		m.Update(hitMsg{h, m.searchGen})
	}
	m.Update(searchDoneMsg{m.searchGen})
	v := plainView(m)
	if !strings.Contains(v, "alpha/src/main.go:1") || !strings.Contains(v, "2 hits") || !strings.Contains(v, "files") {
		t.Fatalf("results must show over the editor:\n%s", v)
	}
	gen := m.searchGen
	m.HandleKey("enter")
	if m.mode != modeResults || m.searchGen != gen || len(m.hits) != 2 {
		t.Fatalf("enter must keep the finished search: mode=%v gen %d→%d hits=%d", m.mode, gen, m.searchGen, len(m.hits))
	}

	m.HandleKey("esc")
	m.HandleKey("s")
	m.HandleKey("n")
	m.HandleKey("e")
	seq := m.searchSeq
	m.HandleKey("esc")
	m.onSearchTick(seq)
	if m.searching || m.mode != modeNav {
		t.Fatal("a tick after esc started a search")
	}
}

// F-187: a cancelled search's late hit and end never touch the new one.
func TestLateHitsOfACancelledSearchAreDropped(t *testing.T) {
	m, ss := newLiveSearch(t, 1)
	feed(m, "n", "e")
	m.onSearchTick(m.searchSeq)
	old := m.searchGen
	m.HandleKey("e")
	m.Update(hitMsg{ss.hits[0], old})
	if len(m.hits) != 0 {
		t.Fatal("a late hit landed while waiting for the next search")
	}
	m.onSearchTick(m.searchSeq)
	m.Update(hitMsg{ss.hits[0], old})
	m.Update(searchDoneMsg{old})
	if len(m.hits) != 0 || !m.searching {
		t.Fatalf("old messages reached the new search: hits=%d searching=%v", len(m.hits), m.searching)
	}
}

// F-187: the live search is capped and says so; enter reads everything.
func TestLiveSearchCap(t *testing.T) {
	m, ss := newLiveSearch(t, 1)
	feed(m, "n", "e")
	m.onSearchTick(m.searchSeq)
	for i := 0; i < liveSearchCap+5; i++ {
		m.Update(hitMsg{ss.hits[0], m.searchGen})
	}
	if len(m.hits) != liveSearchCap || m.searching {
		t.Fatalf("hits=%d searching=%v", len(m.hits), m.searching)
	}
	if v := plainView(m); !strings.Contains(v, fmt.Sprintf("first %d hits", liveSearchCap)) {
		t.Fatalf("the cap is not named:\n%s", v)
	}
	gen := m.searchGen
	m.HandleKey("enter")
	if m.searchGen == gen || m.mode != modeResults || m.liveSearch {
		t.Fatal("enter on a capped search must search again, uncapped")
	}
}

// F-187: long lines are clipped, at every size, and the editor shows
// around the box from 80 columns.
func TestSearchBoxFitsWithLongLines(t *testing.T) {
	for _, sz := range [][2]int{{40, 12}, {72, 24}, {80, 24}, {150, 42}} {
		m, ss := newLiveSearch(t, 1)
		m.Resize(sz[0], sz[1])
		feed(m, "n", "e")
		m.onSearchTick(m.searchSeq)
		h := ss.hits[0]
		h.Text = "\t" + strings.Repeat("needle界", 5000)
		m.Update(hitMsg{h, m.searchGen})
		for _, mode := range []mode{modeSearchQuery, modeFind} {
			m.mode = mode
			lines := strings.Split(m.View(), "\n")
			if len(lines) != sz[1] {
				t.Errorf("%v mode %v: %d rows", sz, mode, len(lines))
			}
			for i, l := range lines {
				if w := ansi.Width(l); w > sz[0] {
					t.Errorf("%v mode %v row %d: %d cells", sz, mode, i, w)
					break
				}
			}
			if sz[0] >= 72 && !strings.Contains(ansi.Strip(m.View()), "files") {
				t.Errorf("%v mode %v hides the editor", sz, mode)
			}
		}
	}
}
