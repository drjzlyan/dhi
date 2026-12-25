package autopilot

import (
	"context"
	"strings"
	"testing"

	"github.com/drjzlyan/dhi/internal/agentkit/bus"
)

func TestInitiativeHandsChoresToFittingRolesReadOnly(t *testing.T) {
	s := withStore(t, nil)
	if err := s.SetInitiative(true, nil); err == nil {
		t.Error("turned on with nobody there")
	}
	team := []Member{{"bo", "backend"}, {"mira", "lead"}, {"tess", "tester"}}
	if s.Initiative() || s.SetInitiative(true, team) != nil || !s.Initiative() {
		t.Fatal("did not turn on")
	}
	again, err := Open(s.ws) // what counts is what the next launch reads
	if err != nil || len(again.Warnings()) != 0 {
		t.Fatal(err, again.Warnings())
	}
	want := map[string]string{"own-check": "tess ask", "own-plan": "mira plan", "own-review": "tess review"}
	for _, c := range again.List() {
		if got := c.Agent + " " + c.Mode; got != want[c.Slug] || c.Tests != (c.Slug == "own-check") {
			t.Errorf("%s: %s tests=%v", c.Slug, got, c.Tests)
		}
	}
	if s.SetInitiative(false, nil) != nil || s.Initiative() || len(s.List()) != 3 {
		t.Error("off must pause the cards, not remove them")
	}
	if s.SetInitiative(true, []Member{{"zed", ""}}) != nil || s.List()[0].Agent != "zed" {
		t.Error("a changed team must get the chores")
	}
}

type writer struct{ handled int }

func (w *writer) Handle(context.Context, bus.Message) { w.handled++ }

type reader struct {
	writer
	got string
}

func (r *reader) InitiativeTurn(_ context.Context, agent string, _ bus.Message, mode, _ string, tests bool) error {
	r.got = agent + " " + mode
	return nil
}

func TestAReadOnlyCardNeverStartsATurnThatWrites(t *testing.T) {
	c := Card{Slug: "own-check", Agent: "tess", Mode: "ask"}
	w, r := &writer{}, &reader{}
	if c.CanStart(w) == nil {
		t.Error("accepted a runtime without read-only turns")
	}
	c.Start(context.Background(), w, bus.Message{})
	c.Start(context.Background(), r, bus.Message{})
	if w.handled+r.handled != 0 || r.got != "tess ask" {
		t.Errorf("handled %d/%d, read-only %q", w.handled, r.handled, r.got)
	}
}

func TestCardModeIsStrict(t *testing.T) {
	f := file{Schema: SchemaVersion, Name: "n", Agent: "a", Prompt: "p"}
	for _, c := range []struct {
		mode  string
		tests bool
		bad   string
	}{{"", false, ""}, {"plan", true, ""}, {"write", false, "mode"}, {"", true, "tests needs"}} {
		f.Mode, f.Tests = c.mode, c.tests
		err := validate("x", f, Card{})
		if (err == nil) != (c.bad == "") || err != nil && !strings.Contains(err.Error(), c.bad) {
			t.Errorf("%q/%v: %v", c.mode, c.tests, err)
		}
	}
}
