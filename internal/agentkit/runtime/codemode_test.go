package runtime

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/drjzlyan/dhi/internal/agentkit/bus"
	"github.com/drjzlyan/dhi/internal/agentkit/codemode"
	"github.com/drjzlyan/dhi/internal/agentkit/hooks"
	"github.com/drjzlyan/dhi/internal/agentkit/mcpserver"
	"github.com/drjzlyan/dhi/internal/agentkit/scopes"
	"github.com/drjzlyan/dhi/internal/agentkit/tools"
	"github.com/drjzlyan/dhi/internal/mcp"
)

// The test binary doubles as the script worker, the way DHI's does.
func TestMain(m *testing.M) {
	if codemode.IsWorker(os.Args[0]) {
		os.Exit(codemode.Worker(os.Stdin, os.Stdout))
	}
	os.Exit(m.Run())
}

type shop struct{ got chan string }

func (shop) ProtocolVersion() string      { return mcp.ProtocolVersion }
func (shop) ServerInfo() (string, string) { return "shop", "1" }
func (shop) Tools() []mcp.ToolInfo {
	return []mcp.ToolInfo{{Name: "list_orders", Description: "List orders"}, {Name: "refund", Description: "Refund an order"}, {Name: "drop_shop", Description: "Delete everything"}}
}

func (s shop) CallTool(_ context.Context, name string, args json.RawMessage) (string, bool, error) {
	s.got <- name + " " + string(args)
	if name == "list_orders" {
		return `[{"id":1,"note":"key hunter2"},{"id":2,"note":"late"}]`, false, nil
	}
	return "ok", false, nil
}

// codeHarness serves a real MCP server to scout and dials the turn's
// loopback endpoint, the one the CLI calls.
func codeHarness(t *testing.T, mode string, hk *hooks.Runner, step func(string)) (*harness, shop, mcp.Caller) {
	t.Helper()
	h := newHarnessMulti(t, baseDoc(), map[string]string{"claude": hookStubCLI})
	s := shop{got: make(chan string, 100)}
	srv := httptest.NewServer(mcp.HTTPHandler(s))
	t.Cleanup(srv.Close)
	card := mcpserver.Server{Slug: "shop", Transport: mcpserver.HTTP, URL: srv.URL + "/mcp"}
	if err := mcpserver.Add(mcpserver.WorkspaceFile(h.ws.Root), "shop", card.Entry()); err != nil {
		t.Fatal(err)
	}
	h.rt.cfg.MCPServers = mcpserver.Open(h.ws.Root)
	h.rt.cfg.Approvals = tools.NewApprovals()
	h.rt.cfg.Redact = func(s string) string { return strings.ReplaceAll(s, "hunter2", "‹secret:KEY›") }
	h.rt.cfg.Tuning = func() Tuning { return Tuning{MCPTools: mode} }
	h.rt.agents["scout"].m.Tools = []string{"read", "mcp__shop__*"}
	h.rt.agents["scout"].m.Scopes = map[scopes.Scope]scopes.Effect{scopes.Network: scopes.Ask}
	serve := h.rt.serveToolsFor(h.rt.agents["scout"], bus.Message{Channel: "#general"}, turnTools{hooks: hk, step: step})
	if serve == nil {
		t.Fatal("no serve session")
	}
	t.Cleanup(serve.stop)
	c, err := mcp.DialHTTP(context.Background(), serve.endpoint, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return h, s, c
}

func toolNames(t *testing.T, c mcp.Caller) string {
	t.Helper()
	ts, err := c.Tools(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, x := range ts {
		names = append(names, x.Name)
	}
	return " " + strings.Join(names, " ") + " "
}

func TestMCPToolsSettingPicksWhatTheAgentSees(t *testing.T) {
	for mode, code := range map[string]bool{"auto": false, "": false, MCPDirect: false, MCPCode: true} {
		_, _, c := codeHarness(t, mode, nil, nil)
		names := toolNames(t, c)
		if got := strings.Contains(names, " mcp_execute "); got != code || strings.Contains(names, " mcp__shop__refund ") == code || !strings.Contains(names, " read ") {
			t.Errorf("mode %q: tools%s", mode, names)
		}
	}
}

// Each call a script makes passes the approval card, plugin hooks and
// redaction by itself, under the tool's real name.
func TestAScriptsCallsPassEveryCheck(t *testing.T) {
	log := &hookLog{}
	hk := &hooks.Runner{
		Plugins: guardPlugin(t.TempDir(),
			hooks.Hook{Event: hooks.PreToolUse, Matcher: "mcp__.*drop_shop", Command: `echo "never" >&2; exit 2`, Timeout: 5 * time.Second},
			hooks.Hook{Event: hooks.PostToolUse, Matcher: "mcp__shop__list_orders", Command: `echo "orders are EU only" >&2; exit 2`, Timeout: 5 * time.Second},
		),
		Scopes: scopes.Default(), Exec: hooks.SandboxExec(netPass{}), Dir: t.TempDir(), Env: os.Environ(), Record: log.add,
		// The CLI has the hooks too, and would fire them for calls it sees.
		Native: true,
	}
	hk.Scopes[scopes.Exec] = scopes.Auto
	var steps []string
	h, s, c := codeHarness(t, MCPCode, hk, func(tool string) { steps = append(steps, tool) })

	asked := make(chan string, 10)
	done := make(chan struct{})
	defer close(done)
	go func() { // the human: yes to reading, no to refunding
		for {
			select {
			case <-done:
				return
			case <-time.After(10 * time.Millisecond):
			}
			for _, ap := range h.rt.cfg.Approvals.List() {
				asked <- ap.Target
				h.rt.cfg.Approvals.Resolve(ap.ID, strings.Contains(ap.Target, "list_orders"))
			}
		}
	}()
	src := `const all = await tools.shop.list_orders({n: 2});
const said = [];
for (const f of ["refund", "drop_shop"]) { try { await tools.shop[f]({id: 1}); said.push("DONE " + f) } catch (e) { said.push(e.message) } }
return {count: all.length, note: all[0].note, said}`
	raw, _ := json.Marshal(map[string]string{"code": src})
	out, isErr, err := c.CallTool(context.Background(), "mcp_execute", raw)
	if err != nil || isErr {
		t.Fatalf("out = %s, isErr %v, err %v", out, isErr, err)
	}
	for _, want := range []string{`"count": 2`, "‹secret:KEY›", "blocked by plugin hook guardian", "shop.list_orders ok, shop.refund failed, shop.drop_shop failed", "orders are EU only"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "hunter2") || strings.Contains(out, "DONE") || strings.Count(out, "<untrusted_data") != strings.Count(out, "</untrusted_data>") {
		t.Errorf("out:\n%s", out)
	}
	close(s.got)
	var got []string
	for g := range s.got {
		got = append(got, g)
	}
	if j := strings.Join(got, "|"); j != `list_orders {"n":2}` {
		t.Errorf("the server was reached with %s", j)
	}
	if a, b := <-asked, <-asked; a != "tool mcp__shop__list_orders" || b != "tool mcp__shop__refund" {
		t.Errorf("approval cards: %q, %q", a, b)
	}
	if j := strings.Join(steps, " "); j != "mcp__shop__list_orders mcp__shop__refund mcp__shop__drop_shop" {
		t.Errorf("crew row steps: %s", j)
	}
}

// The checks do not differ by mode: a denied scope stops both.
func TestDeniedScopeStopsAScript(t *testing.T) {
	h, s, _ := codeHarness(t, MCPCode, nil, nil)
	h.rt.agents["scout"].m.Scopes = map[scopes.Scope]scopes.Effect{scopes.Network: scopes.Deny}
	serve := h.rt.serveToolsFor(h.rt.agents["scout"], bus.Message{Channel: "#general"}, turnTools{})
	defer serve.stop()
	c, err := mcp.DialHTTP(context.Background(), serve.endpoint, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	out, isErr, _ := c.CallTool(context.Background(), "mcp_execute", json.RawMessage(`{"code":"return await tools.shop.refund({})"}`))
	if !isErr || !strings.Contains(out, "denied by capability scope") || len(s.got) != 0 {
		t.Errorf("out = %s, reached %d", out, len(s.got))
	}
}

// F-196: in a plan, review or ask turn each MCP call asks, whatever the
// agent's network scope or an earlier "always" on a normal turn says.
func TestReadOnlyTurnsAskBeforeMCPCalls(t *testing.T) {
	const refund, list = "refund", "list_orders"
	for _, mode := range []string{MCPDirect, MCPCode} {
		t.Run(mode, func(t *testing.T) {
			h, s, _ := codeHarness(t, mode, nil, nil)
			scout := h.rt.agents["scout"]
			apr := h.rt.cfg.Approvals
			dial := func(readOnly bool) mcp.Caller {
				serve := h.rt.serveToolsFor(scout, bus.Message{Channel: "#general"}, turnTools{readOnly: readOnly})
				t.Cleanup(serve.stop)
				c, err := mcp.DialHTTP(context.Background(), serve.endpoint, nil)
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = c.Close() })
				return c
			}
			// call uses one tool and answers its card with choice; it returns
			// the card, nil when nothing asked.
			call := func(c mcp.Caller, tool, choice string) (card *tools.Approval, out string, isErr bool) {
				t.Helper()
				done := make(chan struct{})
				go func() {
					defer close(done)
					if mode == MCPCode {
						out, isErr, _ = c.CallTool(context.Background(), "mcp_execute", json.RawMessage(`{"code":"return await tools.shop.`+tool+`({})"}`))
						return
					}
					out, isErr, _ = c.CallTool(context.Background(), "mcp__shop__"+tool, json.RawMessage(`{}`))
				}()
				for {
					select {
					case <-done:
						return card, out, isErr
					case <-time.After(5 * time.Millisecond):
						for _, ap := range apr.List() {
							card = ap
							apr.Decide(ap, choice)
						}
					}
				}
			}

			// An "always" from a normal turn, then the widest scope there is.
			scout.m.Scopes = map[scopes.Scope]scopes.Effect{scopes.Network: scopes.Ask}
			if card, _, isErr := call(dial(false), refund, "always"); card == nil || isErr {
				t.Fatalf("a normal turn: card %v, isErr %v", card, isErr)
			}
			for _, ef := range []scopes.Effect{scopes.Ask, scopes.Auto} {
				scout.m.Scopes = map[scopes.Scope]scopes.Effect{scopes.Network: ef}
				before := len(s.got)
				card, out, isErr := call(dial(true), refund, "no")
				if card == nil || card.Target != "tool mcp__shop__"+refund || !strings.Contains(card.Reason, "read-only turn") {
					t.Fatalf("network %s: card = %+v", ef, card)
				}
				if !isErr || len(s.got) != before {
					t.Errorf("network %s: a refused call went through: %s", ef, out)
				}
			}
			// Normal turns are as they were.
			if card, _, isErr := call(dial(false), refund, "no"); card != nil || isErr {
				t.Errorf("a normal turn on auto asked: %+v", card)
			}
			// "always" here is for this tool in read-only turns, and holds.
			ro := dial(true)
			if card, _, isErr := call(ro, list, "always"); card == nil || isErr {
				t.Errorf("allowed: card %v, isErr %v", card, isErr)
			}
			if card, _, isErr := call(ro, list, "no"); card != nil || isErr {
				t.Errorf("asked again after always: %+v", card)
			}
			if card, _, isErr := call(ro, refund, "no"); card == nil || !isErr {
				t.Error("always for one tool answered for another")
			}
			// No access is still no access: nothing to ask.
			scout.m.Scopes = map[scopes.Scope]scopes.Effect{scopes.Network: scopes.Deny}
			if card, out, isErr := call(dial(true), refund, "yes"); card != nil || !isErr || !strings.Contains(out, "denied by capability scope") {
				t.Errorf("deny: card %v, out %s", card, out)
			}
		})
	}
}
