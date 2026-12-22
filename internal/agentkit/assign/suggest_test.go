package assign

import (
	"strings"
	"testing"

	"github.com/drjzlyan/dhi/internal/agentkit/install"
	"github.com/drjzlyan/dhi/internal/agentkit/library"
)

func keys(ss []Suggestion) string {
	var out []string
	for _, s := range ss {
		out = append(out, s.Key())
	}
	return strings.Join(out, " ")
}

func TestSuggestMatchesTheProject(t *testing.T) {
	cat := []install.PluginEntry{
		{Name: "stripe", Description: "Payments API"}, {Name: "sentry", Description: "Errors"}, {Name: "sentry-cli", Description: "Errors"},
		{Name: "gopls-lsp", Description: "Go language server"}, {Name: "frontend-design", Description: "Interfaces"},
		{Name: "pinecone", Description: "Vector database"}, {Name: "zoom", Description: "Meetings"}, {Name: "go-further", Description: "x"},
	}
	p := Project{Stack: []string{"Go", "React"}, Tasks: []string{"Move search to Pinecone"},
		Deps: []string{"github.com/stripe/stripe-go/v79", "github.com/go-git/go-git/v5", "@sentry/node"}}
	got := Suggest(p, crew(), library.Open(nil), cat, nil, Policy{}, nil)
	k := keys(got)
	for _, want := range []string{"plugin:stripe", "plugin:pinecone", "plugin:frontend-design", "plugin:sentry", "skill:"} {
		if !strings.Contains(k, want) {
			t.Errorf("no %s in %s", want, k)
		}
	}
	for _, not := range []string{"zoom", "lsp", "sentry-cli", "go-further"} {
		if strings.Contains(k, not) {
			t.Errorf("%s suggested: %s", not, k)
		}
	}
	for _, s := range got {
		if s.Reason == "" {
			t.Errorf("%s has no reason", s.Key())
		}
	}
	if again := keys(Suggest(p, crew(), library.Open(nil), cat, nil, Policy{}, nil)); again != k {
		t.Errorf("not deterministic: %s then %s", k, again)
	}
}

func TestSuggestLeavesOutWhatIsSettled(t *testing.T) {
	roster := crew()
	first := Suggest(Project{}, roster, library.Open(nil), nil, nil, Policy{}, nil)
	if len(first) != maxHere {
		t.Fatalf("suggestions = %s", keys(first))
	}
	held, dismissed := first[0], first[1]
	roster[0].Skills = []string{held.Item.Name}
	cat := []install.PluginEntry{{Name: "stripe"}}
	got := keys(Suggest(Project{Deps: []string{"stripe"}}, roster, library.Open(nil), cat,
		func(n string) bool { return n == "stripe" }, Policy{Skills: []string{"docs"}}, map[string]bool{dismissed.Key(): true}))
	for _, not := range []string{held.Key(), dismissed.Key(), "skill:docs", "stripe"} {
		if strings.Contains(got, not) {
			t.Errorf("%s is settled but suggested: %s", not, got)
		}
	}
}
