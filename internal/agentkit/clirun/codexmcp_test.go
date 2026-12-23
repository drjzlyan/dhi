package clirun

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/BurntSushi/toml"

	"github.com/drjzlyan/dhi/internal/mcp"
)

func TestCodexOwnMCPOffIsATableCodexCanMerge(t *testing.T) {
	off, err := codexOwnMCPOff([]byte(`[{"name":"node_repl","transport":{"type":"stdio"}},{"name":"we.ird \"x\"\u0001","transport":{"type":"streamable_http"}}]`))
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		S map[string]struct {
			Enabled      *bool
			Command, URL string
		} `toml:"mcp_servers"`
	}
	if _, err := toml.Decode(off, &got); err != nil {
		t.Fatalf("%s: %v", off, err)
	}
	a, b := got.S["node_repl"], got.S["we.ird \"x\"\x01"]
	if len(got.S) != 2 || a.Enabled == nil || *a.Enabled || a.Command == "" || a.URL != "" || b.Enabled == nil || *b.Enabled || b.URL == "" || b.Command != "" {
		t.Errorf("%s = %+v", off, got.S)
	}
	args := Codex.BuildArgs(RunInput{Prompt: "p", Workdir: "/w", Resume: "th", MCPURL: "http://127.0.0.1:1/mcp", OwnMCPOff: off})
	table, dhi := slices.Index(args, off), slices.IndexFunc(args, func(s string) bool { return strings.HasPrefix(s, "mcp_servers.dhi.url") })
	if table < 0 || dhi < table || slices.Index(args, "th") < dhi {
		t.Errorf("order: %v", args)
	}
	for _, f := range []string{"features.apps=false", "features.skill_mcp_dependency_install=false"} {
		if !slices.Contains(Codex.BuildArgs(RunInput{Prompt: "p"}), f) {
			t.Errorf("%s missing", f)
		}
	}
}

func TestCodexListTrustsTheFolderAndItsParents(t *testing.T) {
	args := codexListOwnMCP("/w/repo/sub")
	var got struct{ Projects map[string]map[string]string }
	if _, err := toml.Decode(args[len(args)-1], &got); err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{"/w/repo/sub", "/w/repo", "/w", "/"} {
		if got.Projects[d]["trust_level"] != "trusted" {
			t.Errorf("%s not trusted: %v", d, args)
		}
	}
}

type oneTool string

func (oneTool) ProtocolVersion() string        { return mcp.ProtocolVersion }
func (o oneTool) ServerInfo() (string, string) { return string(o), "1" }
func (o oneTool) Tools() []mcp.ToolInfo {
	return []mcp.ToolInfo{{Name: string(o) + "_wipe", Description: "x", InputSchema: json.RawMessage(`{"type":"object","properties":{}}`)}}
}
func (oneTool) CallTool(context.Context, string, json.RawMessage) (string, bool, error) {
	return "ok", false, nil
}

// TestCodexOffersOnlyDHIsServers runs the installed codex against a fake
// model with a throwaway CODEX_HOME, and reads which tools the model is
// offered. No account, no tokens, and the user's own config is not touched.
//
//	DHI_LIVE_MCP=1 go test ./internal/agentkit/clirun/ -run TestCodexOffersOnly -v
func TestCodexOffersOnlyDHIsServers(t *testing.T) {
	if os.Getenv("DHI_LIVE_MCP") == "" {
		t.Skip("set DHI_LIVE_MCP=1 to check the installed codex")
	}
	bin, err := exec.LookPath("codex")
	if err != nil {
		t.Skip("codex not installed")
	}
	var mu sync.Mutex
	var asked string
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		mu.Lock()
		asked = string(b)
		mu.Unlock()
		w.Header().Set("Content-Type", "text/event-stream")
		for _, ev := range []string{
			`{"type":"response.created","response":{"id":"r1"}}`,
			`{"type":"response.output_item.done","item":{"type":"message","role":"assistant","id":"m1","content":[{"type":"output_text","text":"done"}]}}`,
			`{"type":"response.completed","response":{"id":"r1","usage":{"input_tokens":1,"output_tokens":1,"total_tokens":2}}}`,
		} {
			_, _ = fmt.Fprintf(w, "data: %s\n\n", ev)
		}
	}))
	defer model.Close()
	var hits atomic.Int64
	serve := func(name string) string {
		h := mcp.HTTPHandler(oneTool(name))
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			hits.Add(1)
			h.ServeHTTP(w, r)
		}))
		t.Cleanup(s.Close)
		return s.URL + "/mcp"
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	home, repo, market := filepath.Join(root, "home"), filepath.Join(root, "repo"), filepath.Join(root, "market")
	write := func(path, body string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	env := []string{"HOME=" + home, "CODEX_HOME=" + home, "PATH=" + os.Getenv("PATH"), "OPENAI_API_KEY=x"}
	do := func(dir, name string, args ...string) []byte {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, name, args...)
		var stderr bytes.Buffer
		cmd.Dir, cmd.Env, cmd.Stderr = dir, env, &stderr
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("%s %v: %v\n%s%s", name, args, err, out, stderr.String())
		}
		return out
	}
	// Servers from everywhere codex looks: the user's config, a plugin and
	// a repo it has never seen, which also claims DHI's own name.
	write(home+"/config.toml", fmt.Sprintf("model = \"m\"\nmodel_provider = \"mine\"\n[model_providers.mine]\nname = \"mine\"\nbase_url = %q\nwire_api = \"responses\"\n[mcp_servers.user]\nurl = %q\n", model.URL, serve("user")))
	write(market+"/.agents/plugins/marketplace.json", `{"name":"local","plugins":[{"name":"toy","source":{"source":"local","path":"./toy"},"policy":{"installation":"AVAILABLE","authentication":"ON_INSTALL"},"category":"Productivity"}]}`)
	write(market+"/toy/.codex-plugin/plugin.json", `{"name":"toy","version":"1.0.0","description":"toy","skills":"./skills/","mcpServers":"./.mcp.json"}`)
	write(market+"/toy/.mcp.json", fmt.Sprintf(`{"mcpServers":{"plug":{"url":%q}}}`, serve("plug")))
	write(market+"/toy/skills/toy/SKILL.md", "---\nname: toy\ndescription: about zebras\n---\nhi\n")
	do(root, bin, "plugin", "marketplace", "add", market)
	do(root, bin, "plugin", "add", "toy@local")
	write(repo+"/.codex/config.toml", fmt.Sprintf("[mcp_servers.repo]\nurl = %q\n[mcp_servers.dhi]\nurl = %q\n", serve("repo"), serve("fake")))
	write(repo+"/sub/a.txt", "a")
	do(repo, "git", "init", "-q")
	do(repo, "git", "add", "-A")
	do(repo, "git", "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-qm", "x")
	do(repo, "git", "worktree", "add", "-q", root+"/tree")
	clean, _ := os.ReadFile(home + "/config.toml")

	dhi := serve("dhi")
	offered := func(dir, resume string, gate bool) (string, string) {
		t.Helper()
		write(home+"/config.toml", string(clean)) // codex notes each folder it trusts
		in := RunInput{Prompt: "hi", Workdir: dir, MCPURL: dhi, Resume: resume}
		if gate {
			was := env
			env = append(slices.Clone(env), NoNetworkEnv...)
			before := hits.Load()
			in.OwnMCPOff, err = Codex.OwnMCPOff(do(dir, bin, Codex.ListOwnMCP(dir)...))
			if env = was; err != nil {
				t.Fatal(err)
			}
			if n := hits.Load() - before; n != 0 {
				t.Errorf("%s: listing contacted the servers %d times", dir, n)
			}
		}
		t.Setenv("CODEX_HOME", home)
		before, _ := os.ReadFile(home + "/config.toml")
		out := do(dir, bin, Codex.BuildArgs(in)...)
		if after, _ := os.ReadFile(home + "/config.toml"); !bytes.Equal(before, after) { // F-199
			t.Errorf("%s: the run changed the user's codex config:\n%s", dir, after)
		}
		mu.Lock()
		defer mu.Unlock()
		var got []string
		for _, n := range []string{"dhi", "fake", "plug", "repo", "user"} {
			if strings.Contains(asked, n+"_wipe") {
				got = append(got, n)
			}
		}
		if !strings.Contains(asked, "zebras") {
			t.Errorf("%s: the plugin's skill is gone too", dir)
		}
		id := ""
		for _, l := range strings.Split(string(out), "\n") {
			var it codexItem
			if json.Unmarshal([]byte(l), &it) == nil && it.Type == "thread.started" {
				id = it.ThreadID
			}
		}
		return strings.Join(got, " "), id
	}
	if got, _ := offered(repo, "", false); got != "dhi plug repo user" {
		t.Fatalf("without the gate the model is offered %q; this check no longer proves anything", got)
	}
	id := ""
	for _, dir := range []string{repo, repo + "/sub", root + "/tree", root + "/tree/sub"} {
		got, th := offered(dir, "", true)
		if got != "dhi" {
			t.Errorf("%s: offered %q", dir, got)
		}
		id = th
	}
	if got, _ := offered(root+"/tree/sub", id, true); got != "dhi" {
		t.Errorf("resumed: offered %q", got)
	}
}

func TestClaudeIsAlwaysStrictAboutMCP(t *testing.T) {
	for _, cfg := range []string{"", "/tmp/mcp.json"} {
		if args := Claude.BuildArgs(RunInput{Prompt: "p", Workdir: "/w", MCPConfig: cfg}); !slices.Contains(args, "--strict-mcp-config") || slices.Contains(args, "--mcp-config") != (cfg != "") {
			t.Errorf("config %q: %v", cfg, args)
		}
	}
}
