package settings

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/drjzlyan/dhi/internal/ansi"
)

func waitSuggestions(t *testing.T, m *Model) {
	t.Helper()
	for {
		select {
		case ev := <-m.events:
			m.Update(ev)
			if ev.sug != nil {
				return
			}
		case <-time.After(5 * time.Second):
			t.Fatal("no suggestions arrived")
		}
	}
}

func TestSkillsSuggestsForThisProject(t *testing.T) {
	m, ws := extSurface(t)
	repo := ws.Members()[0].Path
	os.WriteFile(filepath.Join(repo, "package.json"), []byte(`{"dependencies":{"@stripe/stripe-js":"1"}}`), 0o644)
	// A local folder is a marketplace too, so f needs no network here.
	market := t.TempDir()
	os.MkdirAll(filepath.Join(market, ".claude-plugin"), 0o755)
	os.WriteFile(filepath.Join(market, ".claude-plugin", "marketplace.json"), []byte(`{"name":"m","plugins":[
		{"name":"stripe","description":"Payments API and webhooks","source":"./stripe"},
		{"name":"zoom","description":"Meetings","source":"./zoom"}]}`), 0o644)
	m.d.Ext.Marketplaces = []string{market}
	m.d.Ext.HTTP = &http.Client{Transport: noNetwork{t}}

	m.openSection(secSkills)
	waitSuggestions(t, m)
	v := ansi.Strip(m.View())
	if !strings.Contains(v, "FOR THIS PROJECT") || !strings.Contains(v, "code-review") || strings.Contains(v, "stripe") ||
		!strings.Contains(v, "f looks for more") {
		t.Fatalf("before a catalog:\n%s", v)
	}
	feed(m, "f")
	waitSuggestions(t, m)
	v = ansi.Strip(m.View())
	if !strings.Contains(v, "stripe") || strings.Contains(v, "zoom") {
		t.Fatalf("after f:\n%s", v)
	}
	// Up from the first skill reaches the list; its last row is stripe.
	feed(m, "k")
	if v = ansi.Strip(m.View()); !strings.Contains(v, "why: you depend on @stripe/stripe-js") {
		t.Fatalf("no reason on the selected row:\n%s", v)
	}
	feed(m, "enter")
	if m.dkind != dlgPluginScope || m.pendingPlugin == nil || m.pendingPlugin.Name != "stripe" {
		t.Fatal("enter did not open the reviewed install")
	}
	feed(m, "esc")
	// Turned down: gone now and after a reload.
	feed(m, "x")
	waitSuggestions(t, m)
	for _, s := range m.extState.sug.list {
		if s.Item.Name == "stripe" {
			t.Fatal("a dismissed plugin came back")
		}
	}
	skip, err := readDismissed(ws.Root)
	if err != nil || !skip["plugin:stripe"] {
		t.Fatalf("dismissed = %v, %v", skip, err)
	}
}

func TestSuggestedSkillGoesThroughTheAssignDialog(t *testing.T) {
	m, _ := extSurface(t)
	if !m.ShowSuggestions() {
		t.Fatal("not available")
	}
	waitSuggestions(t, m)
	if !m.extState.sug.focus {
		t.Fatal("the palette command did not land on the list")
	}
	name := m.extState.sug.list[0].Item.Name
	feed(m, "enter")
	if m.extState.assign == nil || m.extState.assign.item.Name != name {
		t.Fatal("enter did not ask who gets it")
	}
	feed(m, "enter")
	waitSuggestions(t, m)
	for _, s := range m.extState.sug.list {
		if s.Item.Name == name {
			t.Errorf("%s is still suggested after it was given", name)
		}
	}
}

type noNetwork struct{ t *testing.T }

func (n noNetwork) RoundTrip(r *http.Request) (*http.Response, error) {
	n.t.Errorf("network request to %s", r.URL)
	return nil, http.ErrServerClosed
}
