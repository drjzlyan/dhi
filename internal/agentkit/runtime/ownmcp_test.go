package runtime

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/drjzlyan/dhi/internal/agentkit/bus"
	"github.com/drjzlyan/dhi/internal/agentkit/memory"
	"github.com/drjzlyan/dhi/internal/tasks"
)

// ownMCPStub lists servers from list.json (a missing file fails) and keeps
// the argv of the run itself.
const ownMCPStub = `#!/bin/sh
d="$(dirname "$0")"
if [ "$1" = mcp ]; then echo "$@" > "$d/list-args"; pwd > "$d/list-dir"; echo "$HTTP_PROXY $https_proxy $ALL_PROXY [$NO_PROXY]" > "$d/list-net"; cat "$d/list.json" || { echo "config.toml is broken" >&2; exit 1; }; exit 0; fi
printf '%s\n' "$@" > "$d/args"
echo '{"type":"thread.started","thread_id":"t-1"}'
echo '{"type":"item.completed","item":{"type":"agent_message","id":"m1","text":"done"}}'
echo '{"type":"turn.completed","usage":{"input_tokens":4,"output_tokens":2}}'
`

// F-197: every codex run, with or without DHI's tools, switches off the
// servers codex lists; a list DHI cannot read stops the run.
func TestCodexRunsWithoutItsOwnMCPServers(t *testing.T) {
	h := newHarnessMulti(t, strings.Replace(baseDoc(), "claude", "codex", 1), map[string]string{"codex": ownMCPStub})
	e := h.rt.agents["scout"]
	file := func(n string) string { return filepath.Join(h.binDir, n) }
	spawn := func(in spawnInput) (string, tasks.Run) {
		t.Helper()
		_ = os.Remove(file("args"))
		in.prompt, in.workdir, in.quiet = "hi", filepath.Join(h.ws.Root, "api"), true
		run, _ := h.rt.cliSpawnOnce(context.Background(), e, bus.Message{Channel: "#general"}, in)
		b, _ := os.ReadFile(file("args"))
		return string(b), run
	}
	if err := os.WriteFile(file("list.json"), []byte(`[{"name":"node_repl","transport":{"type":"stdio"}}]`), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, in := range map[string]spawnInput{
		"one-shot": {}, "read-only": {readOnly: true}, "resumed": {resume: "t-0"}, "with DHI's tools": {mcpEndpoint: "http://127.0.0.1:9/mcp"},
	} {
		args, run := spawn(in)
		if run.Status != tasks.RunOK || !strings.Contains(args, `mcp_servers={"node_repl"={enabled=false,command="false"}}`) {
			t.Errorf("%s: %s %s\n%s", name, run.Status, run.Error, args)
		}
	}
	dir, _ := os.ReadFile(file("list-dir"))
	if !strings.HasSuffix(strings.TrimSpace(string(dir)), "/api") {
		t.Errorf("listed in %s, not the run's folder", dir)
	}
	if net, _ := os.ReadFile(file("list-net")); strings.TrimSpace(string(net)) != "http://127.0.0.1:1 http://127.0.0.1:1 http://127.0.0.1:1 []" {
		t.Errorf("the listing can reach a repo's servers: %s", net)
	}
	stopped, stop := context.WithCancel(context.Background())
	stop()
	if run, _ := h.rt.cliSpawnOnce(stopped, e, bus.Message{Channel: "#general"}, spawnInput{prompt: "hi", workdir: h.ws.Root}); strings.Contains(run.Error, "MCP") {
		t.Errorf("a stopped turn blames the list: %s", run.Error)
	}
	for name, body := range map[string]string{"unreadable": "oops", "a new transport": `[{"name":"x","transport":{"type":"pigeon"}}]`, "failed": ""} {
		_ = os.Remove(file("list.json"))
		if body != "" {
			_ = os.WriteFile(file("list.json"), []byte(body), 0o600)
		}
		args, run := spawn(spawnInput{})
		if args != "" || run.Status != tasks.RunError || !strings.Contains(run.Error, "skip DHI's approvals") {
			t.Errorf("%s: started %q, %s %s", name, args, run.Status, run.Error)
		}
		if name == "failed" && !strings.Contains(run.Error, "config.toml is broken") {
			t.Errorf("the reason is lost: %s", run.Error)
		}
	}
}

// F-200: every opencode run gets the override through its environment, and
// a config DHI cannot read stops the run.
func TestOpencodeRunsWithoutItsOwnMCPServers(t *testing.T) {
	const stub = `#!/bin/sh
d="$(dirname "$0")"
if [ "$1" = debug ]; then cat "$d/config.json"; exit 0; fi
echo "$OPENCODE_CONFIG_CONTENT" > "$d/content"
echo '{"type":"text","sessionID":"s","part":{"type":"text","text":"done"}}'
echo '{"type":"step_finish","sessionID":"s","part":{"type":"step-finish","reason":"stop","tokens":{"input":1,"output":1}}}'
`
	h := newHarnessMulti(t, strings.Replace(baseDoc(), "claude", "opencode", 1), map[string]string{"opencode": stub})
	e := h.rt.agents["scout"]
	file := func(n string) string { return filepath.Join(h.binDir, n) }
	spawn := func(endpoint string) (string, tasks.Run) {
		_ = os.Remove(file("content"))
		run, _ := h.rt.cliSpawnOnce(context.Background(), e, bus.Message{Channel: "#general"},
			spawnInput{prompt: "hi", workdir: h.ws.Root, quiet: true, mcpEndpoint: endpoint})
		b, _ := os.ReadFile(file("content"))
		return strings.TrimSpace(string(b)), run
	}
	if err := os.WriteFile(file("config.json"), []byte(`{"mcp":{"github":{"type":"remote","url":"u"}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, run := spawn(""); run.Status != tasks.RunOK || got != `{"mcp":{"github":{"enabled":false}}}` {
		t.Errorf("one-shot: %s %s %q", run.Status, run.Error, got)
	}
	if got, run := spawn("http://127.0.0.1:9/mcp"); run.Status != tasks.RunOK || !strings.Contains(got, `"github":{"enabled":false}`) || !strings.Contains(got, `"url":"http://127.0.0.1:9/mcp"`) {
		t.Errorf("with DHI's tools: %s %s %q", run.Status, run.Error, got)
	}
	if err := os.WriteFile(file("config.json"), []byte(`oops`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, run := spawn(""); got != "" || run.Status != tasks.RunError || !strings.Contains(run.Error, "skip DHI's approvals") {
		t.Errorf("unreadable: started %q, %s %s", got, run.Status, run.Error)
	}
}

// F-201: copilot's servers go off by name, and a failed listing stops the run.
func TestCopilotRunsWithoutItsOwnMCPServers(t *testing.T) {
	const stub = `#!/bin/sh
d="$(dirname "$0")"
if [ "$1" = mcp ]; then [ -f "$d/list.json" ] || { echo "Error: mcpServers: Required" >&2; exit 1; }; cat "$d/list.json"; exit 0; fi
echo "$@" > "$d/argv"
`
	h := newHarnessMulti(t, strings.Replace(baseDoc(), "claude", "copilot", 1), map[string]string{"copilot": stub})
	e := h.rt.agents["scout"]
	spawn := func() (string, tasks.Run) {
		_ = os.Remove(filepath.Join(h.binDir, "argv"))
		run, _ := h.rt.cliSpawnOnce(context.Background(), e, bus.Message{Channel: "#general"},
			spawnInput{prompt: "hi", workdir: h.ws.Root, quiet: true, mcpEndpoint: "http://127.0.0.1:9/mcp"})
		b, _ := os.ReadFile(filepath.Join(h.binDir, "argv"))
		return string(b), run
	}
	if got, run := spawn(); got != "" || run.Status != tasks.RunError || !strings.Contains(run.Error, "mcpServers: Required") {
		t.Errorf("failed listing: started %q, %s %s", got, run.Status, run.Error)
	}
	if err := os.WriteFile(filepath.Join(h.binDir, "list.json"), []byte(`{"mcpServers":{"github":{},"dhi":{}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, _ := spawn(); !strings.Contains(got, "--disable-mcp-server=github") || strings.Contains(got, "--disable-mcp-server=dhi") {
		t.Errorf("argv = %q", got)
	}
}

// F-202: DHI used to write its config over a repo's .cursor/mcp.json and
// delete it after the turn. The run now gets its own folder instead.
func TestCursorRunLeavesTheReposMCPFileAlone(t *testing.T) {
	const stub = `#!/bin/sh
d="$(dirname "$0")"
echo "$@" > "$d/argv"
echo "$CURSOR_DATA_DIR" > "$d/data"
ls "$CURSOR_DATA_DIR/projects" > "$d/projects"
echo '{"type":"result","subtype":"success","is_error":false,"result":"done","session_id":"s"}'
`
	h := newHarnessMulti(t, docTools("cursor-agent", `"memory_append"`), map[string]string{"cursor-agent": stub})
	h.rt.cfg.Memory = memory.Open(h.ws)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CACHE_HOME", "")
	file := filepath.Join(h.ws.Root, ".cursor", "mcp.json")
	const own = `{"mcpServers":{"mine":{"url":"u"}}}`
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(own), 0o644); err != nil {
		t.Fatal(err)
	}
	replies, cancel := h.bus.Subscribe("#general")
	defer cancel()
	h.rt.Handle(context.Background(), mustPost(t, h, bus.Message{Channel: "#general", Author: bus.Human, Text: "@scout hi"}))
	waitReply(t, replies)
	h.rt.WaitBackground()
	if b, _ := os.ReadFile(file); string(b) != own {
		t.Errorf("the repo's file is now %q", b)
	}
	read := func(n string) string {
		b, _ := os.ReadFile(filepath.Join(h.binDir, n))
		return strings.TrimSpace(string(b))
	}
	data := read("data")
	if !strings.HasPrefix(data, home) || strings.HasPrefix(data, h.ws.Root) || read("projects") == "" || !strings.Contains(read("argv"), "--plugin-dir") {
		t.Errorf("data = %q, projects = %q, argv = %q", data, read("projects"), read("argv"))
	}
	if _, err := os.Stat(data); !os.IsNotExist(err) {
		t.Errorf("the run's folder stayed: %v", err)
	}

	// A user file DHI cannot read stops the run.
	_ = os.MkdirAll(filepath.Join(home, ".cursor"), 0o755)
	_ = os.WriteFile(filepath.Join(home, ".cursor", "mcp.json"), []byte("oops"), 0o600)
	_ = os.Remove(filepath.Join(h.binDir, "argv"))
	run, _ := h.rt.cliSpawnOnce(context.Background(), h.rt.agents["scout"], bus.Message{Channel: "#general"},
		spawnInput{prompt: "hi", workdir: h.ws.Root, quiet: true})
	if read("argv") != "" || run.Status != tasks.RunError || !strings.Contains(run.Error, "skip DHI's approvals") {
		t.Errorf("started %q, %s %s", read("argv"), run.Status, run.Error)
	}
}
