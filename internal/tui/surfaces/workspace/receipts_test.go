package workspace

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/drjzlyan/dhi/internal/ansi"
	"github.com/drjzlyan/dhi/internal/review"
	"github.com/drjzlyan/dhi/internal/tasks"
	"github.com/drjzlyan/dhi/internal/testutil/golden"
	"github.com/drjzlyan/dhi/internal/workspace"
)

func finishedRun(agent string, ago time.Duration, status tasks.RunStatus, cost float64) tasks.Run {
	end := crewNow.Add(-ago)
	return tasks.Run{ID: "run-" + agent + ago.String(), Agent: agent, Started: end.Add(-3 * time.Minute), Finished: end,
		Status: status, Summary: "Token bucket per client; the limits are in `api/limits.go`.", CostUSD: cost, HasCost: cost > 0}
}

func TestReceiptsSayWhatCameOfEachCard(t *testing.T) {
	ts := []tasks.Task{
		{Slug: "idle"},
		{Slug: "shipped", Status: tasks.Done, Runs: []tasks.Run{finishedRun("a", 5*time.Hour, tasks.RunError, 0.1), finishedRun("a", 3*time.Hour, tasks.RunOK, 0.2)}},
		{Slug: "review", Status: tasks.InReview, Runs: []tasks.Run{finishedRun("b", time.Hour, tasks.RunOK, 0)}},
		{Slug: "broken", Status: tasks.InReview, Runs: []tasks.Run{finishedRun("c", 2*time.Hour, tasks.RunTimeout, 0.3)}},
		{Slug: "open", Status: tasks.Active, Runs: []tasks.Run{finishedRun("d", 4*time.Hour, tasks.RunOK, 0.4)}},
		{Slug: "busy", Status: tasks.Active, Runs: []tasks.Run{finishedRun("e", time.Minute, tasks.RunOK, 0.4)}},
	}
	got := receipts(ts, map[string]bool{"busy": true}, crewNow.Add(-150*time.Minute))
	want := []struct {
		slug   string
		what   outcome
		fresh  bool
		priced bool
	}{{"review", outcomeReview, true, false}, {"broken", outcomeFailed, true, true}, {"shipped", outcomeShipped, false, true}, {"open", outcomeTurn, false, true}}
	if len(got) != len(want) {
		t.Fatalf("got %d receipts: %+v", len(got), got)
	}
	for i, w := range want {
		if g := got[i]; g.task.Slug != w.slug || g.what != w.what || g.fresh != w.fresh || g.priced != w.priced {
			t.Errorf("%d: %s what %d fresh %v priced %v, want %+v", i, g.task.Slug, g.what, g.fresh, g.priced, w)
		}
	}
	if c := got[2].cost; c < 0.299 || c > 0.301 {
		t.Errorf("cost of both runs = %v", c)
	}
}

// finishedSurface is CREW with one card shipped yesterday and one waiting
// for review since your last visit.
func finishedSurface(t *testing.T) (*Model, *workspace.Workspace, *fakeCrew) {
	t.Helper()
	m, f := crewSurface(t)
	f.turns = nil
	store, err := tasks.Open(m.ws)
	if err != nil {
		t.Fatal(err)
	}
	m.taskStore = store
	for slug, r := range map[string]tasks.Run{"rate-limit": finishedRun("forge", 20*time.Minute, tasks.RunOK, 0.42), "ci-cache": finishedRun("sage", 26*time.Hour, tasks.RunOK, 0.08)} {
		if err := store.Create(slug, "Do the "+slug, "", ""); err != nil {
			t.Fatal(err)
		}
		if err := store.RecordRun(slug, r); err != nil {
			t.Fatal(err)
		}
	}
	for _, step := range []struct {
		slug string
		to   tasks.Status
	}{{"rate-limit", tasks.InReview}, {"ci-cache", tasks.Done}} {
		if err := store.SetStatus(step.slug, step.to); err != nil {
			t.Fatal(err)
		}
	}
	m.live.since = crewNow.Add(-2 * time.Hour)
	m.live.seenTo = m.live.since
	return m, m.ws, f
}

func TestCrewShowsFinishedWork(t *testing.T) {
	m, _, _ := finishedSurface(t)
	for _, w := range []int{72, 110, 150} {
		m.Resize(w, 30)
		out := ansi.Strip(m.View())
		for _, want := range []string{"1 new result", "FINISHED", "rate-limit", "ready to review", "ci-cache", "shipped"} {
			if !strings.Contains(out, want) {
				t.Errorf("width %d misses %q:\n%s", w, want, out)
			}
		}
	}
	m.Resize(150, 30)
	if out := ansi.Strip(m.View()); !strings.Contains(out, "WHAT FORGE SAID") || !strings.Contains(out, "last took 3:00") {
		t.Errorf("the new result is not the one in the detail pane:\n%s", out)
	}
	golden.Snapshot(t, "workspace_crew_finished_wide", m.View())
	golden.AssertBgIntegrity(t, "crew finished", m.View())
	m.Resize(72, 24)
	golden.Snapshot(t, "workspace_crew_finished_narrow", m.View())
}

func TestTheCursorRestsOnWhatMattersMost(t *testing.T) {
	m, _, _ := finishedSurface(t)
	at := func() string { rows := m.crewList(); return rows[m.crewCursor(rows)].agent }
	if at() != "card:rate-limit" {
		t.Fatalf("rests on %q, want the new result", at())
	}
	done := ask(t, m, "sage", "go test ./...")
	if at() != "sage" {
		t.Errorf("rests on %q, want the agent that waits", at())
	}
	m.approvals.Resolve(m.approvals.List()[0].ID, false)
	<-done
	m.View()
	m.HandleKey("j")
	if at() != "card:ci-cache" {
		t.Errorf("j went to %q", at())
	}
	m.HandleKey("enter")
	if m.trace == nil {
		t.Error("enter on a shipped card shows no trace")
	}
}

func TestNewResultsAreNewUntilTheNextVisit(t *testing.T) {
	m, ws, _ := finishedSurface(t)
	if f := m.Fresh(); f != "1 ready to review" {
		t.Fatalf("Fresh = %q", f)
	}
	m.View()
	if m.TakeCmd() == nil {
		t.Fatal("no refresh")
	}
	if out := ansi.Strip(m.View()); !strings.Contains(out, "1 new result") {
		t.Errorf("the mark went away while you look at it:\n%s", out)
	}
	if f := m.Fresh(); f != "" { // back on the start page
		t.Errorf("the start page still says %q after you looked", f)
	}
	if c := m.markCrewSeen(); c != nil {
		t.Error("the same results were saved twice")
	}
	m.live.seenTo = m.live.since // as before the visit; now run the write itself
	m.markCrewSeen()()
	if _, err := os.Stat(crewSeenPath(ws.Root)); err != nil {
		t.Fatal(err)
	}
	m.live.ticking = false // you left and came back
	m.TakeCmd()
	if out := ansi.Strip(m.View()); strings.Contains(out, "new result") {
		t.Errorf("still new on the next visit:\n%s", out)
	}
	m.live.since, m.live.seenTo = time.Time{}, time.Time{} // DHI restarted
	m.Update(m.readCrewSeen()())
	if f := m.Fresh(); f != "" {
		t.Errorf("new again after a restart: %q", f)
	}
}

func TestAFirstLaunchClaimsNothingNew(t *testing.T) {
	m, _, _ := finishedSurface(t)
	m.live.since, m.live.seenTo = time.Time{}, time.Time{}
	if f := m.Fresh(); f != "" {
		t.Errorf("before the mark is read: %q", f)
	}
	m.Update(m.readCrewSeen()())
	if f := m.Fresh(); f != "" {
		t.Errorf("with no mark: %q", f)
	}
}

func TestACardFindsItsReviewByItsOwnBranch(t *testing.T) {
	rs := []review.Review{
		{ID: "web-1", Target: review.Target{Member: "web", Head: "feat/limits"}},
		{ID: "api-1", Target: review.Target{Member: "api", Head: "feat/limits"}},
		{ID: "api-task-login"},
	}
	sets := []tasks.ChangeSet{{Member: "api", Branch: "feat/limits"}}
	if id := reviewFor(rs, "rate-limit", sets); id != "api-1" {
		t.Errorf("custom branch: %q", id)
	}
	if id := reviewFor(rs, "login", nil); id != "api-task-login" {
		t.Errorf("default name: %q", id)
	}
	if id := reviewFor(rs, "other", nil); id != "" {
		t.Errorf("no review: %q", id)
	}
}

func TestEnterOpensTheReviewThatWaits(t *testing.T) {
	m, ws, _ := finishedSurface(t)
	const branch = "feat/limits" // a name of your own, not task/<slug>
	if err := m.taskStore.RecordChangeSet("rate-limit", tasks.ChangeSet{Member: "alpha", Branch: branch, Path: ".dhi/tasks/rate-limit/alpha"}); err != nil {
		t.Fatal(err)
	}
	store, err := review.Open(ws)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Create(review.Review{ID: "alpha-limits", Title: "limits", Status: review.Pending,
		Target: review.Target{Kind: review.KindBranch, Member: "alpha", Base: "main", Head: branch}}); err != nil {
		t.Fatal(err)
	}
	m.reviewSvc = review.NewService(ws, store, nil, nil)
	opened := ""
	m.openReview = func(id string) bool { opened = id; return true }
	m.View()
	if h := strings.Join(m.crewHints(), " · "); !strings.Contains(h, "enter review") {
		t.Errorf("hints = %q", h)
	}
	m.HandleKey("enter")
	if opened != "alpha-limits" || m.trace != nil {
		t.Errorf("opened %q, trace %v", opened, m.trace != nil)
	}
}
