package clirun

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// opencode loads MCP servers from the user's config, every opencode.json up
// from the run's folder and its .opencode folders, and it has no strict
// flag. A repo's file outranks OPENCODE_CONFIG, so a repo could even replace
// DHI's own entry. OPENCODE_CONFIG_CONTENT outranks them all: it switches
// off every server in the resolved config and names DHI's (F-200). Only
// settings an administrator manages rank higher. Checked on 1.19.0.

func opencodeListOwnMCP(string) []string { return []string{"debug", "config"} }

// opencodeOwnMCPOff renders the resolved config's servers, all off.
func opencodeOwnMCPOff(config []byte) (string, error) {
	var cfg struct {
		MCP map[string]json.RawMessage `json:"mcp"`
	}
	// A plugin may print before the config.
	if i := bytes.IndexByte(config, '{'); i > 0 {
		config = config[i:]
	}
	if err := json.Unmarshal(config, &cfg); err != nil {
		return "", fmt.Errorf("opencode debug config: %w", err)
	}
	off := map[string]any{}
	for name, raw := range cfg.MCP {
		// 1.19 resolves the newer mcp.servers shape to this one. An entry that
		// is neither a server nor a bare on/off switch is a shape this does
		// not know, and guessing would leave servers on.
		var s struct {
			Type    string `json:"type"`
			Enabled *bool  `json:"enabled"`
		}
		if err := json.Unmarshal(raw, &s); err != nil || (s.Type == "" && s.Enabled == nil) {
			return "", fmt.Errorf("opencode debug config: mcp entry %q has an unknown shape", name)
		}
		off[name] = map[string]any{"enabled": false}
	}
	b, err := json.Marshal(map[string]any{"mcp": off})
	return string(b), err
}

// opencodeOwnMCPEnv is the run's override: the user's and the repo's servers
// off, DHI's on. Entries merge, so DHI's names every field it needs.
//
// oauth is false because DHI's endpoint has no login. Looking for one takes
// opencode's mcp-auth lock, and a run DHI stops (a move into a worktree)
// leaves that lock behind: the next run waited 60 s for it and then came up
// with none of DHI's tools (F-205, measured on 1.19.0).
func opencodeOwnMCPEnv(off, endpoint string) ([]string, error) {
	var cfg struct {
		MCP map[string]any `json:"mcp"`
	}
	if err := json.Unmarshal([]byte(off), &cfg); err != nil {
		return nil, fmt.Errorf("opencode: %w", err)
	}
	if endpoint != "" {
		cfg.MCP["dhi"] = map[string]any{"type": "remote", "url": endpoint, "enabled": true, "oauth": false}
	}
	b, err := json.Marshal(cfg)
	if err != nil {
		return nil, fmt.Errorf("opencode: %w", err)
	}
	return []string{"OPENCODE_CONFIG_CONTENT=" + string(b)}, nil
}
