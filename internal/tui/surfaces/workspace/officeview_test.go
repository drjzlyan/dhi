package workspace

import (
	"strings"
	"testing"
	"time"

	"charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"

	"github.com/drjzlyan/dhi/internal/agentkit/live"
	"github.com/drjzlyan/dhi/internal/agentkit/tools"
	"github.com/drjzlyan/dhi/internal/ansi"
	"github.com/drjzlyan/dhi/internal/tasks"
	"github.com/drjzlyan/dhi/internal/tui/office"
	"github.com/drjzlyan/dhi/internal/tui/theme"
)

func officeSurface(t *testing.T) (*Model, *fakeCrew, *[]string) {
	t.Helper()
	m, f := crewSurface(t)
	m.Resize(130, 38)
	m.office.list = false
	var doors []string
	m.visit = func(view, agent string) bool {
		doors = append(doors, strings.TrimSpace(view+" "+agent))
		return true
	}
	if !m.officeOn() {
		t.Fatal("the office is not on")
	}
	return m, f, &doors
}

func TestOfficeStateIsWhatTheAgentDoes(t *testing.T) {
	turn := func(ch string, p live.Phase, ask string) crewRow {
		return crewRow{turn: live.Turn{ID: 1, Channel: ch, Phase: p, Ask: ask}}
	}
	reviews := map[string]bool{"#pr-42": true}
	for name, c := range map[string]struct {
		row  crewRow
		want office.State
	}{
		"free":          {crewRow{}, office.Ready},
		"queued":        {turn("#general", live.PhaseQueued, ""), office.Queued},
		"working":       {turn("#general", live.PhaseWorking, "fix it"), office.Working},
		"planning":      {turn("dm:sage", live.PhasePlanning, "/plan it"), office.Working},
		"compacting":    {turn("#general", live.PhaseCompacting, ""), office.Working},
		"learning":      {turn("#general", live.PhaseLearning, ""), office.Learning},
		"ideation":      {turn("#ideation-launch", live.PhaseWorking, ""), office.Meeting},
		"review":        {turn("#pr-42", live.PhaseWorking, ""), office.Reviewing},
		"/review":       {turn("dm:sage", live.PhasePlanning, "/review the diff"), office.Reviewing},
		"asking":        {crewRow{ask: &tools.Approval{}, turn: live.Turn{ID: 1, Channel: "#pr-42"}}, office.Asking},
		"asking, ended": {crewRow{ask: &tools.Approval{}}, office.Asking},
	} {
		if got := officeState(c.row, reviews); got != c.want {
			t.Errorf("%s: state %d, want %d", name, got, c.want)
		}
	}
}

func TestOfficeShowsTheSelectedAgent(t *testing.T) {
	m, _, _ := officeSurface(t)
	v := ansi.Strip(m.View())
	for _, want := range []string{"Forge · backend", "Edit api/handlers/users.go", "9 tool calls", "Chat", "Tasks", "Ideate", "Pair", "Stop"} {
		if !strings.Contains(v, want) {
			t.Errorf("no %q in\n%s", want, v)
		}
	}
	for i, l := range strings.Split(v, "\n") {
		if ansi.Width(l) > 130 {
			t.Errorf("row %d is %d wide", i, ansi.Width(l))
		}
	}
	m.HandleKey("left")
	if v = ansi.Strip(m.View()); !strings.Contains(v, "Atlas · backend") || !strings.Contains(v, "Ready.") {
		t.Errorf("left did not go to atlas:\n%s", v)
	}
	m.HandleKey("w")
	if v = ansi.Strip(m.View()); m.officeOn() || !strings.Contains(v, "BOARD") {
		t.Errorf("w did not open the list:\n%s", v)
	}
	if m.HandleKey("w"); !m.officeOn() {
		t.Error("w did not come back")
	}
}

// F-212: an agent at rest shows what it did here, whoever has the card now.
func TestOfficeCardShowsTheRecord(t *testing.T) {
	m, _, _ := officeSurface(t)
	st, err := tasks.Open(m.ws)
	if err != nil {
		t.Fatal(err)
	}
	m.taskStore = st
	if err := m.taskStore.Create("record-me", "Record me", "", ""); err != nil {
		t.Fatal(err)
	}
	now := m.now()
	if err := m.taskStore.RecordRun("record-me", tasks.Run{ID: "run-9", Agent: "atlas", Runtime: "cli:claude", Started: now, Finished: now, Status: tasks.RunOK}); err != nil {
		t.Fatal(err)
	}
	m.office.at = time.Time{} // the walls are read once a second
	m.HandleKey("left")
	if v := ansi.Strip(m.View()); !strings.Contains(v, "1 card worked on, 0 done") {
		t.Errorf("no record:\n%s", v)
	}
}

func TestOfficeDoorsByKey(t *testing.T) {
	m, _, doors := officeSurface(t)
	for _, k := range []string{"i", "p", "v", "m"} {
		m.View()
		m.HandleKey(k)
	}
	if got := strings.Join(*doors, ","); got != "ideator forge,editor forge,reviewer,settings" {
		t.Errorf("doors: %s", got)
	}
	m.HandleKey("t")
	if m.sec != secBoard || m.boardFilter != "@forge" {
		t.Errorf("t: section %v, filter %q", m.sec, m.boardFilter)
	}
	m.sec = secCrew
	if m.HandleKey("b"); m.sec != secBoard || m.boardFilter != "" {
		t.Error("b does not open the whole board")
	}
	m.sec = secCrew
	if m.HandleKey("u"); m.sec != secInbox {
		t.Error("u does not open the inbox")
	}
	m.sec = secCrew
	m.visit = nil
	if m.HandleKey("p"); !strings.Contains(m.inboxHint, "could not open") {
		t.Error("a door that does not open says nothing")
	}
}

func TestOfficeDoorsByClick(t *testing.T) {
	m, _, doors := officeSurface(t)
	click := func(s office.Spot, agent string) {
		t.Helper()
		m.sec = secCrew
		m.View()
		_, zones := m.office.sim.View()
		for _, z := range zones {
			if z.Spot == s && z.Agent == agent {
				if !m.Click(z.X+1, z.Y+2) { // a row down for the strip
					t.Fatalf("%s %s takes no click", s, agent)
				}
				return
			}
		}
		t.Fatalf("no %s %s", s, agent)
	}
	click(office.SpotReview, "")
	click(office.SpotMeeting, "")
	click(office.SpotLibrary, "")
	if got := strings.Join(*doors, ","); got != "reviewer,ideator,settings" {
		t.Errorf("doors: %s", got)
	}
	if click(office.SpotBoard, ""); m.sec != secBoard {
		t.Error("the task wall does not open the board")
	}
	if click(office.SpotYou, ""); m.sec != secInbox {
		t.Error("your desk does not open the inbox")
	}
	if click(office.SpotAgent, "atlas"); m.live.sel != "atlas" || m.sec != secCrew {
		t.Error("a click does not select atlas")
	}
	click(office.SpotAgent, "forge")
	if click(office.SpotAgent, "forge"); m.sec != secChannels {
		t.Error("a second click does not open the chat")
	}
}

func TestOfficeButtonsClick(t *testing.T) {
	m, f, _ := officeSurface(t)
	rows := strings.Split(ansi.Strip(m.View()), "\n")
	for y, l := range rows {
		if x := strings.Index(l, "Stop"); x >= 0 && strings.Contains(l, "Ideate") {
			if !m.Click(ansi.Width(l[:x]), y) || len(f.stopped) != 1 || f.stopped[0] != 1 {
				t.Errorf("Stop did not stop forge's turn: %v", f.stopped)
			}
			return
		}
	}
	t.Fatal("no Stop button")
}

// A request can be answered only while all of it is on screen.
func TestOfficeAnswersOnlyWhatItShows(t *testing.T) {
	m, _, _ := officeSurface(t)
	done := ask(t, m, "sage", "git push origin main")
	v := ansi.Strip(m.View())
	if !strings.Contains(v, "Sage") || !strings.Contains(v, "git push origin main") || !strings.Contains(v, "to check the fix") {
		t.Fatalf("the request is not on the card:\n%s", v)
	}
	m.HandleKey("n")
	select {
	case err := <-done:
		if err == nil {
			t.Error("n allowed it")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("n did not answer")
	}

	long := "curl https://example.com/" + strings.Repeat("abcdefgh", 60) + "END"
	_ = ask(t, m, "forge", long)
	m.pickAgent("forge")
	if v = ansi.Strip(m.View()); !strings.Contains(strings.NewReplacer("\n", "", " ", "").Replace(v), strings.ReplaceAll(long, " ", "")) {
		t.Errorf("part of an unbroken command is hidden:\n%s", v)
	}
	m.HandleKey("n")
	m.pickAgent("atlas")

	_ = ask(t, m, "atlas", strings.Repeat("x", 3000))
	if v = ansi.Strip(m.View()); !strings.Contains(v, "press u") {
		t.Fatalf("a long request does not point to the inbox:\n%s", v)
	}
	if m.HandleKey("y"); len(m.approvals.List()) != 1 {
		t.Error("answered a request that was not shown in full")
	}
}

func TestOfficeClock(t *testing.T) {
	m, _, _ := officeSurface(t)
	if m.officeStart() != nil {
		t.Error("reduced motion animates")
	}
	theme.MotionForTest(t, true)
	if m.officeStart() == nil || m.officeStart() != nil {
		t.Error("want exactly one clock")
	}
	m.View()
	if m.onOfficeTick(officeTickMsg{gen: m.office.gen - 1}) != nil {
		t.Error("an old clock still runs")
	}
	if m.onOfficeTick(officeTickMsg{gen: m.office.gen}) == nil {
		t.Error("the clock stopped while the office is drawn")
	}
	now := crewNow.Add(2 * time.Second)
	m.now = func() time.Time { return now }
	if m.onOfficeTick(officeTickMsg{gen: m.office.gen}) != nil || m.office.ticking {
		t.Error("the clock runs although nobody draws the office")
	}
	// The shell asks every view for work after every message, also this one
	// while the editor is on screen.
	if m.officeStart() != nil {
		t.Error("the clock starts again although nobody draws the office")
	}
	if m.View(); m.officeStart() == nil {
		t.Error("the clock stays off on return")
	}
}

func TestOfficeGivesWayToTheList(t *testing.T) {
	m, _, _ := officeSurface(t)
	if m.Resize(100, 24); m.officeOn() {
		t.Error("the office is on in a small window")
	}
	m.Resize(130, 38)
	m.Update(tea.ColorProfileMsg{Profile: colorprofile.ANSI})
	if m.officeOn() {
		t.Error("the office is on with 16 colours")
	}
	m.office.list = true
	if m.HandleKey("w"); !strings.Contains(m.inboxHint, "256 colours") {
		t.Errorf("does not say why: %q", m.inboxHint)
	}
	m.Update(tea.ColorProfileMsg{Profile: colorprofile.TrueColor})
	if !m.officeOn() {
		t.Error("the office stays off")
	}
}

// A finished card selected in the list must not take the office's keys.
func TestOfficeKeysAreAboutTheAgentShown(t *testing.T) {
	m, f, _ := officeSurface(t)
	m.live.sel, m.live.drawn = "csv-export", "csv-export"
	if m.HandleKey("x"); len(f.stopped) != 1 {
		t.Error("x did not stop the agent on the card")
	}
	m.live.sel, m.live.drawn = "csv-export", "csv-export"
	m.View()
	if m.HandleKey("enter"); m.sec != secChannels || m.live.sel == "csv-export" {
		t.Errorf("enter acted on %q", m.live.sel)
	}
}

func TestResultsOpenTheListOnce(t *testing.T) {
	m, _, _ := officeSurface(t)
	if !m.ShowResults() || m.officeOn() {
		t.Fatal("results do not open the list")
	}
	if m.HandleKey("w"); !m.officeOn() {
		t.Error("w does not lead to the office")
	}
	m.ShowResults()
	if m.ShowCrew(); !m.officeOn() {
		t.Error("the choice of view did not survive")
	}
}

func TestTasksFilterIsTheAssigneeOnly(t *testing.T) {
	uri, sec := tasks.Task{Slug: "a", Assignee: "uri"}, tasks.Task{Slug: "security", Title: "Security review", Assignee: "ada"}
	if !boardMatches(uri, "@uri") || boardMatches(sec, "@uri") || !boardMatches(sec, "uri") {
		t.Error("@uri must match the assignee and nothing else")
	}
}
