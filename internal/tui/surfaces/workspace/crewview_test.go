package workspace

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/drjzlyan/dhi/internal/agentkit/budget"
	"github.com/drjzlyan/dhi/internal/agentkit/live"
	"github.com/drjzlyan/dhi/internal/agentkit/manifest"
	"github.com/drjzlyan/dhi/internal/agentkit/tools"
	"github.com/drjzlyan/dhi/internal/ansi"
	"github.com/drjzlyan/dhi/internal/sandbox"
	"github.com/drjzlyan/dhi/internal/testutil/golden"
	"github.com/drjzlyan/dhi/internal/tui/theme"
)

type fakeCrew struct {
	turns   []live.Turn
	stopped []int64
}

func (f *fakeCrew) Live() []live.Turn { return f.turns }
func (f *fakeCrew) StopTurn(id int64) bool {
	f.stopped = append(f.stopped, id)
	return true
}

type fakeRoster []string

func (r fakeRoster) AgentIDs() []string { return r }
func (r fakeRoster) Manifest(id string) (*manifest.Agent, bool) {
	return &manifest.Agent{ID: id, Role: "backend"}, true
}

var crewNow = time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)

func crewSurface(t *testing.T) (*Model, *fakeCrew) {
	t.Helper()
	m, _, _ := newSurfaceWithBus(t)
	theme.MotionForTest(t, false)
	f := &fakeCrew{turns: []live.Turn{
		{ID: 1, Agent: "forge", Channel: "#general", Thread: 7, Trigger: 7, Task: "login-timeout", Ask: "fix the login timeout",
			Phase: live.PhaseWorking, Since: crewNow.Add(-252 * time.Second), Step: "Edit api/handlers/users.go", Steps: 9, CostUSD: 0.31, Tokens: 18200,
			Pulse: [live.PulseBuckets]float64{0, 1, 3, 5, 2, 4, 6, 2}, Stoppable: true,
			Trail: []live.Step{{At: crewNow.Add(-30 * time.Second), Text: "Read api/handlers/users.go"}, {At: crewNow, Text: "Edit api/handlers/users.go"}}},
		{ID: 2, Agent: "sage", Channel: "#general", Thread: 7, Trigger: 9, Task: "login-timeout",
			Phase: live.PhaseWorking, Since: crewNow.Add(-65 * time.Second), Step: "go test ./...", Stoppable: true},
		{ID: 3, Agent: "forge", Phase: live.PhaseQueued, Since: crewNow},
	}}
	m.now = func() time.Time { return crewNow }
	m.roster = fakeRoster{"atlas", "forge", "sage"}
	m.live.watch = f
	m.approvals = tools.NewApprovals()
	m.live.spend = foldSpend([]budget.Entry{
		{At: crewNow.Add(-12 * time.Minute), Agent: "atlas", Task: "csv-export", CostUSD: 0.4},
		{At: crewNow.Add(-26 * time.Hour), Agent: "atlas", CostUSD: 9},
	}, crewNow)
	m.live.spendAt = crewNow
	m.sec, m.office.list = secCrew, true // these are the list's tests; see officeview_test.go
	return m, f
}

// ask parks a request and waits until the queue lists it.
func ask(t *testing.T, m *Model, agent, target string) <-chan error {
	t.Helper()
	n := len(m.approvals.List())
	out := make(chan error, 1)
	go func() {
		out <- m.approvals.Ask(context.Background(), agent, sandbox.OpExec, target, "to check the fix")
	}()
	for i := 0; len(m.approvals.List()) == n; i++ {
		if i > 2000 {
			t.Fatal("the request never arrived")
		}
		time.Sleep(time.Millisecond)
	}
	return out
}

func TestCrewPutsWhatNeedsYouFirst(t *testing.T) {
	m, _ := crewSurface(t)
	_ = ask(t, m, "sage", "go test ./...")
	rows := m.crewRows()
	if len(rows) != 3 || rows[0].agent != "sage" || rows[1].agent != "forge" || rows[2].agent != "atlas" {
		t.Fatalf("rows = %+v", rows)
	}
	if rows[1].queued != 1 || rows[1].turn.ID != 1 {
		t.Errorf("the queued turn replaced the running one: %+v", rows[1])
	}
	for _, w := range []int{72, 110, 150} {
		m.Resize(w, 30)
		out := ansi.Strip(m.View())
		for _, want := range []string{"sage", "forge", "atlas", "4:12", "1 waiting on you", "1 working", "wants exec go test"} {
			if !strings.Contains(out, want) {
				t.Errorf("width %d misses %q:\n%s", w, want, out)
			}
		}
	}
	m.Resize(150, 30)
	golden.Snapshot(t, "workspace_crew_wide", m.View())
	m.Resize(72, 24)
	golden.Snapshot(t, "workspace_crew_narrow", m.View())
	golden.AssertBgIntegrity(t, "crew", m.View())
}

func TestCrewAnswersTheRequestShownNotItsSuccessor(t *testing.T) {
	m, _ := crewSurface(t)
	first := ask(t, m, "sage", "go test ./...")
	m.View()
	shown := m.approvals.List()[0]
	second := ask(t, m, "sage", "rm -rf build")
	m.approvals.Resolve(shown.ID, false) // answered elsewhere since the last frame
	if err := <-first; err == nil {
		t.Fatal("want a denial")
	}
	m.HandleKey("y")
	select {
	case err := <-second:
		t.Fatalf("y answered a request that was never on screen: %v", err)
	default:
	}
	m.View()
	m.HandleKey("y")
	if err := <-second; err != nil {
		t.Fatalf("y on the shown request: %v", err)
	}
}

func TestCrewStopsOneTurnAndKeepsTheSelectionOnItsAgent(t *testing.T) {
	m, f := crewSurface(t)
	m.View()
	m.HandleKey("j")
	if m.live.sel != "sage" {
		t.Fatalf("selected %q", m.live.sel)
	}
	done := ask(t, m, "sage", "x") // sage jumps to the top; the cursor goes with it
	if rows := m.crewRows(); rows[m.crewCursor(rows)].agent != "sage" {
		t.Fatal("the cursor stayed on the row number, not the agent")
	}
	m.HandleKey("x")
	if len(f.stopped) != 1 || f.stopped[0] != 2 {
		t.Fatalf("stopped = %v, want sage's turn only", f.stopped)
	}
	m.approvals.Resolve(m.approvals.List()[0].ID, false)
	<-done
}

func TestCrewRefreshRunsOnlyWhileOnScreen(t *testing.T) {
	m, _ := crewSurface(t)
	m.View()
	if m.TakeCmd() == nil {
		t.Fatal("no refresh when CREW opens")
	}
	if m.TakeCmd() != nil {
		t.Fatal("a second key started a second refresh chain")
	}
	if m.Update(crewTickMsg{gen: m.live.gen - 1}) != nil {
		t.Error("a stale chain kept going")
	}
	if m.Update(crewTickMsg{gen: m.live.gen}) == nil {
		t.Error("the chain stopped while CREW is on screen")
	}
	m.now = func() time.Time { return crewNow.Add(10 * time.Second) } // another view has been drawn since
	if m.Update(crewTickMsg{gen: m.live.gen}) != nil || m.live.ticking {
		t.Error("the refresh goes on behind another view")
	}
	m.View()
	if m.TakeCmd() == nil {
		t.Error("coming back does not restart it")
	}
}

func TestCrewEnterOpensTheConversation(t *testing.T) {
	m, _ := crewSurface(t)
	m.View()
	m.HandleKey("enter")
	if m.sec != secChannels || m.pane.channels[m.pane.active] != "#general" || m.pane.threadID != 0 {
		t.Fatalf("section %v thread %d", m.sec, m.pane.threadID)
	}
	m.sec, m.live.sel = secCrew, "sage"
	m.HandleKey("enter")
	if m.pane.threadID != 7 {
		t.Errorf("a thread reply opened thread %d, want 7", m.pane.threadID)
	}
}

func TestFoldSpendCountsToday(t *testing.T) {
	m, _ := crewSurface(t)
	s := m.live.spend
	if s.runs != 1 || s.today != 0.4 || s.last["atlas"].Task != "csv-export" {
		t.Errorf("spend = %+v", s)
	}
}
