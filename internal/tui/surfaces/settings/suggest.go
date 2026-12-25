package settings

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/drjzlyan/dhi/internal/agentkit/assign"
	"github.com/drjzlyan/dhi/internal/agentkit/brief"
	"github.com/drjzlyan/dhi/internal/agentkit/install"
	"github.com/drjzlyan/dhi/internal/agentkit/library"
	"github.com/drjzlyan/dhi/internal/tasks"
	"github.com/drjzlyan/dhi/internal/tui/kit"
	"github.com/drjzlyan/dhi/internal/tui/theme"
)

// "For this project" (F-191): what the repos, the open tasks and the crew
// say is missing, above the installed skills. Worked out off the UI
// thread from the catalog already on disk; only f fetches one.

// dismissedFile remembers the suggestions you turned down here.
const dismissedFile = ".dhi/proposals/not-for-us.json"

type suggestState struct {
	list    []assign.Suggestion
	catalog bool // a plugin catalog was there to look in
	loaded  bool
	asked   bool // a load is running
	stale   bool // something changed while it ran
	wanted  bool // the palette asked for them: focus the first when they arrive
	focus   bool // the cursor is on the suggestions, not the skills
	cur     int
}

type suggestEvent struct {
	list    []assign.Suggestion
	catalog bool
	err     string // a fetch the user asked for failed
	fetched bool
}

// openSection shows section s; SKILLS works its suggestions out again,
// since tasks, repos and agents change elsewhere.
func (m *Model) openSection(s sectionID) {
	m.sec = s
	if s == secSkills {
		m.loadSuggestions(false)
	}
}

// ShowSuggestions opens SKILLS on the first suggestion; false when there
// is no workspace to suggest for.
func (m *Model) ShowSuggestions() bool {
	if m.d.WS == nil || m.ext() == nil {
		return false
	}
	m.extState.sug.wanted = true
	m.openSection(secSkills)
	return true
}

// Visit opens what the crew has learned (F-208: the office's bookshelf).
func (m *Model) Visit(string) bool {
	if m.d.WS == nil {
		return false
	}
	m.openSection(secBrain)
	return true
}

// loadSuggestions works the list out again; fetch also refreshes the
// catalog over the network.
func (m *Model) loadSuggestions(fetch bool) {
	st, e := &m.extState.sug, m.ext()
	if m.d.WS == nil || e == nil {
		return
	}
	if st.asked && !fetch {
		st.stale = true
		return
	}
	st.asked, st.stale = true, false
	ws, store, pol, events := m.d.WS, m.d.Tasks, m.allBotsPolicy(), m.events
	roster, _ := m.roster()
	go func() {
		ev := suggestEvent{fetched: fetch}
		dirs := []string{ws.Root}
		for _, mb := range ws.Members() {
			dirs = append(dirs, mb.Path)
		}
		p := assign.Project{Stack: strings.Split(brief.Detect(ws.Root, dirs[1:]).Stack, ", "), Deps: brief.Dependencies(dirs)}
		if store != nil {
			for _, t := range store.List() {
				if t.Status != tasks.Done {
					p.Tasks = append(p.Tasks, t.Title)
				}
			}
		}
		var catalog []install.PluginEntry
		for _, raw := range e.markets() {
			src, err := install.ParseSource(raw)
			if err != nil {
				continue
			}
			mk, ok := install.CachedMarketplace(src, e.Cache)
			if fetch {
				ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
				fresh, _, ferr := install.FetchMarketplace(ctx, src, e.HTTP, e.Fetch, e.Cache, true)
				cancel()
				if ferr != nil {
					ev.err = ferr.Error()
				} else {
					mk, ok = fresh, true
				}
			}
			if ok && mk != nil {
				ev.catalog = true
				catalog = append(catalog, mk.Plugins...)
			}
		}
		skip, err := readDismissed(ws.Root)
		if err != nil {
			ev.err = err.Error()
		}
		ev.list = assign.Suggest(p, roster, library.Open(ws), catalog, installedPlugins(e), pol, skip)
		events <- settingsEvent{sug: &ev}
	}()
}

// installedPlugins reports the catalog plugins already installed.
func installedPlugins(e *Extensions) func(string) bool {
	have := map[string]bool{}
	for _, sc := range []install.Scope{e.Workspace, e.User} {
		if sc.LockPath == "" {
			continue
		}
		l, err := install.ReadLock(sc.LockPath)
		if err != nil {
			continue
		}
		for _, recs := range []map[string]install.Record{l.Skills, l.Servers} {
			for name, r := range recs {
				have[name], have[r.Plugin] = true, true
			}
		}
	}
	return func(name string) bool { return have[name] }
}

func (m *Model) onSuggestions(ev suggestEvent) {
	st := &m.extState.sug
	st.list, st.catalog, st.loaded, st.asked = ev.list, ev.catalog, true, false
	if st.cur = min(st.cur, len(st.list)-1); st.cur < 0 {
		st.cur, st.focus = 0, false
	}
	if st.wanted {
		st.wanted = false
		if len(st.list) > 0 {
			st.focus, st.cur = true, 0
		} else if ev.err == "" {
			m.flash = "nothing to recommend from what is here: f looks in the plugin catalog"
		}
	}
	switch {
	case ev.err != "":
		m.flash = "failed: " + ev.err
	case ev.fetched:
		m.flash = kit.Count(len(st.list), "suggestion") + " for this project"
	}
	if st.stale {
		m.loadSuggestions(false)
	}
}

// suggestView is the block above the skills; empty when there is nothing
// to say.
func (m *Model) suggestView(w int) []string {
	st := &m.extState.sug
	if m.d.WS == nil || m.ext() == nil || !st.loaded {
		return nil
	}
	if len(st.list) == 0 {
		if st.catalog {
			return nil
		}
		return []string{theme.TextMuted().Render(kit.ClipEllipsis("f finds skills and plugins for this project's stack", w)), ""}
	}
	out := []string{theme.SectionHeader().Render("FOR THIS PROJECT")}
	for i, s := range st.list {
		label := padTo(kit.ClipEllipsis(s.Item.Name, 23), 24)
		mark, name := "  ", theme.TextStyle().Render(label)
		if st.focus && i == st.cur {
			mark, name = theme.AccentText().Render(theme.GlyphCursor)+" ", theme.AccentText().Render(label)
		}
		kind := "ready to use"
		if s.Plugin != nil {
			kind = "plugin"
		}
		who := ""
		if len(s.Agents) > 0 {
			who = "for " + strings.Join(s.Agents[:min(len(s.Agents), 3)], ", ")
		}
		out = append(out, kit.ClipEllipsis(mark+name+theme.SuccessText().Render(padTo(kind, 17))+theme.TextDim().Render(who), w))
		if st.focus && i == st.cur {
			out = append(out, "    "+theme.Hint().Render(kit.ClipEllipsis("why: "+s.Reason, w-4)))
		}
	}
	if !st.catalog {
		out = append(out, theme.TextMuted().Render("  f looks for more in the plugin catalog"))
	}
	return append(out, "", theme.SectionHeader().Render("SKILLS"))
}

func (m *Model) suggestRows() int { return len(m.suggestView(80)) }

// suggestKey handles the block's keys and moving in and out of it.
func (m *Model) suggestKey(key string) bool {
	st := &m.extState.sug
	if key == "f" {
		if m.ext() == nil || m.d.WS == nil {
			m.flash = "failed: installs are unavailable here"
			return true
		}
		m.flash = "looking for skills and plugins that fit this project…"
		m.loadSuggestions(true)
		return true
	}
	if !st.focus {
		if (key == "k" || key == "up") && m.extState.skillCur == 0 && len(st.list) > 0 {
			st.focus, st.cur = true, len(st.list)-1
			return true
		}
		return false
	}
	s := st.list[st.cur]
	switch key {
	case "j", "down":
		if st.cur == len(st.list)-1 {
			st.focus = false
		} else {
			st.cur++
		}
	case "k", "up":
		st.cur = max(st.cur-1, 0)
	case "enter":
		if s.Plugin == nil {
			m.openAssign(s.Item, nil)
			return true
		}
		m.openPluginInstall(*s.Plugin)
	case "x":
		if err := dismiss(m.d.WS.Root, s.Key()); err != nil {
			m.flash = "failed: " + err.Error()
			return true
		}
		m.flash = s.Item.Name + " will not be suggested here again"
		st.list = append(append([]assign.Suggestion(nil), st.list[:st.cur]...), st.list[st.cur+1:]...)
		if st.cur = min(st.cur, len(st.list)-1); st.cur < 0 {
			st.cur, st.focus = 0, false
		}
		m.loadSuggestions(false) // the next one moves up
	case "v":
		lines := append(kit.WrapWords(s.Item.Description, 70), "", "why: "+s.Reason)
		if s.Plugin != nil {
			lines = append(lines, "from: "+s.Plugin.Source.String(), "", "enter fetches it and shows everything it contains before installing")
		}
		m.openDisplayDialog(s.Item.Name, lines)
	case "i":
		return false // the section's own key
	default:
		return key == "g" || key == "a" || key == "s" || key == "w" // they act on a skill row, and none is selected
	}
	return true
}

func readDismissed(root string) (map[string]bool, error) {
	data, err := os.ReadFile(filepath.Join(root, dismissedFile))
	if errors.Is(err, os.ErrNotExist) {
		return map[string]bool{}, nil
	}
	if err != nil {
		return nil, err
	}
	var keys []string
	if err := json.Unmarshal(data, &keys); err != nil {
		return nil, fmt.Errorf("%s: %w", dismissedFile, err)
	}
	out := map[string]bool{}
	for _, k := range keys {
		out[k] = true
	}
	return out, nil
}

func dismiss(root, key string) error {
	m, err := readDismissed(root)
	if err != nil {
		return err
	}
	m[key] = true
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	data, _ := json.Marshal(keys)
	path := filepath.Join(root, dismissedFile)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
