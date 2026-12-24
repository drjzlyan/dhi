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
	root, err := cursorProjectRoot(workdir)
	if err != nil {
		return nil, err
	}
	data := filepath.Join(dir, "data")
	files := map[string]any{
		filepath.Join(data, "projects", cursorProjectSlug(root), "mcp-disabled.json"): names,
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
	roots[filepath.Join(home, ".cursor", "plugins")] = ""
	names, servers := map[string]bool{}, map[string]bool{}
	for root, name := range roots {
		if name != "" {
			names[name] = true
		}
		_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil //nolint:nilerr // unreadable here is unreadable to the CLI
			}
			if d.IsDir() {
				if d.Name() == "node_modules" || d.Name() == ".git" {
					return filepath.SkipDir
				}
				names[d.Name()] = names[d.Name()] || root == filepath.Join(home, ".cursor", "plugins")
				return nil
			}
			if filepath.Ext(path) != ".json" {
				return nil
			}
			var f map[string]json.RawMessage
			b, err := os.ReadFile(path)
			if err != nil || json.Unmarshal(b, &f) != nil {
				return nil //nolint:nilerr // same
			}
			base := d.Name()
			if base == "plugin.json" {
				var n string
				if json.Unmarshal(f["name"], &n) == nil && n != "" {
					names[n] = true
				}
			}
			var m map[string]json.RawMessage
			if raw, ok := f["mcpServers"]; ok {
				_ = json.Unmarshal(raw, &m) // a path in a manifest leads to a file this walk reads
			} else if base == ".mcp.json" || base == "mcp.json" {
				m = f // the bare shape
			}
			for k := range m {
				servers[k] = true
			}
			return nil
		})
	}
	var out []string
	for n, is := range names {
		for s := range servers {
			if id := "plugin-" + n + "-" + s; is && id != cursorDHIServer {
				out = append(out, id)
			}
		}
	}
	return out
}

// cursorProjectRoot is the folder cursor-agent keys its project state on:
// the nearest one up from workdir that holds a .git, else workdir.
func cursorProjectRoot(workdir string) (string, error) {
	dir, err := filepath.EvalSymlinks(workdir)
	if err != nil {
		return "", err
	}
	for d := dir; ; d = filepath.Dir(d) {
		if _, err := os.Stat(filepath.Join(d, ".git")); err == nil {
			return d, nil
		}
		if d == filepath.Dir(d) {
			return dir, nil
		}
	}
}

var cursorSlugRun = regexp.MustCompile(`[^a-zA-Z0-9]+`)

func cursorProjectSlug(root string) string {
	return strings.Trim(cursorSlugRun.ReplaceAllString(root, "-"), "-")
}
