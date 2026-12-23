package clirun

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
)

// Codex loads MCP servers from the user's config, a repo's .codex folder
// and its plugins. Their tools skip DHI's allowlist, scopes and approval
// cards, and it has no strict flag like claude's. So DHI asks it for the
// list before each run and switches every one off for that run (F-197).
// Checked on 0.167.0 against a fake model: TestCodexOffersOnlyDHIsServers.

// codexListOwnMCP lists what a run in workdir would load. `codex exec`
// trusts a folder it has not seen and then reads its .codex/config.toml,
// while `mcp list` leaves an untrusted folder's servers out; trust hangs on
// the repo root. The list is therefore taken as if workdir and every folder
// above it were trusted. Nothing is
// written and no command server starts; url servers would be contacted, so
// the runtime runs it without a network.
func codexListOwnMCP(workdir string) []string {
	dirs := []string{filepath.Clean(workdir)}
	if real, err := filepath.EvalSymlinks(workdir); err == nil && real != dirs[0] {
		dirs = append(dirs, real)
	}
	seen := map[string]bool{}
	var trust []string
	for _, d := range dirs {
		for ; !seen[d]; d = filepath.Dir(d) {
			seen[d] = true
			trust = append(trust, tomlString(d)+`={trust_level="trusted"}`)
		}
	}
	return []string{"mcp", "list", "--json", "-c", "projects={" + strings.Join(trust, ",") + "}"}
}

// NoNetworkEnv keeps the listing local. Codex contacts every url server while
// it lists, with the headers its entry asks for, and a cloned repo's entry
// can ask for the value of any variable codex has, such as an API key.
var NoNetworkEnv = []string{
	"HTTP_PROXY=http://127.0.0.1:1", "HTTPS_PROXY=http://127.0.0.1:1", "ALL_PROXY=http://127.0.0.1:1",
	"http_proxy=http://127.0.0.1:1", "https_proxy=http://127.0.0.1:1", "all_proxy=http://127.0.0.1:1",
	"NO_PROXY=", "no_proxy=",
}

// codexOwnMCPOff turns that list into the override that disables it. Each
// entry carries a transport of its kind, because a plugin's server has no
// config entry to merge with and codex rejects one without a transport.
func codexOwnMCPOff(list []byte) (string, error) {
	var servers []struct {
		Name      string `json:"name"`
		Transport struct {
			Type string `json:"type"`
		} `json:"transport"`
	}
	if err := json.Unmarshal(list, &servers); err != nil {
		return "", fmt.Errorf("codex mcp list: %w", err)
	}
	var off []string
	for _, s := range servers {
		dead := `url="http://127.0.0.1:1"`
		switch s.Transport.Type {
		case "stdio":
			dead = `command="false"`
		case "streamable_http":
		default:
			return "", fmt.Errorf("codex mcp list: server %q has an unknown transport %q", s.Name, s.Transport.Type)
		}
		off = append(off, tomlString(s.Name)+"={enabled=false,"+dead+"}")
	}
	return "mcp_servers={" + strings.Join(off, ",") + "}", nil
}

// codexOwnMCPArgs are the overrides for one run. Apps are ChatGPT
// connectors, served as MCP tools; skill_mcp_dependency_install lets a
// skill add servers to the user's own config without asking in a
// full-access run (ADR-0044).
func codexOwnMCPArgs(off string) []string {
	args := []string{"-c", "features.apps=false", "-c", "features.skill_mcp_dependency_install=false"}
	if off != "" {
		args = append(args, "-c", off)
	}
	return args
}

// tomlString quotes s as a TOML basic string; JSON's escapes are a subset.
func tomlString(s string) string {
	b, _ := json.Marshal(s) // a string always marshals
	return string(b)
}
