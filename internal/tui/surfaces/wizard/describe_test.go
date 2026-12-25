package wizard

import (
	"context"
	"errors"
	"strings"
	"testing"

	"charm.land/bubbletea/v2"

	"github.com/drjzlyan/dhi/internal/agentkit/brief"
	"github.com/drjzlyan/dhi/internal/agentkit/library"
	"github.com/drjzlyan/dhi/internal/agentkit/starter"
	"github.com/drjzlyan/dhi/internal/agentkit/teamgen"
	"github.com/drjzlyan/dhi/internal/setup"
)

type draftFixture struct {
	*teamFixture
	reqs  []teamgen.Request
	eng   []string
	hired []teamgen.Draft
	err   error
	hire  error
}

func newDraftFixture(t *testing.T) *draftFixture {
	f := &draftFixture{teamFixture: newTeamFixture(t)}
	f.env.DraftTeam = func(ctx context.Context, engine string, r teamgen.Request) (teamgen.Draft, error) {
		f.reqs, f.eng = append(f.reqs, r), append(f.eng, engine)
		if f.err != nil {
			return teamgen.Draft{}, f.err
		}
		return teamgen.Draft{Team: "billing", Lead: "Mira", Summary: "Small and careful.", Members: []teamgen.Member{
			{Name: "Mira", Role: "lead", Persona: "mentor", Focus: "Plans the billing API.", Why: "a plan first"},
			{Name: "Bo", Role: "backend", Persona: "pragmatic", Skills: []string{"docs"}, Focus: "Owns invoices."},
		}}, nil
	}
	f.env.HireTeam = func(d teamgen.Draft) ([]starter.Result, error) {
		if f.hire != nil {
			return nil, f.hire
		}
		f.hired = append(f.hired, d)
		return []starter.Result{{Team: d.Team, Created: []string{"mira", "bo"}, TeamCreated: true}}, nil
	}
	return f
}

// submit presses enter without running what it queued, and returns that.
func submit(t *testing.T, m *Model) tea.Cmd {
	t.Helper()
	m.HandleKey("enter")
	c := m.TakeCmd()
	if c == nil {
		t.Fatalf("no draft was started:\n%s", plain(m))
	}
	return c
}

// toDescribe opens the flow with the CLIs detected.
func (f *draftFixture) toDescribe(t *testing.T) *Model {
	t.Helper()
	m := f.toTeam(t)
	s := m.cur().(*teamStep)
	if c := s.Enter(); c != nil {
		s.Update(c())
	}
	key(m, "enter")
	if !s.draft.open {
		t.Fatalf("describe did not open:\n%s", plain(m))
	}
	return m
}

func TestDescribeDraftsReviewsAndHires(t *testing.T) {
	f := newDraftFixture(t)
	m := f.toDescribe(t)
	key(m, "enter")
	if len(f.reqs) != 0 || !strings.Contains(plain(m), "say what you are building first") {
		t.Fatalf("an empty description started a draft:\n%s", plain(m))
	}
	key(m, "paste:a billing API", "enter")
	got := plain(m)
	for _, want := range []string{"Meet billing", "Mira", "leads the team", "Plans the billing API.", "Owns invoices.", "why: a plan first"} {
		if !strings.Contains(got, want) {
			t.Errorf("review misses %q:\n%s", want, got)
		}
	}
	if f.reqs[0].Description != "a billing API" || f.eng[0] != "cli:claude" || len(f.hired) != 0 {
		t.Fatalf("req %+v on %v, hired %d", f.reqs, f.eng, len(f.hired))
	}
	// Ask for a change: the draft and the words go back.
	key(m, "c", "paste:add security", "enter")
	if r := f.reqs[1]; r.Change != "add security" || r.Prev == nil || r.Prev.Team != "billing" {
		t.Errorf("change request = %+v", r)
	}
	key(m, "x") // drop the lead
	key(m, "enter")
	if len(f.hired) != 1 || len(f.hired[0].Members) != 1 || f.hired[0].Lead != "" {
		t.Fatalf("hired = %+v", f.hired)
	}
	if len(f.applied)+len(f.composed) != 0 {
		t.Error("a ready-made team was created as well")
	}
}

func TestDescribeCancelAndFailureKeepTheWords(t *testing.T) {
	f := newDraftFixture(t)
	m := f.toDescribe(t)
	key(m, "paste:a billing API")
	late := submit(t, m)
	key(m, "esc")
	run(m, late)
	s := m.cur().(*teamStep)
	if s.draft.draft != nil || s.draft.running || s.draft.in.Value != "a billing API" {
		t.Fatalf("a cancelled draft arrived anyway:\n%s", plain(m))
	}
	f.err = errors.New("claude is not signed in")
	key(m, "enter")
	if !strings.Contains(plain(m), "claude is not signed in") {
		t.Errorf("the failure is not shown:\n%s", plain(m))
	}
	f.err, f.hire = nil, errors.New("disk full")
	key(m, "enter")
	key(m, "enter")
	if m.cur().ID() != "team" || !strings.Contains(plain(m), "disk full") || s.draft.draft == nil {
		t.Errorf("a failed hire lost the draft:\n%s", plain(m))
	}
}

func TestDescribeWithoutACLIStartsOnReadyMadeTeams(t *testing.T) {
	f := newDraftFixture(t)
	f.env.DetectCLIs = func() map[string]string { return map[string]string{} }
	m := f.toTeam(t)
	s := m.cur().(*teamStep)
	s.Update(s.Enter()())
	if s.isDescribe() {
		t.Errorf("describe is preselected with no CLI to write it:\n%s", plain(m))
	}
}

func TestLeavingTheStepCancelsTheDraft(t *testing.T) {
	for _, leave := range []string{"ctrl+b", "ctrl+x"} {
		f := newDraftFixture(t)
		var ctx context.Context
		f.env.DraftTeam = func(c context.Context, _ string, _ teamgen.Request) (teamgen.Draft, error) {
			ctx = c
			return teamgen.Draft{}, c.Err()
		}
		m := f.toDescribe(t)
		key(m, "paste:x")
		c := submit(t, m)
		key(m, leave)
		run(m, c)
		if ctx == nil || ctx.Err() == nil {
			t.Errorf("%s left the draft running", leave)
		}
	}
}

func TestDescribeWaitsForTheCLILookup(t *testing.T) {
	f := newDraftFixture(t)
	m := f.toTeam(t)
	s := m.cur().(*teamStep)
	lookup := s.Enter() // the answer has not arrived
	key(m, "enter", "paste:a billing API", "enter")
	if len(f.reqs) != 0 || !strings.Contains(plain(m), "finding your coding CLI") {
		t.Fatalf("did not wait for the lookup:\n%s", plain(m))
	}
	run(m, lookup)
	if len(f.reqs) != 1 || s.draft.draft == nil {
		t.Errorf("the draft did not start once the CLI was found:\n%s", plain(m))
	}
}

func TestDescribeReviewFoldsOnAShortTerminal(t *testing.T) {
	f := newDraftFixture(t)
	m := f.toDescribe(t)
	key(m, "paste:a billing API", "enter")
	s := m.cur().(*teamStep)
	s.SetRows(7)
	got := strings.Join(s.View(70, 0), "\n")
	if !strings.Contains(got, "Plans the billing API.") || strings.Contains(got, "Owns invoices.") || !strings.Contains(got, "Bo") {
		t.Errorf("folded review:\n%s", got)
	}
}

// withTools makes the draft propose Slack and Atlassian (F-209).
func withTools(t *testing.T) (*draftFixture, *intFixture) {
	f, i := newDraftFixture(t), newIntFixture(t)
	f.env.IntegrationRows, f.env.SetupIntegration = i.env.IntegrationRows, i.env.SetupIntegration
	draft := f.env.DraftTeam
	f.env.DraftTeam = func(ctx context.Context, e string, r teamgen.Request) (teamgen.Draft, error) {
		d, err := draft(ctx, e, r)
		d.Integrations = []teamgen.Integration{{Plugin: "slack", Name: "Slack", Why: "you post updates there"}, {Plugin: "atlassian", Name: "Atlassian"}}
		return d, err
	}
	return f, i
}

func TestTheDraftsToolsAreOfferedNext(t *testing.T) {
	f, i := withTools(t)
	m := f.toDescribe(t)
	key(m, "paste:a billing API, we use Slack and Jira", "enter")
	if v := plain(m); !strings.Contains(v, "Tools they could work in") || !strings.Contains(v, "you post updates there") {
		t.Fatalf("review does not show the tools:\n%s", v)
	}
	key(m, "enter")
	v := plain(m)
	if m.cur().ID() != "integrations" || len(i.calls) != 0 {
		t.Fatalf("on %s after hiring, installed %v", m.cur().ID(), i.calls)
	}
	if !strings.Contains(v, "suggested") || strings.Index(v, "Slack ") > strings.Index(v, "Zoom ") {
		t.Errorf("the suggested ones are not first:\n%s", v)
	}
	key(m, "a")
	if strings.Join(i.calls, ",") != "slack,atlassian" || i.who != whoRecommended {
		t.Errorf("installed %v for %q", i.calls, i.who)
	}
	key(m, "a")
	if len(i.calls) != 2 {
		t.Errorf("a second press installed again: %v", i.calls)
	}
}

func TestOneFailedToolDoesNotStopTheRest(t *testing.T) {
	f, i := withTools(t)
	setup := f.env.SetupIntegration
	f.env.SetupIntegration = func(ctx context.Context, plugin, who string) (string, error) {
		if plugin == "slack" {
			return "", errors.New("could not reach github.com")
		}
		return setup(ctx, plugin, who)
	}
	m := f.toDescribe(t)
	key(m, "paste:x", "enter", "enter", "a")
	if v := plain(m); !i.added["atlassian"] || !strings.Contains(v, "could not add Slack") || !strings.Contains(v, "Atlassian added") {
		t.Errorf("added %v:\n%s", i.added, v)
	}
}

func TestToolsCanBeTakenOut(t *testing.T) {
	f, _ := withTools(t)
	m := f.toDescribe(t)
	key(m, "paste:x", "enter", "t")
	if strings.Contains(plain(m), "Tools they could work in") {
		t.Error("t did not take the tools out")
	}
	if key(m, "enter"); len(f.env.Suggested) != 0 {
		t.Errorf("still suggested: %v", f.env.Suggested)
	}
}

// "Describe a team" runs only the team step; the tools still get their turn.
func TestASingleTeamStepLeadsToItsTools(t *testing.T) {
	f, i := withTools(t)
	f.env.DescribeTeam = true
	m := Single(f.env, "v", setup.State{}, "team", nil)
	if c := m.cur().Enter(); c != nil {
		m.cur().Update(c())
	}
	key(m, "paste:x", "enter", "enter")
	if m.cur().ID() != "integrations" || m.finished || m.relaunch {
		t.Fatalf("on %s", m.cur().ID())
	}
	if key(m, "a", "enter"); len(i.calls) != 2 || !m.relaunch {
		t.Errorf("installed %v, relaunch %v", i.calls, m.relaunch)
	}
}

func TestTheDescriptionStartsFromTheBrief(t *testing.T) {
	f := newDraftFixture(t)
	f.env.LoadBrief = func() (brief.Brief, bool) {
		return brief.Brief{Summary: "A billing API.", Goals: "Launch\nin March."}, true
	}
	m := f.toDescribe(t)
	if key(m, "enter"); len(f.reqs) != 1 || f.reqs[0].Description != "A billing API. Launch in March." {
		t.Errorf("requests = %+v", f.reqs)
	}
}

// F-212: you read how the selected agent talks before you hire.
func TestReviewShowsHowTheyTalk(t *testing.T) {
	v := &draftView{env: &Env{Library: func() *library.Store { return library.Open(nil) }},
		draft: &teamgen.Draft{Team: "t", Members: []teamgen.Member{
			{Name: "Bo", Role: "backend", Persona: "terse"}, {Name: "Cy", Role: "tester", Persona: "dry"}}}}
	if s := strings.Join(v.review(80, false), "\n"); !strings.Contains(s, "It was DNS.") || strings.Contains(s, "delete the function") {
		t.Errorf("the selected agent's line, and only theirs, must show:\n%s", s)
	}
}
