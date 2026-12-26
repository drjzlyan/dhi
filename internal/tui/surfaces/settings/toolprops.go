package settings

import (
	"context"
	"strings"
	"time"

	"github.com/drjzlyan/dhi/internal/agentkit/setprop"
	"github.com/drjzlyan/dhi/internal/tui/kit"
	"github.com/drjzlyan/dhi/internal/tui/theme"
)

// ---- suggested tools (F-217): y shows what would run, enter runs it ----

// Who gets an integration an agent asked for.
var whoGets = []string{"the bots it fits", "every bot", "nobody yet"}

// toolName is what sp would install, and whether it is an integration.
func (sp SettingProposal) toolName() (name string, integration bool) {
	if n, ok := strings.CutPrefix(sp.Key, setprop.IntegrationPrefix); ok {
		return n, true
	}
	return strings.TrimPrefix(sp.Key, setprop.ToolPrefix), false
}

// title names sp in the list.
func (sp SettingProposal) title() string {
	if sp.Layer != setprop.LayerInstall {
		return sp.Key
	}
	name, integration := sp.toolName()
	if integration {
		return "connect " + name
	}
	return "install " + name
}

// installLines are the proposal in full.
func (sp SettingProposal) installLines(wrap func(indent, text string) []string) []string {
	out := []string{sp.title(), ""}
	does := "y shows this command again, then runs it in your terminal."
	if _, integration := sp.toolName(); integration {
		out = append(out, wrap("  ", sp.New)...)
		does = "y adds it to this workspace; you choose who gets it, and sign in with the company."
	} else {
		out = append(out, wrap("  $ ", sp.New)...)
	}
	out = append(out, "", "  suggested by "+sp.Agent, "")
	out = append(out, wrap("", "why: "+orDash(sp.Rationale))...)
	return append(append(out, ""), wrap("", does+" n says no, and agents will not ask for it again.")...)
}

func (m *Model) openInstall(sp SettingProposal) {
	name, integration := sp.toolName()
	if integration {
		if m.d.AddIntegration == nil {
			m.flash = "failed: integrations cannot be added here"
			return
		}
		m.openFormDialog("connect "+name, dlgIntegrationAdd, sp.ID, kit.NewToggleField("give it to", whoGets, 0))
		return
	}
	if m.d.InstallTool == nil || m.d.InstallCommand == nil {
		m.flash = "failed: installs are unavailable here"
		return
	}
	// Asked again now: what runs is what you read here, not what was
	// written in the proposal file.
	command, ok := m.d.InstallCommand(name)
	if !ok {
		m.flash = "failed: DHI has no install command for " + name + " on this machine any more"
		return
	}
	m.openConfirmDialog("install "+name, "run in your terminal:  $ "+command, sp.ID, dlgToolInstall)
}

func (m *Model) pendingByID(id string) (SettingProposal, bool) {
	for _, sp := range m.pendingSettings() {
		if sp.ID == id {
			return sp, true
		}
	}
	return SettingProposal{}, false
}

// installEvent is a finished install, back on the UI loop.
type installEvent struct {
	prop SettingProposal
	note string
	err  error
}

func (m *Model) installConfirmed() {
	sp, ok := m.pendingByID(m.dtarget)
	m.closeDialog()
	if !ok {
		m.flash = "the suggestion is gone"
		return
	}
	name, _ := sp.toolName()
	ch := m.events
	m.d.InstallTool(name, func(err error) {
		go func() { ch <- settingsEvent{install: &installEvent{prop: sp, err: err}} }()
	})
}

func (m *Model) submitIntegration() {
	sp, ok := m.pendingByID(m.dtarget)
	if !ok {
		m.dform.SetError("the suggestion is gone")
		return
	}
	name, _ := sp.toolName()
	who, add, ch := m.dform.Values()[0], m.d.AddIntegration, m.events
	m.dform.SetError("")
	m.dform.Busy = true
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		note, err := add(ctx, name, who)
		ch <- settingsEvent{install: &installEvent{prop: sp, note: note, err: err}}
	}()
}

// onInstalled settles the suggestion. A failed one stays, to try again.
func (m *Model) onInstalled(ev installEvent) {
	open := m.dkind == dlgIntegrationAdd && m.dform != nil && m.dtarget == ev.prop.ID
	err := ev.err
	if err == nil {
		err = m.d.SetProps.Resolve(ev.prop.ID, setprop.StatusApproved)
	}
	if err != nil {
		if open {
			m.dform.Busy = false
			m.dform.SetError(err.Error())
			return
		}
		m.flash = "failed: " + ev.prop.title() + ": " + err.Error()
		return
	}
	if open {
		m.closeDialog()
	}
	name, integration := ev.prop.toolName()
	if integration {
		m.flash = "added " + name + ": " + ev.note + " — agents have it after a restart of DHI"
		return
	}
	m.flash = "installed " + name + " — agents use it from their next turn"
}

func (m *Model) installLine(sp SettingProposal, lead, name string, w int) string {
	what, by := clip(sp.New, max(w/2-14, 16)), "  by "+sp.Agent+" · "
	left := w - 30 - len([]rune(what)) - len([]rune(by)) // the cursor, mark and name take 30
	return lead + theme.WarningText().Render(theme.GlyphDiamond) + " " + name +
		theme.TextMuted().Render(what) + theme.Hint().Render(by) + theme.TextDim().Render(clip(sp.Rationale, max(left, 8)))
}
