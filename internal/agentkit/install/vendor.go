package install

import (
	"fmt"
	"slices"
	"strings"

	"github.com/drjzlyan/dhi/internal/agentkit/mcpserver"
)

// Vendor is a company whose own integration DHI offers by default (F-207).
// Official means both: the plugin comes from the company's repository (or
// is packaged for it in the default marketplace), and every server it adds
// is on the company's own host. A plugin that runs a program here is never
// official, because its code is fetched at run time.
type Vendor struct {
	Company string
	Repo    string   // GitHub owner/name the plugin comes from
	Subdir  string   // folder in Repo ("" = its root)
	Hosts   []string // the only hosts its servers may use
}

const marketRepo = "anthropics/claude-plugins-official"

// Vendors are checked by hand before they are added here;
// TestLiveVendors fetches each one and checks it again.
var Vendors = []Vendor{
	{"Atlassian", "atlassian/atlassian-mcp-server", "", []string{"mcp.atlassian.com"}},
	{"Slack", "slackapi/slack-mcp-plugin", "", []string{"mcp.slack.com"}},
	{"Zoom", "zoom/zoom-plugin", "", []string{"mcp.zoom.us"}},
	{"Linear", marketRepo, "external_plugins/linear", []string{"mcp.linear.app"}},
	{"Notion", "makenotion/claude-code-notion-plugin", "", []string{"mcp.notion.com"}},
	{"GitHub", marketRepo, "external_plugins/github", []string{"api.githubcopilot.com"}},
	{"GitLab", marketRepo, "external_plugins/gitlab", []string{"gitlab.com"}},
	{"Figma", "figma/mcp-server-guide", "", []string{"mcp.figma.com"}},
	{"Sentry", "getsentry/plugin-claude", "", []string{"mcp.sentry.dev"}},
	{"Stripe", "stripe/ai", "providers/claude/plugin", []string{"mcp.stripe.com"}},
	{"Vercel", "vercel/vercel-plugin", "", []string{"mcp.vercel.com"}},
	{"Cloudflare", "cloudflare/skills", "", []string{"mcp.cloudflare.com"}},
	{"PostHog", "PostHog/ai-plugin", "", []string{"mcp.posthog.com"}},
	{"Neon", "neondatabase/agent-skills", "plugins/neon-postgres", []string{"mcp.neon.tech"}},
}

// VendorOf is the company that publishes src, if DHI knows it. The name a
// catalog gives an entry is not evidence; only where it comes from is.
func VendorOf(src Source) (Vendor, bool) {
	repo, ok := strings.CutPrefix(src.URL, "https://github.com/")
	if !ok {
		return Vendor{}, false
	}
	repo = strings.TrimSuffix(strings.TrimSuffix(repo, "/"), ".git")
	for _, v := range Vendors {
		if strings.EqualFold(v.Repo, repo) && v.Subdir == strings.Trim(src.Subdir, "/") {
			return v, true
		}
	}
	return Vendor{}, false
}

// Check reports a server that is not the company's own.
func (v Vendor) Check(servers []mcpserver.Server) error {
	if len(servers) == 0 {
		return fmt.Errorf("the %s plugin has no server", v.Company)
	}
	for _, s := range servers {
		if s.Transport != mcpserver.HTTP {
			return fmt.Errorf("the %s plugin's server %q runs a program on this machine instead of using %s's own server", v.Company, s.Slug, v.Company)
		}
		if !slices.Contains(v.Hosts, s.Host()) {
			return fmt.Errorf("the %s plugin's server %q uses %s, not a known %s host", v.Company, s.Slug, s.Host(), v.Company)
		}
	}
	return nil
}
