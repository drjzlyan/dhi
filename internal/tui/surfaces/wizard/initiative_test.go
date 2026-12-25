package wizard

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/drjzlyan/dhi/internal/setup"
)

func TestInitiativeStep(t *testing.T) {
	f := newFixture(t, true)
	var set []bool
	fail := errors.New("disk full")
	f.env.SetInitiative = func(on bool) error { set = append(set, on); return fail }
	f.env.Initiative = func() bool { return false }
	f.env.RosterCount = func() int { return 0 }
	if (&initiativeStep{env: f.env}).Applies() {
		t.Error("asked with nobody on the team")
	}
	f.env.RosterCount = func() int { return 3 }
	open := func() *Model {
		m := Single(f.env, "v", setup.State{}, "initiative", nil)
		m.Resize(100, 34)
		run(m, m.Init())
		return m
	}
	m := open()
	if v := plain(m); !strings.Contains(v, ownLook) || !strings.Contains(v, "Never without your yes") || !strings.Contains(v, "three short runs a day") {
		t.Fatalf("the step does not say what it means:\n%s", v)
	}
	if key(m, "enter"); !strings.Contains(plain(m), "disk full") || m.relaunch {
		t.Error("a failure closed the step")
	}
	fail = nil
	if key(m, "enter"); !m.relaunch || !set[len(set)-1] {
		t.Errorf("set %v, relaunch %v", set, m.relaunch)
	}
	f.env.Changed = false
	n := len(set)
	st := setup.State{}
	st.Mark("initiative", time.Now())
	m = Single(f.env, "v", st, "initiative", nil) // answered "wait for me" before
	m.Resize(100, 34)
	run(m, m.Init())
	if key(m, "enter"); len(set) != n || m.relaunch {
		t.Error("choosing what is already so wrote or relaunched")
	}
}
