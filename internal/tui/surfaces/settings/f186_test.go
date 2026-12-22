package settings

import "testing"

// F-186: an open dialog names its own keys; the section's are withheld.
func TestDialogWithholdsHints(t *testing.T) {
	m := newHintSurface(t)
	if _, h := m.Hints(); len(h) == 0 {
		t.Fatal("no hints without a dialog")
	}
	m.form.open = true
	if _, h := m.Hints(); len(h) != 0 {
		t.Fatalf("hints under a dialog: %v", h)
	}
}

func newHintSurface(t *testing.T) *Model {
	t.Helper()
	m, _ := newSurface(t)
	return m
}
