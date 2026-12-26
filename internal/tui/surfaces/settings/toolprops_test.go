package settings

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/drjzlyan/dhi/internal/agentkit/setprop"
	"github.com/drjzlyan/dhi/internal/ansi"
	"github.com/drjzlyan/dhi/internal/testutil/golden"
	"github.com/drjzlyan/dhi/internal/tui/theme"
)

func toolSurface(t *testing.T) (*Model, *setprop.Store) {
	t.Helper()
	theme.SwapForTest(t, theme.Dark())
	m, ws, _, _ := agentSurface(t)
	st := setprop.Open(ws.Root)
	m.d.SetProps = st
	for _, p := range []setprop.Proposal{
		{Key: "tool.gopls", Value: "brew install gopls", Rationale: "finding callers instead of guessing from text"},
		{Key: "integration.linear", Value: "Linear's own integration, on mcp.linear.app", Rationale: "the cards name Linear issues"},
	} {
		p.Agent, p.Layer = "bo", setprop.LayerInstall
		if _, err := st.Propose(p); err != nil {
			t.Fatal(err)
		}
	}
	for m.sec != secProposals {
		feed(m, "]")
	}
	m.Resize(120, 26)
	return m, st
}

func TestToolSuggestionsGolden(t *testing.T) {
	m, _ := toolSurface(t)
	golden.Snapshot(t, "settings_tool_suggestions", m.View())
	golden.AssertBgIntegrity(t, "tool suggestions", m.View())
}

func TestSuggestedToolRunsOnlyAfterTheCommandWasShown(t *testing.T) {
	m, st := toolSurface(t)
	var ran []string
	fail := errors.New("exit status 1")
	m.d.InstallCommand = func(string) (string, bool) { return "brew install gopls", true }
	m.d.InstallTool = func(name string, done func(error)) { ran = append(ran, name); done(fail) }
	feed(m, "enter")
	if v := ansi.Strip(m.View()); !strings.Contains(v, "$ brew install gopls") || !strings.Contains(v, "why: finding callers") {
		t.Fatalf("details:\n%s", v)
	}
	feed(m, "esc")
	feed(m, "y")
	if v := ansi.Strip(m.View()); len(ran) != 0 || !strings.Contains(v, "$ brew install gopls") {
		t.Fatalf("y must show the command before running it (ran %v):\n%s", ran, v)
	}
	feed(m, "esc")
	if len(ran) != 0 {
		t.Fatal("esc ran it")
	}
	feed(m, "y")
	feed(m, "enter")
	m.Update(<-m.events)
	if ps, _ := st.Pending(); len(ran) != 1 || len(ps) != 2 || !strings.Contains(m.flash, "failed") {
		t.Fatalf("a failed install stays open: ran %v, pending %d, %q", ran, len(ps), m.flash)
	}
	fail = nil
	feed(m, "y")
	feed(m, "enter")
	m.Update(<-m.events)
	if ps, _ := st.Pending(); len(ps) != 1 || !strings.Contains(m.flash, "installed gopls") {
		t.Fatalf("pending %d, %q", len(ps), m.flash)
	}
}

func TestSuggestedIntegrationAndNo(t *testing.T) {
	m, st := toolSurface(t)
	got := ""
	m.d.AddIntegration = func(_ context.Context, plugin, who string) (string, error) {
		got = plugin + " for " + who
		return "bo has it", nil
	}
	feed(m, "n") // gopls
	if no, _ := st.Declined("tool.gopls"); !no {
		t.Fatal("the no was not kept")
	}
	feed(m, "y")
	feed(m, "enter")
	m.Update(<-m.events)
	if ps, _ := st.Pending(); len(ps) != 0 || got != "linear for the bots it fits" || !strings.Contains(m.flash, "bo has it") {
		t.Fatalf("pending %d, got %q, %q", len(ps), got, m.flash)
	}
}
