package clirun

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// cursor-agent loads MCP servers from ~/.cursor/mcp.json and the repo's
// .cursor/mcp.json, and has no flag that names or drops one. What it keeps
// per project (approvals, servers switched off) lives in CURSOR_DATA_DIR,
// so each run gets a fresh one (F-202): the repo's servers are not approved
// there and do not load; the user's, and those of the Cursor and Claude Code
// plugins it also loads, are listed as switched off. DHI's endpoint comes as a --plugin-dir plugin, which needs no approval and
// leaves the repo's own file alone. --approve-mcps must stay out: it loads
// all of them, switched off or not. Checked on 2026.10.22.

// cursorPluginDir names DHI's plugin; its server becomes cursorDHIServer.
const (
	cursorPluginDir = "dhi-run"
	cursorDHIServer = "plugin-" + cursorPluginDir + "-dhi"
)

func cursorPrepareRun(dir, workdir, endpoint string) ([]string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	return cursorPrepareRunFor(home, dir, workdir, endpoint)
}

func cursorPrepareRunFor(home, dir, workdir, endpoint string) ([]string, error) {
	names, err := cursorUserServers(filepath.Join(home, ".cursor", "mcp.json"))
	if err != nil {
		return nil, err
	}
	names = append(names, cursorPluginServers(home)...)
	real, err := filepath.EvalSymlinks(workdir)
	if err != nil {
		return nil, err
	}
	data := filepath.Join(dir, "data")
	files := map[string]any{}
	// Through a link the folder has two names, and the CLI may use either.
	for _, d := range []string{filepath.Clean(workdir), real} {
		files[filepath.Join(data, "projects", cursorProjectSlug(cursorProjectRoot(d)), "mcp-disabled.json")] = names
	}
	if endpoint != "" {
		plugin := filepath.Join(dir, cursorPluginDir)
		files[filepath.Join(plugin, ".cursor-plugin", "plugin.json")] = map[string]any{
			"name": cursorPluginDir, "version": "1.0.0", "description": "DHI's tools for this run"}
		files[filepath.Join(plugin, "mcp.json")] = map[string]any{
			"mcpServers": map[string]any{"dhi": map[string]any{"url": endpoint}}}
	}
	for path, body := range files {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return nil, err
		}
		if err := os.WriteFile(path, b, 0o600); err != nil {
			return nil, err
		}
	}
	return []string{"CURSOR_DATA_DIR=" + data}, nil
}

// cursorUserServers names the servers in the user's own file; none when
// there is no file.
func cursorUserServers(path string) ([]string, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return []string{}, nil
	}
	if err != nil {
		return nil, err
	}
	var cfg struct {
		Servers map[string]json.RawMessage `json:"mcpServers"`
	}
	if err := json.Unmarshal(b, &cfg); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return slices.AppendSeq([]string{}, maps.Keys(cfg.Servers)), nil
}

// cursorPluginServers names every server an installed plugin could bring:
// plugin-<plugin>-<server>. Which of its names cursor-agent picks for a
// plugin depends on how it was installed, so all of them are listed; a name
// it does not know is ignored. A file that does not parse brings no server
// there either.
func cursorPluginServers(home string) []string {
	roots := map[string]string{} // folder → the name it was installed under
	var claude struct {
		Plugins map[string][]struct {
			InstallPath string `json:"installPath"`
		} `json:"plugins"`
	}
	if b, err := os.ReadFile(filepath.Join(home, ".claude", "plugins", "installed_plugins.json")); err == nil {
		_ = json.Unmarshal(b, &claude)
	}
	for id, installs := range claude.Plugins {
		name, _, _ := strings.Cut(id, "@")
		for _, in := range installs {
			roots[in.InstallPath] = name
		}
	}
	own := filepath.Join(home, ".cursor", "plugins")
	roots[own] = ""
	names, servers := map[string]bool{}, map[string]bool{}
	for root, name := range roots {
		if name != "" {
			names[name] = true
		}
		walkPlugins(root, map[string]bool{}, func(path string, dir bool) {
			if dir {
				if root == own {
					names[filepath.Base(path)] = true
				}
				return
			}
			readPluginFile(path, names, servers)
		})
	}
	var out []string
	for n := range names {
		for s := range servers {
			if id := "plugin-" + n + "-" + s; id != cursorDHIServer {
				out = append(out, id)
			}
		}
	}
	return out
}

// walkPlugins visits root and everything below it, through links as well: a
// plugin under development is often linked in. seen holds resolved folders.
func walkPlugins(root string, seen map[string]bool, visit func(path string, dir bool)) {
	real, err := filepath.EvalSymlinks(root)
	if err != nil || seen[real] {
		return
	}
	seen[real] = true
	entries, err := os.ReadDir(real)
	if err != nil {
		return
	}
	for _, e := range entries {
		path := filepath.Join(real, e.Name())
		fi, err := os.Stat(path)
		switch {
		case err != nil || e.Name() == "node_modules" || e.Name() == ".git":
		case fi.IsDir():
			visit(path, true)
			walkPlugins(path, seen, visit)
		default:
			visit(path, false)
		}
	}
}

// readPluginFile adds the plugin and server names a JSON file declares.
func readPluginFile(path string, names, servers map[string]bool) {
	if filepath.Ext(path) != ".json" {
		return
	}
	var f map[string]json.RawMessage
	b, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(b, &f) != nil {
		return
	}
	switch base := filepath.Base(path); {
	case base == "plugin.json":
		var n string
		if json.Unmarshal(f["name"], &n) == nil && n != "" {
			names[n] = true
		}
	case f["mcpServers"] == nil && (base == ".mcp.json" || base == "mcp.json"):
		addServers(f, servers) // the bare shape
	}
	// Servers inline, a file that holds them, or a list of either.
	refs := []json.RawMessage{f["mcpServers"]}
	var list []json.RawMessage
	if json.Unmarshal(f["mcpServers"], &list) == nil {
		refs = list
	}
	for _, ref := range refs {
		var inline map[string]json.RawMessage
		var rel string
		if json.Unmarshal(ref, &inline) == nil {
			addServers(inline, servers)
			continue
		}
		if json.Unmarshal(ref, &rel) != nil {
			continue
		}
		dir := filepath.Dir(path) // the manifest sits in the plugin or one folder down
		for _, d := range []string{dir, filepath.Dir(dir)} {
			var m map[string]json.RawMessage
			if b, err := os.ReadFile(filepath.Join(d, rel)); err == nil && json.Unmarshal(b, &m) == nil {
				var in map[string]json.RawMessage
				if json.Unmarshal(m["mcpServers"], &in) == nil {
					m = in
				}
				addServers(m, servers)
			}
		}
	}
}

func addServers(m map[string]json.RawMessage, servers map[string]bool) {
	for k := range m {
		servers[k] = true
	}
}

// cursorProjectRoot is the folder cursor-agent keys its project state on:
// the nearest one up from dir that holds a .git, else dir.
func cursorProjectRoot(dir string) string {
	for d := dir; ; d = filepath.Dir(d) {
		if _, err := os.Stat(filepath.Join(d, ".git")); err == nil {
			return d
		}
		if d == filepath.Dir(d) {
			return dir
		}
	}
}

var cursorSlugRun = regexp.MustCompile(`[^a-zA-Z0-9]+`)

func cursorProjectSlug(root string) string {
	return strings.Trim(cursorSlugRun.ReplaceAllString(root, "-"), "-")
}
