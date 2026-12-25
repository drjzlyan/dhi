package clirun

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
)

// copilot loads MCP servers from ~/.copilot, from installed plugins and, in
// a folder the user trusted, from the repo's .mcp.json. `copilot mcp list`
// names the ones a run in that folder would load, and the run switches each
// off by name (F-201). Checked on 1.0.88.

func copilotListOwnMCP(string) []string { return []string{"mcp", "list", "--json"} }

// copilotOwnMCPOff renders the listed servers' names as a JSON array.
func copilotOwnMCPOff(list []byte) (string, error) {
	var cfg struct {
		Servers map[string]json.RawMessage `json:"mcpServers"`
	}
	if err := json.Unmarshal(list, &cfg); err != nil {
		return "", fmt.Errorf("copilot mcp list: %w", err)
	}
	if cfg.Servers == nil {
		return "", errors.New("copilot mcp list: no mcpServers in its answer")
	}
	names := slices.Sorted(maps.Keys(cfg.Servers))
	if names == nil {
		names = []string{}
	}
	b, err := json.Marshal(names)
	return string(b), err
}

// copilotOwnMCPArgs switches the listed servers off for one run, and the
// built-in GitHub one. The flag goes by name, so with DHI's endpoint a
// listed "dhi" stays: --additional-mcp-config replaces that entry.
func copilotOwnMCPArgs(off, endpoint string) []string {
	args := []string{"--disable-builtin-mcps"}
	var names []string
	_ = json.Unmarshal([]byte(off), &names) // rendered above
	for _, n := range names {
		if n != "dhi" || endpoint == "" {
			args = append(args, "--disable-mcp-server="+n)
		}
	}
	return args
}
