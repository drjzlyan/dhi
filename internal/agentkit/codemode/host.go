package codemode

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strings"
	"time"

	"github.com/drjzlyan/dhi/internal/agentkit/hooks"
	"github.com/drjzlyan/dhi/internal/agentkit/knowledge"
	"github.com/drjzlyan/dhi/internal/agentkit/untrusted"
	"github.com/drjzlyan/dhi/internal/mcp"
)

// The two tools served instead of the bridged ones.
const (
	SearchTool  = "mcp_search"
	ExecuteTool = "mcp_execute"
)

const (
	prefix    = "mcp__"
	sourceMax = 32 << 10
	callsMax  = 50
	// replyMax bounds one tool result handed to a script; a larger one is
	// an error the script can react to, never a silent cut of JSON.
	replyMax = 8 << 20
	// silence is how long the worker may say nothing while it is its turn:
	// past its own limit it is stuck inside a built-in, so it is killed.
	silence = scriptTime + 3*time.Second
	// AutoThreshold is the size of the bridged schemas, in characters,
	// from which "auto" uses code mode: about 5,000 tokens.
	AutoThreshold = 20000
)

// Large reports whether tools' schemas are big enough for "auto".
func Large(tools []mcp.ToolInfo) bool {
	n := 0
	for _, t := range tools {
		n += len(t.Name) + len(t.Description) + len(t.InputSchema)
	}
	return n >= AutoThreshold
}

// Handler serves search and execute over Inner, the bridged tools with
// every per-call check already around them.
type Handler struct {
	Inner mcp.Handler
	// OnCall hears each call a script makes, before it runs (nil = none).
	OnCall func(tool string)
	// exe is the binary to start as the worker; "" = this one.
	exe string
}

var _ mcp.Handler = (*Handler)(nil)

// ProtocolVersion implements mcp.Handler.
func (h *Handler) ProtocolVersion() string { return mcp.ProtocolVersion }

// ServerInfo implements mcp.Handler.
func (h *Handler) ServerInfo() (string, string) { return "dhi-codemode", "1" }

// Serves reports a tool name this handler answers.
func Serves(name string) bool { return name == SearchTool || name == ExecuteTool }

func split(full string) (server, tool string) {
	server, tool, _ = strings.Cut(strings.TrimPrefix(full, prefix), "__")
	return server, tool
}

// servers is "stripe (24 tools), github (41 tools)".
func (h *Handler) servers() string {
	n, order := map[string]int{}, []string{}
	for _, t := range h.Inner.Tools() {
		s, _ := split(t.Name)
		if n[s] == 0 {
			order = append(order, s)
		}
		n[s]++
	}
	sort.Strings(order)
	for i, s := range order {
		order[i] = fmt.Sprintf("%s (%d tools)", s, n[s])
	}
	return strings.Join(order, ", ")
}

// Tools implements mcp.Handler.
func (h *Handler) Tools() []mcp.ToolInfo {
	return []mcp.ToolInfo{{
		Name: SearchTool,
		Description: "Find tools on the connected MCP servers: " + h.servers() + ". Returns the best matches with their arguments, " +
			"ready to call from " + ExecuteTool + ". Search first; do not guess names or arguments.",
		InputSchema: json.RawMessage(`{"type":"object","required":["query"],"properties":{"query":{"type":"string","description":"what you want to do, in words"},"server":{"type":"string","description":"only this server"},"limit":{"type":"integer","minimum":1,"maximum":20}},"additionalProperties":false}`),
	}, {
		Name: ExecuteTool,
		Description: "Run JavaScript that calls the connected MCP servers' tools: `const r = await tools.github.list_issues({repo:\"api\"}); " +
			"return r.filter(i => i.open).map(i => i.title)`. The code is the body of an async function; return what you need and nothing more. " +
			"Do several calls, loops and filtering in one script. Results that are JSON arrive as values; a failing tool throws. " +
			"There is no file, network, timer or module access. Each call still needs the permissions it would need by itself. " +
			"The reply lists the calls made: if a script fails part way, do not repeat the ones that changed something.",
		InputSchema: json.RawMessage(`{"type":"object","required":["code"],"properties":{"code":{"type":"string"}},"additionalProperties":false}`),
	}}
}

// CallTool implements mcp.Handler.
func (h *Handler) CallTool(ctx context.Context, name string, raw json.RawMessage) (string, bool, error) {
	if strings.HasPrefix(name, prefix) {
		return "call " + name + " from a script: use " + ExecuteTool, true, nil
	}
	var a struct {
		Query  string `json:"query"`
		Server string `json:"server"`
		Limit  int    `json:"limit"`
		Code   string `json:"code"`
	}
	if err := json.Unmarshal(raw, &a); err != nil {
		return "bad arguments: " + err.Error(), true, nil
	}
	switch name {
	case SearchTool:
		return h.search(a.Query, a.Server, a.Limit)
	case ExecuteTool:
		return h.execute(ctx, a.Code)
	}
	return "unknown tool " + name, true, nil
}

func (h *Handler) search(query, server string, limit int) (string, bool, error) {
	if limit <= 0 {
		limit = 5
	}
	limit = min(limit, 20)
	var ts []mcp.ToolInfo
	for _, t := range h.Inner.Tools() {
		if s, _ := split(t.Name); server == "" || s == server {
			ts = append(ts, t)
		}
	}
	if len(ts) == 0 {
		return fmt.Sprintf("no server %q; connected: %s", server, h.servers()), true, nil
	}
	docs := make([]string, len(ts))
	for i, t := range ts {
		s, n := split(t.Name)
		docs[i] = s + " " + n + " " + n + " " + t.Description
	}
	score := knowledge.Similarity(docs, query)
	order := make([]int, len(ts))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(i, j int) bool { return score[order[i]] > score[order[j]] })
	var b, rest strings.Builder
	shown := 0
	for _, i := range order {
		s, n := split(ts[i].Name)
		if shown < limit && score[i] > 0 {
			shown++
			fmt.Fprintf(&b, "%s\n  %s\n  arguments: %s\n\n", callExpr(s, n), oneLine(ts[i].Description, 600), compact(ts[i].InputSchema))
		} else if rest.Len() < 2000 {
			rest.WriteString(" " + s + "." + n)
		}
	}
	out := b.String()
	if shown == 0 {
		out = "Nothing matches those words.\n\n"
	}
	if rest.Len() > 0 {
		out += "Other tools (search a name for its arguments):" + rest.String()
	}
	// Names, descriptions and schemas are the servers' text (F-122).
	return untrusted.Wrap("mcp-catalog", out), false, nil
}

// callExpr is how a script calls the tool.
func callExpr(server, tool string) string {
	part := func(s string) string {
		for i, r := range s {
			if r != '_' && r != '$' && (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (i == 0 || r < '0' || r > '9') {
				return fmt.Sprintf("[%q]", s)
			}
		}
		return "." + s
	}
	return "await tools" + part(server) + part(tool) + "(args)"
}

func compact(schema json.RawMessage) string {
	if len(schema) == 0 {
		return "{}"
	}
	return oneLine(string(schema), 6000)
}

func oneLine(s string, n int) string {
	r := []rune(strings.Join(strings.Fields(s), " "))
	if len(r) > n {
		return string(r[:n]) + "…"
	}
	return string(r)
}

// made is one call a script made and how it ended.
type made struct {
	tool string
	bad  bool
}

func (h *Handler) execute(ctx context.Context, code string) (string, bool, error) {
	switch {
	case strings.TrimSpace(code) == "":
		return "code is required", true, nil
	case len(code) > sourceMax:
		return fmt.Sprintf("the script is %d characters; the limit is %d", len(code), sourceMax), true, nil
	}
	var calls []made
	var notes []string // what plugin hooks said about the calls, for the agent
	res := h.spawn(hooks.WithNotes(ctx, func(s string) { notes = append(notes, s) }), code, &calls)
	var b strings.Builder
	if res.Error != "" {
		b.WriteString("The script failed: " + res.Error + "\n")
	}
	if res.Output != "" {
		b.WriteString(res.Output + "\n")
	} else if res.Error == "" {
		b.WriteString("The script returned nothing.\n")
	}
	if res.Logs != "" {
		b.WriteString("\nlog:\n" + res.Logs)
	}
	servers := map[string]bool{}
	for _, c := range calls {
		s, _ := split(c.tool)
		servers[s] = true
	}
	src := make([]string, 0, len(servers))
	for s := range servers {
		src = append(src, s)
	}
	sort.Strings(src)
	return untrusted.Wrap("mcp:"+strings.Join(src, ","), b.String()) + "\n" + strings.Join(append([]string{callList(calls)}, notes...), "\n"), res.Error != "", nil
}

// callList is DHI's own account of what ran, outside the fence.
func callList(calls []made) string {
	if len(calls) == 0 {
		return "Calls made: none."
	}
	parts := make([]string, len(calls))
	for i, c := range calls {
		s, n := split(c.tool)
		parts[i] = s + "." + plainName(n) + " ok"
		if c.bad {
			parts[i] = s + "." + plainName(n) + " failed"
		}
	}
	return "Calls made, in order: " + strings.Join(parts, ", ") + "."
}

// plainName keeps a server's tool name from reading as anything else
// outside the fence: ordinary names pass, others are quoted and cut.
func plainName(n string) string {
	if i := strings.IndexFunc(n, func(r rune) bool {
		return r != '_' && r != '-' && r != '.' && (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9')
	}); i < 0 && len(n) <= 64 {
		return n
	}
	return fmt.Sprintf("%q", oneLine(n, 64))
}

// spawn runs code in a worker and answers its calls.
func (h *Handler) spawn(ctx context.Context, code string, calls *[]made) outcome {
	unavailable := func(err error) outcome {
		return outcome{Error: "the script runner could not start (" + err.Error() + "); nothing ran. The human can set MCP tools to \"direct\" in Settings → CONFIG"}
	}
	exe := h.exe
	if exe == "" {
		var err error
		if exe, err = os.Executable(); err != nil {
			return unavailable(err)
		}
	}
	dir, err := os.MkdirTemp("", "dhi-script-*")
	if err != nil {
		return unavailable(err)
	}
	defer func() { _ = os.RemoveAll(dir) }()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe)
	cmd.Args = []string{workerName}
	cmd.Env = []string{} // no credential, path or setting reaches the script
	cmd.Dir = dir
	in, err := cmd.StdinPipe()
	if err != nil {
		return unavailable(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return unavailable(err)
	}
	if err := cmd.Start(); err != nil {
		return unavailable(err)
	}
	defer func() { cancel(); _ = cmd.Wait() }()

	allowed := map[string]bool{}
	req := request{Source: code}
	for _, t := range h.Inner.Tools() {
		allowed[t.Name] = true
		req.Tools = append(req.Tools, t.Name)
	}
	enc, dec := json.NewEncoder(in), json.NewDecoder(out)
	if err := enc.Encode(req); err != nil {
		return unavailable(err)
	}
	for {
		var m fromWorker
		stuck := time.AfterFunc(silence, cancel)
		err := dec.Decode(&m)
		if !stuck.Stop() {
			return outcome{Error: errTime.Error()}
		}
		switch {
		case ctx.Err() != nil:
			return outcome{Error: "the turn was stopped"}
		case err != nil:
			return outcome{Error: "the script runner stopped unexpectedly: " + err.Error()}
		case m.Done != nil:
			return *m.Done
		case m.Call == nil:
			return outcome{Error: "the script runner sent something unexpected"}
		}
		if err := enc.Encode(h.answer(ctx, *m.Call, allowed, calls)); err != nil {
			return outcome{Error: "the script runner stopped unexpectedly: " + err.Error()}
		}
	}
}

// answer makes one call for the script through Inner's full chain.
func (h *Handler) answer(ctx context.Context, c toolCall, allowed map[string]bool, calls *[]made) toolReply {
	// The worker is not trusted: only names it was given are called.
	if !allowed[c.Name] {
		return toolReply{Text: "there is no tool " + c.Name, Error: true}
	}
	if len(*calls) >= callsMax {
		return toolReply{Text: fmt.Sprintf("this script already made %d calls, the most one may make", callsMax), Error: true}
	}
	if h.OnCall != nil {
		h.OnCall(c.Name)
	}
	text, bad, err := h.Inner.CallTool(ctx, c.Name, c.Args)
	if err != nil {
		text, bad = err.Error(), true
	}
	if len(text) > replyMax {
		// The call itself went through; the script must know that.
		text, bad = fmt.Sprintf("the call ran, but its reply is %d MB; ask for less (a limit, a page, a filter)", len(text)>>20), true
		*calls = append(*calls, made{tool: c.Name})
		return toolReply{Text: text, Error: bad}
	}
	*calls = append(*calls, made{tool: c.Name, bad: bad})
	return toolReply{Text: text, Error: bad}
}
