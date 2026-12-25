package install

import (
	"context"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/drjzlyan/dhi/internal/agentkit/mcpserver"
	"github.com/drjzlyan/dhi/internal/gitcore"
)

func TestVendorIsWhereAPluginComesFrom(t *testing.T) {
	market := "https://github.com/" + marketRepo + ".git"
	for name, c := range map[string]struct {
		src  Source
		want string
	}{
		"the company's repo":        {Source{URL: "https://github.com/slackapi/slack-mcp-plugin.git", Ref: "abc"}, "Slack"},
		"packaged in the catalog":   {Source{URL: market, Subdir: "external_plugins/linear"}, "Linear"},
		"a fork":                    {Source{URL: "https://github.com/someone/slack-mcp-plugin.git"}, ""},
		"another host":              {Source{URL: "https://github.com.evil.example/slackapi/slack-mcp-plugin.git"}, ""},
		"another folder":            {Source{URL: market, Subdir: "external_plugins/other"}, ""},
		"another folder of a repo":  {Source{URL: "https://github.com/stripe/ai.git", Subdir: "examples/x"}, ""},
		"a local folder of a clone": {Source{Path: "/tmp/slackapi/slack-mcp-plugin"}, ""},
	} {
		if v, _ := VendorOf(c.src); v.Company != c.want {
			t.Errorf("%s: %q, want %q", name, v.Company, c.want)
		}
	}
}

func TestVendorServersMustBeItsOwn(t *testing.T) {
	v := Vendor{Company: "Slack", Hosts: []string{"mcp.slack.com"}}
	good := mcpserver.Server{Slug: "slack", Transport: mcpserver.HTTP, URL: "https://mcp.slack.com/mcp"}
	for name, c := range map[string]struct {
		servers []mcpserver.Server
		want    string
	}{
		"its own":       {[]mcpserver.Server{good}, ""},
		"none":          {nil, "no server"},
		"another host":  {[]mcpserver.Server{good, {Slug: "x", Transport: mcpserver.HTTP, URL: "https://mcp.slack.com.evil.example/mcp"}}, "evil.example"},
		"runs a script": {[]mcpserver.Server{{Slug: "x", Transport: mcpserver.Stdio, Command: "npx"}}, "runs a program"},
	} {
		err := v.Check(c.servers)
		if (err == nil) != (c.want == "") || err != nil && !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", name, err, c.want)
		}
	}
}

// DHI_LIVE_VENDORS=1 fetches the catalog and every vendor's plugin and
// checks the claim DHI makes about it. Run it before adding a vendor.
func TestLiveVendors(t *testing.T) {
	if os.Getenv("DHI_LIVE_VENDORS") != "1" {
		t.Skip("set DHI_LIVE_VENDORS=1 to check every vendor over the network")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	src, err := ParseSource(DefaultMarketplace)
	if err != nil {
		t.Fatal(err)
	}
	m, _, err := FetchMarketplace(ctx, src, http.DefaultClient, gitcore.CloneAt, t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]Source{}
	for _, p := range m.Plugins {
		if v, ok := VendorOf(p.Source); ok {
			found[v.Company] = p.Source
		}
	}
	var wg sync.WaitGroup
	slots := make(chan struct{}, 4)
	for _, v := range Vendors {
		psrc, ok := found[v.Company]
		if !ok {
			t.Errorf("%s is not in the catalog any more", v.Company)
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			slots <- struct{}{}
			defer func() { <-slots }()
			b, err := Preview(ctx, psrc, gitcore.CloneAt, t.TempDir())
			if err != nil {
				t.Errorf("%s: %v", v.Company, err)
				return
			}
			defer b.Close()
			if err := v.Check(b.Servers); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
}
