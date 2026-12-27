package workspace

import "testing"

// [ and ] switch sections, except where they are text: `a[0]` typed into
// a message used to jump to CREW, lose the 0 there and jump back.
func TestBracketsAreTextWhileTyping(t *testing.T) {
	m, _, _ := newSurfaceWithBus(t)
	typeIn := func(where string, sec sectionID, open func(), got func() string) {
		t.Helper()
		m.sec = sec
		open()
		if !m.CapturesInput() {
			t.Fatalf("%s does not say it takes text", where)
		}
		for _, k := range []string{"a", "[", "0", "]", "b"} {
			m.HandleKey(k)
		}
		if g := got(); g != "a[0]b" || m.sec != sec {
			t.Errorf("%s: typed a[0]b, got %q (section %d → %d)", where, g, sec, m.sec)
		}
	}
	typeIn("composer", secChannels, func() { m.HandleKey("i") }, func() string { return m.pane.input.Value })
	m.HandleKey("esc")
	typeIn("board filter", secBoard, func() { m.HandleKey("/") }, func() string { return m.boardFilter })
	m.HandleKey("esc")
	typeIn("trace search", secBoard, func() { m.trace = &tracePane{searching: true} }, func() string { return m.trace.query })

	m.trace = &tracePane{}
	m.HandleKey("]")
	if m.trace != nil || m.sec != secChannels {
		t.Errorf("outside a field ] still switches: section %d", m.sec)
	}
}
