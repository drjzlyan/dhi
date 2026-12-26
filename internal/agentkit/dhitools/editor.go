package dhitools

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/drjzlyan/dhi/internal/mcp"
	"github.com/drjzlyan/dhi/internal/workspace"
)

// EditorAPI is the app-owned seam the runtime calls for editor tools
// (ADR-0023): the runtime asks, the app routes to the editor surface on
// its own loop. A nil seam makes every editor tool refuse by name.
// Paths are VPaths (member/rel), never absolute.
type EditorAPI interface {
	Open(ctx context.Context, paths []string) error
	Reveal(ctx context.Context, path string) error
	// Apply replaces exact text in a file: through the live buffer when
	// the file is open (one undo step), else the file on disk. The seam
	// refuses absent/ambiguous matches unless all.
	Apply(ctx context.Context, path, old, new string, all bool) error
	// LSP serves one language-server verb (hover|definition|references|
	// rename|code_action) at a 0-based position, returning text. rename
	// applies a WorkspaceEdit; code_action lists actions.
	LSP(ctx context.Context, op, path string, line, col int, arg string) (string, error)
}

// PairAPI is the optional pair-programming extension of EditorAPI
// (F-038). The app's bridge implements both; fakes that only implement
// EditorAPI simply make the pairing tools refuse by name.
type PairAPI interface {
	// Context describes the human's active file, cursor, selection,
	// nearby lines and diagnostics.
	Context(ctx context.Context) (string, error)
	// Propose queues a suggested replacement for the human's review.
	Propose(ctx context.Context, path, old, new, note, from string) error
}

// DebugAPI is the optional debugger extension of EditorAPI (F-039): a
// read-only view of the human's debug session.
type DebugAPI interface {
	DebugState(ctx context.Context) (string, error)
}

func (d Deps) pairAPI() (PairAPI, error) {
	if d.Editor == nil {
		return nil, fmt.Errorf("editor unavailable (no editor surface this session)")
	}
	p, ok := d.Editor.(PairAPI)
	if !ok {
		return nil, fmt.Errorf("editor does not support pair programming")
	}
	return p, nil
}

// editable refuses a path the editor must not open for an agent: it would
// show or change a file outside the workspace (ADR-0056). The editor works
// on the shared checkout, so a task's own worktree does not apply here.
func (d Deps) editable(p string) error {
	v, err := workspace.ParseVPath(strings.TrimSpace(p))
	if err != nil {
		return err
	}
	abs, err := d.WS.Resolve(v)
	if err != nil {
		return err
	}
	_, err = d.reachable(p, abs)
	return err
}

// editorTools is the editor navigation surface (F-030 P1, ADR-0023).
// apply-edit and the LSP verbs land on the same seam next.
func (d Deps) editorTools() []tool {
	if d.WS == nil {
		return nil
	}
	return []tool{
		{
			info: mcp.ToolInfo{
				Name:        "editor_open",
				Description: "Open files in the editor (reveal + focus). Args: {\"paths\":[\"<member>/<rel>\", ...]}.",
				InputSchema: json.RawMessage(`{"type":"object","required":["paths"],"properties":{"paths":{"type":"array","items":{"type":"string"}}},"additionalProperties":false}`),
			},
			parse: func(raw json.RawMessage) (any, error) {
				var a struct {
					Paths []string `json:"paths"`
				}
				if err := args(raw, &a); err != nil {
					return nil, err
				}
				var clean []string
				for _, p := range a.Paths {
					if p = strings.TrimSpace(p); p != "" {
						clean = append(clean, p)
					}
				}
				if len(clean) == 0 {
					return nil, fmt.Errorf("at least one path is required")
				}
				for _, p := range clean {
					if err := d.editable(p); err != nil {
						return nil, err
					}
				}
				return clean, nil
			},
			exec: func(ctx context.Context, dec any) (string, error) {
				if d.Editor == nil {
					return "", fmt.Errorf("editor unavailable (no editor surface this session)")
				}
				paths := dec.([]string)
				if err := d.Editor.Open(ctx, paths); err != nil {
					return "", err
				}
				return fmt.Sprintf("opened %d path(s)", len(paths)), nil
			},
		},
		{
			info: mcp.ToolInfo{
				Name:        "editor_reveal",
				Description: "Reveal a file in the editor without changing focus intent. Args: {\"path\": \"<member>/<rel>\"}.",
				InputSchema: json.RawMessage(`{"type":"object","required":["path"],"properties":{"path":{"type":"string"}},"additionalProperties":false}`),
			},
			parse: func(raw json.RawMessage) (any, error) {
				var a struct {
					Path string `json:"path"`
				}
				if err := args(raw, &a); err != nil {
					return nil, err
				}
				p := strings.TrimSpace(a.Path)
				if p == "" {
					return nil, fmt.Errorf("path is required")
				}
				return p, d.editable(p)
			},
			exec: func(ctx context.Context, dec any) (string, error) {
				if d.Editor == nil {
					return "", fmt.Errorf("editor unavailable (no editor surface this session)")
				}
				if err := d.Editor.Reveal(ctx, dec.(string)); err != nil {
					return "", err
				}
				return "revealed " + dec.(string), nil
			},
		},
		{
			info: mcp.ToolInfo{
				Name:        "editor_context",
				Description: "See what the human is looking at: active file, cursor, selection, nearby lines and diagnostics (0-based positions). Use this before suggesting changes while pairing. Args: {}.",
				InputSchema: json.RawMessage(`{"type":"object","properties":{},"additionalProperties":false}`),
			},
			parse: func(raw json.RawMessage) (any, error) {
				var a struct{}
				if err := args(raw, &a); err != nil {
					return nil, err
				}
				return a, nil
			},
			exec: func(ctx context.Context, dec any) (string, error) {
				p, err := d.pairAPI()
				if err != nil {
					return "", err
				}
				return p.Context(ctx)
			},
		},
		{
			info: mcp.ToolInfo{
				Name:        "debug_state",
				Description: "Read the human's debug session: whether the program is stopped, the call stack, local variables and recent output. Read-only. Args: {}.",
				InputSchema: json.RawMessage(`{"type":"object","properties":{},"additionalProperties":false}`),
			},
			parse: func(raw json.RawMessage) (any, error) {
				var a struct{}
				if err := args(raw, &a); err != nil {
					return nil, err
				}
				return a, nil
			},
			exec: func(ctx context.Context, dec any) (string, error) {
				if d.Editor == nil {
					return "", fmt.Errorf("editor unavailable (no editor surface this session)")
				}
				dbg, ok := d.Editor.(DebugAPI)
				if !ok {
					return "", fmt.Errorf("editor does not expose a debugger")
				}
				return dbg.DebugState(ctx)
			},
		},
		{
			info: mcp.ToolInfo{
				Name:        "editor_propose_edit",
				Description: "Suggest a code change for the human to review (shown as a diff; they accept or reject). Prefer this over editor_apply_edit while pairing. Args: {\"path\": \"<member>/<rel>\", \"old\": \"exact text, must occur once\", \"new\": \"replacement\", \"note\": \"why\"}.",
				InputSchema: json.RawMessage(`{"type":"object","required":["path","old","new"],"properties":{"path":{"type":"string"},"old":{"type":"string"},"new":{"type":"string"},"note":{"type":"string"}},"additionalProperties":false}`),
			},
			parse: func(raw json.RawMessage) (any, error) {
				var a proposePlan
				if err := args(raw, &a); err != nil {
					return nil, err
				}
				if strings.TrimSpace(a.Path) == "" {
					return nil, fmt.Errorf("path is required")
				}
				if a.Old == "" {
					return nil, fmt.Errorf("old text is required")
				}
				return a, d.editable(a.Path)
			},
			exec: func(ctx context.Context, dec any) (string, error) {
				p, err := d.pairAPI()
				if err != nil {
					return "", err
				}
				a := dec.(proposePlan)
				from := ""
				if d.Agent != nil {
					from = d.Agent.ID
				}
				if err := p.Propose(ctx, a.Path, a.Old, a.New, a.Note, from); err != nil {
					return "", err
				}
				return "proposal queued for " + a.Path + "; the human will accept or reject it", nil
			},
		},
		{
			info: mcp.ToolInfo{
				Name:        "editor_apply_edit",
				Description: "Replace exact text in a file through the editor (live buffer when open, one undo step). Args: {\"path\": \"<member>/<rel>\", \"old\": \"...\", \"new\": \"...\", \"replace_all\": false}. Refuses absent/ambiguous matches. Mutating: crosses approvals.",
				InputSchema: json.RawMessage(`{"type":"object","required":["path","old","new"],"properties":{"path":{"type":"string"},"old":{"type":"string"},"new":{"type":"string"},"replace_all":{"type":"boolean"}},"additionalProperties":false}`),
			},
			parse: func(raw json.RawMessage) (any, error) {
				var a struct {
					Path       string `json:"path"`
					Old        string `json:"old"`
					New        string `json:"new"`
					ReplaceAll bool   `json:"replace_all"`
				}
				if err := args(raw, &a); err != nil {
					return nil, err
				}
				if strings.TrimSpace(a.Path) == "" {
					return nil, fmt.Errorf("path is required")
				}
				if a.Old == "" {
					return nil, fmt.Errorf("old text is required")
				}
				return applyPlan{path: a.Path, old: a.Old, new: a.New, all: a.ReplaceAll}, d.editable(a.Path)
			},
			exec: func(ctx context.Context, dec any) (string, error) {
				if d.Editor == nil {
					return "", fmt.Errorf("editor unavailable (no editor surface this session)")
				}
				p := dec.(applyPlan)
				if err := d.editable(p.path); err != nil { // the card may have waited
					return "", err
				}
				if err := d.Editor.Apply(ctx, p.path, p.old, p.new, p.all); err != nil {
					return "", err
				}
				return "applied edit to " + p.path, nil
			},
		},
	}
}

type proposePlan struct {
	Path string `json:"path"`
	Old  string `json:"old"`
	New  string `json:"new"`
	Note string `json:"note"`
}

type applyPlan struct {
	path, old, new string
	all            bool
}

type lspPlan struct {
	op, path  string
	line, col int
	arg       string
}

// lspSpecs are the language-server tools served on the ADR-0023 seam.
var lspSpecs = []struct {
	name, op, desc string
	needsArg       bool
}{
	{"lsp_hover", "hover", "Hover documentation at a position. Args: {\"path\",\"line\",\"col\"} (0-based).", false},
	{"lsp_definition", "definition", "Go-to-definition. Args: {\"path\",\"line\",\"col\"}.", false},
	{"lsp_references", "references", "Find references. Args: {\"path\",\"line\",\"col\"}.", false},
	{"lsp_rename", "rename", "Rename the symbol at a position (applies a WorkspaceEdit). Args: {\"path\",\"line\",\"col\",\"new_name\"}. Mutating: crosses approvals.", true},
	{"lsp_code_action", "code_action", "List code actions at a position. Args: {\"path\",\"line\",\"col\"}.", false},
}

func (d Deps) lspTools() []tool {
	if d.WS == nil {
		return nil
	}
	out := make([]tool, 0, len(lspSpecs))
	for _, spec := range lspSpecs {
		spec := spec
		out = append(out, tool{
			info: mcp.ToolInfo{
				Name:        spec.name,
				Description: spec.desc,
				InputSchema: json.RawMessage(`{"type":"object","required":["path","line","col"],"properties":{"path":{"type":"string"},"line":{"type":"integer"},"col":{"type":"integer"},"new_name":{"type":"string"}},"additionalProperties":false}`),
			},
			parse: func(raw json.RawMessage) (any, error) {
				var a struct {
					Path    string `json:"path"`
					Line    int    `json:"line"`
					Col     int    `json:"col"`
					NewName string `json:"new_name"`
				}
				if err := args(raw, &a); err != nil {
					return nil, err
				}
				if strings.TrimSpace(a.Path) == "" {
					return nil, fmt.Errorf("path is required")
				}
				if a.Line < 0 || a.Col < 0 {
					return nil, fmt.Errorf("line and col must be >= 0")
				}
				if spec.needsArg && strings.TrimSpace(a.NewName) == "" {
					return nil, fmt.Errorf("new_name is required for %s", spec.op)
				}
				return lspPlan{op: spec.op, path: a.Path, line: a.Line, col: a.Col, arg: a.NewName}, d.editable(a.Path)
			},
			exec: func(ctx context.Context, dec any) (string, error) {
				if d.Editor == nil {
					return "", fmt.Errorf("editor unavailable (no editor surface this session)")
				}
				p := dec.(lspPlan)
				if err := d.editable(p.path); err != nil { // the card may have waited
					return "", err
				}
				text, err := d.Editor.LSP(ctx, p.op, p.path, p.line, p.col, p.arg)
				if err != nil {
					return "", err
				}
				if strings.TrimSpace(text) == "" {
					return "(no result)", nil
				}
				return text, nil
			},
		})
	}
	return out
}
