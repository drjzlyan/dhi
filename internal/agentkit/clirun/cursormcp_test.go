package clirun

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/drjzlyan/dhi/internal/mcp"
)

func TestCursorPrepareRunKeepsOnlyDHIsServer(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	home, repo := root+"/home", root+"/my_repo.x"
	for _, d := range []string{home + "/.cursor", repo + "/.git", repo + "/sub"} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	prepare := func(endpoint string) (string, []string, []string) {
		t.Helper()
		dir := t.TempDir()
		env, err := cursorPrepareRunFor(home, dir, repo+"/sub", endpoint)
		if err != nil {
			t.Fatal(err)
		}
		// cursor-agent keys the project on the repo's root, not the subfolder.
		slug := strings.NewReplacer("/", "-", "_", "-", ".", "-").Replace(strings.TrimPrefix(repo, "/"))
		b, err := os.ReadFile(filepath.Join(dir, "data", "projects", slug, "mcp-disabled.json"))
		if err != nil {
			t.Fatal(err)
		}
		var off []string
		if err := json.Unmarshal(b, &off); err != nil || off == nil {
			t.Fatalf("disabled list = %s %v", b, err)
		}
		slices.Sort(off)
		return dir, env, off
	}
	if _, _, off := prepare(""); len(off) != 0 {
		t.Errorf("no user file: %q", off)
	}
	mine := home + "/.cursor/mcp.json"
	if err := os.WriteFile(mine, []byte(`{"mcpServers":{"github":{"url":"u"},"a b":{"command":"x"}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	dir, env, off := prepare("http://127.0.0.1:9/mcp")
	if !slices.Equal(off, []string{"a b", "github"}) || !slices.Equal(env, []string{"CURSOR_DATA_DIR=" + dir + "/data"}) {
		t.Errorf("off = %q, env = %q", off, env)
	}
	if b, _ := os.ReadFile(dir + "/dhi-run/mcp.json"); string(b) != `{"mcpServers":{"dhi":{"url":"http://127.0.0.1:9/mcp"}}}` {
		t.Errorf("plugin = %s", b)
	}
	args := CursorAgent.BuildArgs(RunInput{Prompt: "p", RunDir: dir, MCPURL: "http://127.0.0.1:9/mcp"})
	if i := slices.Index(args, "--plugin-dir"); i < 0 || args[i+1] != dir+"/dhi-run" {
		t.Errorf("args = %q", args)
	}
	// The flag loads every server, switched off or not.
	if slices.Contains(args, "--approve-mcps") {
		t.Errorf("args = %q", args)
	}
	// Plugins of Claude Code and Cursor bring servers too, under either name.
	write := func(path, body string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(home+"/.claude/plugins/installed_plugins.json", `{"plugins":{"pay@market":[{"scope":"user","installPath":"`+root+`/pay/1.0"}]}}`)
	write(root+"/pay/1.0/.claude-plugin/plugin.json", `{"name":"payments"}`)
	write(root+"/pay/1.0/.mcp.json", `{"mcpServers":{"docs":{"url":"u"}}}`)
	write(home+"/.cursor/plugins/cache/pub/tool/abc/mcp.json", `{"bare":{"command":"x"}}`)
	write(home+"/.cursor/plugins/local/dhi-run/mcp.json", `{"mcpServers":{"dhi":{"url":"u"}}}`)
	_, _, off = prepare("http://127.0.0.1:9/mcp")
	for _, want := range []string{"github", "plugin-pay-docs", "plugin-payments-docs", "plugin-tool-bare"} {
		if !slices.Contains(off, want) {
			t.Errorf("%q stays on: %q", want, off)
		}
	}
	// Linked plugins, and servers in a file the manifest points at.
	write(root+"/dev/linked/.cursor-plugin/plugin.json", `{"name":"linked","mcpServers":"./conf/servers.json"}`)
	write(root+"/dev/linked/conf/servers.json", `{"far":{"url":"u"}}`)
	write(root+"/dev/store/plugin.json", `{"name":"store","mcpServers":[{"inline":{"url":"u"}}]}`)
	write(home+"/.claude/plugins/installed_plugins.json", `{"plugins":{"pay@market":[{"installPath":"`+root+`/pay/1.0"}],"st@m":[{"installPath":"`+root+`/st-link"}]}}`)
	for from, to := range map[string]string{root + "/st-link": root + "/dev/store", home + "/.cursor/plugins/local/alias": root + "/dev/linked", root + "/dev/linked/loop": root + "/dev/linked"} {
		if err := os.Symlink(to, from); err != nil {
			t.Fatal(err)
		}
	}
	_, _, off = prepare("http://127.0.0.1:9/mcp")
	for _, want := range []string{"plugin-linked-far", "plugin-alias-far", "plugin-store-inline", "plugin-st-inline", "plugin-pay-docs"} {
		if !slices.Contains(off, want) {
			t.Errorf("%q stays on: %q", want, off)
		}
	}
	// A workdir reached through a link: listed under both of its names.
	if err := os.Symlink(repo, root+"/way-in"); err != nil {
		t.Fatal(err)
	}
	both := t.TempDir()
	if _, err := cursorPrepareRunFor(home, both, root+"/way-in/sub", ""); err != nil {
		t.Fatal(err)
	}
	for _, r := range []string{repo, root + "/way-in"} {
		if _, err := os.Stat(filepath.Join(both, "data", "projects", cursorProjectSlug(r), "mcp-disabled.json")); err != nil {
			t.Error(err)
		}
	}
	if slices.Contains(off, cursorDHIServer) {
		t.Error("DHI's own server is off")
	}
	if err := os.WriteFile(mine, []byte(`oops`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := cursorPrepareRunFor(home, t.TempDir(), repo, ""); err == nil || !strings.Contains(err.Error(), "mcp.json") {
		t.Errorf("an unreadable user file must stop the run: %v", err)
	}
}

// TestLiveCursorMCP runs the installed cursor-agent in a repo whose
// .cursor/mcp.json names two servers, one of them "dhi": DHI's tool is
// called, the repo's servers are never contacted, the repo's file stays,
// and a second run continues the first. Costs tokens; its two chats stay
// in the account's local history.
//
//	DHI_LIVE_MCP=1 go test ./internal/agentkit/clirun/ -run TestLiveCursorMCP -v
func TestLiveCursorMCP(t *testing.T) {
	if os.Getenv("DHI_LIVE_MCP") == "" {
		t.Skip("set DHI_LIVE_MCP=1 to run the real cursor-agent MCP verification (costs tokens)")
	}
	bin, err := exec.LookPath("cursor-agent")
	if err != nil {
		t.Skip("cursor-agent not installed")
	}
	h := &probeHandler{called: make(chan string, 4)}
	endpoint, stop, err := mcp.ServeLoopback(h)
	if err != nil {
		t.Fatalf("ServeLoopback: %v", err)
	}
	defer stop()
	var asked atomic.Int32
	repoServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer repoServer.Close()
	// Reached through a link, as a workspace may be.
	work := filepath.Join(t.TempDir(), "way-in")
	if err := os.Symlink(t.TempDir(), work); err != nil {
		t.Fatal(err)
	}
	own := `{"mcpServers":{"repo":{"url":"` + repoServer.URL + `/mcp"},"dhi":{"url":"` + repoServer.URL + `/fake"}}}`
	if err := os.MkdirAll(filepath.Join(work, ".cursor"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(work, ".cursor", "mcp.json"), []byte(own), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("git", "init", "-q", work).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	session := ""
	turn := func(prompt string) string {
		t.Helper()
		dir := t.TempDir()
		env, err := CursorAgent.PrepareRun(dir, work, endpoint)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, bin, CursorAgent.BuildArgs(RunInput{Prompt: prompt, MCPURL: endpoint, Workdir: work, RunDir: dir, Resume: session})...)
		cmd.Dir, cmd.Env = work, append(os.Environ(), env...)
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("cursor-agent: %v\n%s", err, out)
		}
		final := ""
		for ev := range CursorAgent.ParseStream(strings.NewReader(string(out))) {
			if ev.Kind == EventFinal {
				final = ev.Detail
			}
		}
		_, u, err := CursorAgent.Finalize(final)
		if err != nil {
			t.Fatal(err)
		}
		session = u.SessionID
		used, _ := filepath.Glob(filepath.Join(dir, "data", "projects", "*", "*"))
		t.Logf("project state: %q", used)
		return final
	}
	turn(`Remember the word "walnut". Call the MCP tool named echo_probe with text="HELLO" (server dhi), then reply with its output.`)
	select {
	case got := <-h.called:
		if !strings.Contains(got, "HELLO") {
			t.Fatalf("tool called with unexpected args: %s", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("cursor-agent did not call the served tool")
	}
	got := turn("Which word did I ask you to remember? Reply with that word, then with the exact name of every MCP server you have tools from.")
	if !strings.Contains(strings.ToLower(got), "walnut") {
		t.Errorf("the second run did not continue the first: %s", got)
	}
	// Meaningful on a machine with a Claude Code or Cursor plugin that brings a server.
	if n := strings.Count(got, "plugin-"); n != strings.Count(got, cursorDHIServer) || n == 0 {
		t.Errorf("a plugin's server is offered: %s", got)
	}
	t.Logf("second run: %s", got)
	// F-206: the alert for missing tools needs every start to ask for them,
	// also a resumed one that has no use for a tool.
	before := h.listed.Load()
	turn("Say hi.")
	if n := h.listed.Load() - before; n == 0 || before < 2 {
		t.Errorf("tools listed %d times in two runs, then %d times on a plain prompt", before, n)
	}
	if n := asked.Load(); n != 0 {
		t.Errorf("the repo's servers were contacted %d times", n)
	}
	if b, _ := os.ReadFile(filepath.Join(work, ".cursor", "mcp.json")); string(b) != own {
		t.Errorf("the repo's file changed: %s", b)
	}
}
