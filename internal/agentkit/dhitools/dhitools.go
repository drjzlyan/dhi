// Package dhitools is the IDE-as-tools surface for agents (F-028,
// ADR-0017): the domain layer rendered as MCP tools. Every tool is
// gated by the agent manifest's `tools` allowlist (a tool absent from
// the list is absent from tools/list — the agent sees what it owns),
// and mutating tools cross tools.Approvals.Ask so the human's y/n
// gates every effect.
//
// The handlers run IN the DHI process: the runtime serves them over a
// per-turn loopback endpoint, so approvals and stores are the same
// instances the TUI uses. Filesystem work stays with the sandboxed
// CLI's own tools; git stays CLI-native.
package dhitools

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/drjzlyan/dhi/internal/agentkit/bus"
	"github.com/drjzlyan/dhi/internal/agentkit/forge"
	"github.com/drjzlyan/dhi/internal/agentkit/knowledge"
	"github.com/drjzlyan/dhi/internal/agentkit/library"
	"github.com/drjzlyan/dhi/internal/agentkit/manifest"
	"github.com/drjzlyan/dhi/internal/agentkit/memory"
	"github.com/drjzlyan/dhi/internal/agentkit/scopes"
	"github.com/drjzlyan/dhi/internal/agentkit/setprop"
	"github.com/drjzlyan/dhi/internal/agentkit/tools"
	"github.com/drjzlyan/dhi/internal/agentkit/untrusted"
	"github.com/drjzlyan/dhi/internal/conventions"
	"github.com/drjzlyan/dhi/internal/gitcore"
	"github.com/drjzlyan/dhi/internal/ideation"
	"github.com/drjzlyan/dhi/internal/mcp"
	"github.com/drjzlyan/dhi/internal/sandbox"
	"github.com/drjzlyan/dhi/internal/search"
	"github.com/drjzlyan/dhi/internal/tasks"
	"github.com/drjzlyan/dhi/internal/workspace"
)

// taskCreateArgs is the strict decode shape of task_create.
type taskCreateArgs struct {
	Slug     string   `json:"slug"`
	Title    string   `json:"title"`
	Assignee string   `json:"assignee"`
	Team     string   `json:"team"`
	Labels   []string `json:"labels"`
	Priority string   `json:"priority"`
	// F-071 decomposition: the card this splits, and cards to finish first.
	Parent    string   `json:"parent"`
	DependsOn []string `json:"depends_on"`
}

// Deps carries the stores one agent's tool surface operates on. The
// instances are the SAME ones the TUI opened (single process, single
// truth). Zero-value store refs simply omit their tools.
type Deps struct {
	Agent     *manifest.Agent // allowlist + agent id
	Tasks     *tasks.Store
	KB        knowledge.KnowledgeStore
	Memory    *memory.Store
	Bus       *bus.Bus
	WS        *workspace.Workspace
	Search    search.Searcher
	Approvals *tools.Approvals
	Git       GitCLI               // git CLI for git_diff; nil refuses the diff tool
	Identity  gitcore.IdentityFunc // commit identity; nil refuses git_commit
	Sessions  *ideation.Store      // ideation read tools; nil omits them
	Run       CommandRunner        // allowlisted command runner; nil refuses `run`
	Editor    EditorAPI            // app-owned editor seam (ADR-0023); nil refuses editor tools
	Scopes    scopes.Set           // capability effects; nil = scopes.Default()
	PR        PRSeam               // opens task PRs (F-020/F-032); nil refuses pr_open
	Skills    *library.Store       // behaviour library; nil refuses skill_run
	// Conventions are the team commit rules (F-042); nil = no extra
	// validation (defaults are permissive). It is a Source, read at the
	// moment of each commit / file write / PR, so an edit to the
	// conventions file governs the running crew (F-052).
	Conventions conventions.Source
	// ConvVars gives the template symbols ({ticket}, {slug}, {title}, …)
	// for a branch, so commits and PRs are checked against the task's own
	// values (F-182); nil = only the template's shape is checked.
	ConvVars func(branch string) map[string]string

	// Gate enforces the active feature workflow (F-031) at a seam: it
	// returns the refusal reasons for acting on seam ("git:commit",
	// "pr", …), or nil when the action is allowed. nil disables workflow
	// enforcement for this turn.
	Gate func(seam string) []string
	// OnRun observes an allowlisted `run` outcome so the workflow can
	// learn that the declared test command passed (tests-before-PR).
	// nil = no observation.
	OnRun func(argv []string, err error)

	// Channel/Thread are the trigger context: channel_read/post
	// default to the thread the turn started from.
	Channel string
	Thread  int64

	// Relay re-enters runtime dispatch for a message this agent posted
	// (F-036), so a channel_post @mention wakes its addressee. nil = the
	// post lands on the bus without routing.
	Relay func(bus.Message)

	// Workdir is the turn's working directory (the task worktree when the
	// trigger is bound to one, else the workspace root). The git tools
	// operate here.
	Workdir string

	// Envelope is the autonomy envelope (F-067, ADR-0032): the absolute
	// task worktree this turn works in, inside which an Ask effect for
	// run / git_commit / write / patch becomes Auto — the human approved
	// the task, not each keystroke of it. EnvelopeTask is the bound card,
	// whose own comments and status updates are covered too. "" = off
	// (chat turns, autonomy = "ask"). Deny is never lifted, and push,
	// PR, network and admin are never covered.
	Envelope     string
	EnvelopeTask string

	// PlanUpdate stores the agent's published plan on its episode
	// (F-067); nil omits plan_update.
	PlanUpdate func([]PlanStep) error
	// OnPR runs after pr_open opened a task's PR(s) (F-071: hand the PR
	// to a reviewer agent). nil = nothing follows.
	OnPR func(slug string, opened []string)
	// SetProps + SettingCheck serve settings_propose (F-070); nil omits it.
	SetProps     *setprop.Store
	SettingCheck SettingCheck
	// Forge holds agent-made tools (F-069): tool_propose plus every
	// approved custom__<name>. nil = neither.
	Forge *forge.Store
	// LessonRecord stores a lesson the agent is sure of (F-068); scope is
	// "private" or "user". nil omits lesson_record.
	LessonRecord func(text, scope string, tags []string) (string, error)
	// Recall searches everything the agent knows (F-192).
	Recall func(query string, limit int) (string, error)
	// WorkBranch moves a chat turn's work onto its own card, convention
	// branch and worktree (F-086); nil = no work_branch tool.
	WorkBranch func(ctx context.Context, slug, title, member string, carry bool, fill map[string]string) (string, error)
	// Access asks the human for sandbox access the agent lacks (F-087):
	// write to a path, network, or running commands; nil = no tool.
	Access func(ctx context.Context, kind, target, reason string) (string, error)
	// Secret asks the human for a secret by name (F-089); nil = no tool.
	Secret func(ctx context.Context, name, reason string) (string, error)
	// SkillSearch lists marketplace plugins matching a query and
	// SkillSuggest records a pinned suggestion for the human (F-091);
	// nil = no skill tools.
	SkillSearch  func(query string) ([]SkillHit, error)
	SkillSuggest func(ctx context.Context, entry, reason string) (string, error)
	// ToolSuggest records a program or integration the agent would like
	// (F-217) and returns what installing it would run; nil omits it.
	ToolSuggest func(ctx context.Context, name, reason string) (string, error)
	// SecretEnv is NAME=value for each secret the agent was granted; it
	// is added to `run` and skill scripts only (F-089).
	SecretEnv func() []string
	// MemberRoots overrides where a member's vpaths resolve (F-067): on a
	// task turn, member → the task worktree, so DHI's file tools act on
	// the task branch exactly like the CLI's native tools in the same
	// cwd — never split between the branch and the shared checkout.
	MemberRoots map[string]string
}

// envelopeCovers reports whether the autonomy envelope lets this call
// skip an Ask.
func (d Deps) envelopeCovers(name string, decoded any) bool {
	if d.Envelope == "" {
		return false
	}
	if strings.HasPrefix(name, forge.Prefix) {
		// Forged tools run their steps in Workdir, like run.
		return filepath.Clean(d.Workdir) == filepath.Clean(d.Envelope)
	}
	// Write targets are real paths; the envelope may be reached by a link.
	area := d.Envelope
	if r, err := filepath.EvalSymlinks(area); err == nil {
		area = r
	}
	switch name {
	case "run", "git_commit":
		// Both act in Workdir; the runtime sets it to the envelope.
		return filepath.Clean(d.Workdir) == filepath.Clean(d.Envelope)
	case "write":
		p, ok := decoded.(writePlan)
		return ok && within(area, p.at.Abs())
	case "patch":
		p, ok := decoded.(patchPlan)
		return ok && within(area, p.at.Abs())
	case "task_comment", "task_status":
		return d.EnvelopeTask != "" && slugOf(decoded) == d.EnvelopeTask
	}
	return false
}

// within reports whether path lies inside dir (or is dir).
func within(dir, path string) bool {
	rel, err := filepath.Rel(filepath.Clean(dir), filepath.Clean(path))
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

// slugOf reads the "slug" argument of a decoded task tool call.
func slugOf(decoded any) string {
	b, err := json.Marshal(decoded)
	if err != nil {
		return ""
	}
	var a struct {
		Slug string `json:"slug"`
	}
	_ = json.Unmarshal(b, &a)
	return strings.TrimSpace(a.Slug)
}

// checkGate returns the active workflow's refusal reasons for acting on
// seam (nil when no workflow is enforced this turn).
func (d Deps) checkGate(seam string) []string {
	if d.Gate == nil {
		return nil
	}
	return d.Gate(seam)
}

// prArgs are pr_open's arguments.
type prArgs struct {
	Slug  string  `json:"slug"`
	Title string  `json:"title"`
	Base  string  `json:"base"`
	Fill  FillArg `json:"fill"`
}

func dedupeSlots(slots []conventions.Slot) []conventions.Slot {
	var out []conventions.Slot
	seen := map[string]bool{}
	for _, sl := range slots {
		if !seen[sl.Key] {
			seen[sl.Key] = true
			out = append(out, sl)
		}
	}
	return out
}

// PRSeam opens a PR for one member's branch and returns the
// human-readable result (the review service in main). nil refuses
// pr_open by name.
type PRSeam func(ctx context.Context, req PRRequest) (string, error)

// PRRequest is one member's PR: Title is the {title} part of the team's
// pr.title; Fill the agent's text for the AI parts of title and body.
type PRRequest struct {
	Member, Branch, Title, Base string
	Fill                        map[string]string
}

// tool is one served tool's declaration + handler. Args parse in two
// phases: parse runs BEFORE the approval gate so a malformed call is
// refused without parking a pointless human prompt (F-028: the y/n is
// for real effects, never for schema errors); exec runs after.
type tool struct {
	info  mcp.ToolInfo
	parse func(raw json.RawMessage) (any, error)
	exec  func(ctx context.Context, decoded any) (string, error)
	// describe names what the approval card asks for ("push task/x to
	// origin (url)"); nil shows "tool <name>".
	describe func(decoded any) string
}

// servedSlugs is the F-028 IDE-tools surface. The runtime turns serving
// on when an agent's allowlist intersects it; doctor reports capability
// from the same list (one source of truth).
var servedSlugs = []string{
	"read", "write", "patch", "list", "glob",
	"git_status", "git_log", "git_branch", "git_diff", "git_commit", "git_push",
	"ideation_list", "ideation_read", "session_read",
	"artifact_create", "artifact_edit", "propose_session",
	"run", "ask_human", "skill_run",
	"editor_open", "editor_reveal", "editor_apply_edit",
	"lsp_hover", "lsp_definition", "lsp_references", "lsp_rename", "lsp_code_action",
	"code_symbols",
	"task_list", "task_create", "task_status", "task_assign", "task_comment", "pr_open",
	"editor_context", "editor_propose_edit", "debug_state",
	"kb_search", "kb_contribute",
	"memory_append", "memory_read_notes", "memory_write_notes",
	"channel_read", "channel_post",
	"workspace_search",
}

// ServedTools returns the F-028 tool slugs this surface can serve.
func ServedTools() []string {
	out := make([]string, len(servedSlugs))
	copy(out, servedSlugs)
	return out
}

// Serves reports whether name is one of the served IDE tools.
func Serves(name string) bool {
	for _, s := range servedSlugs {
		if s == name {
			return true
		}
	}
	return false
}

// Handler builds the agent's MCP tool surface: only allowlisted tools
// appear. An agent with no served tools yields an empty surface (the
// runtime skips serving entirely in that case).
func (d Deps) Handler() mcp.Handler {
	allow := map[string]bool{}
	for _, t := range d.Agent.Tools {
		allow[t] = true
	}
	var all []tool
	all = append(all, d.fsTools()...)
	all = append(all, d.gitTools()...)
	all = append(all, d.ideationTools()...)
	all = append(all, d.miscTools()...)
	all = append(all, d.editorTools()...)
	all = append(all, d.lspTools()...)
	all = append(all, d.symbolsTools()...)
	all = append(all, d.taskTools()...)
	all = append(all, d.kbTools()...)
	all = append(all, d.memoryTools()...)
	all = append(all, d.channelTools()...)
	all = append(all, d.searchTools()...)
	all = append(all, d.planTools()...)
	all = append(all, d.lessonTools()...)
	all = append(all, d.recallTools()...)
	all = append(all, d.forgeTools()...)
	all = append(all, d.settingTools()...)
	all = append(all, d.projectTools()...)
	all = append(all, d.workTools()...)
	all = append(all, d.accessTools()...)
	all = append(all, d.secretTools()...)
	all = append(all, d.skillTools()...)
	all = append(all, d.toolSuggestTool()...)
	all = append(all, d.activateTool()...)
	for _, s := range harnessSlugs {
		allow[s] = true
	}
	// An agent with skills can load them and run their scripts (ADR-0043);
	// skill_run still refuses a skill that is not the agent's.
	if d.Agent != nil && len(d.Agent.Skills) > 0 {
		allow["skill_activate"], allow["skill_run"] = true, true
	}
	// Approved forged tools are workspace tools the human signed off:
	// served to every agent, gated by their declared scope.
	for _, t := range all {
		if strings.HasPrefix(t.info.Name, forge.Prefix) || t.info.Name == "tool_propose" {
			allow[t.info.Name] = true
		}
	}

	var served []tool
	for _, t := range all {
		if allow[t.info.Name] {
			served = append(served, t)
		}
	}
	return &handler{deps: d, tools: served}
}

// handler implements mcp.Handler.
type handler struct {
	deps  Deps
	tools []tool
}

func (h *handler) ProtocolVersion() string { return mcp.ProtocolVersion }

func (h *handler) ServerInfo() (string, string) {
	return "dhi", "1"
}

func (h *handler) Tools() []mcp.ToolInfo {
	out := make([]mcp.ToolInfo, 0, len(h.tools))
	for _, t := range h.tools {
		out = append(out, t.info)
	}
	return out
}

func (h *handler) CallTool(ctx context.Context, name string, raw json.RawMessage) (string, bool, error) {
	for _, t := range h.tools {
		if t.info.Name != name {
			continue
		}
		decoded, perr := t.parse(raw)
		if perr != nil {
			return perr.Error(), true, nil // schema refusal, no approval spent
		}
		// Capability scope decides enforcement (F-030 P2): deny refuses
		// by name, ask crosses approvals, auto runs. A nil set is the
		// default (reads free, mutations ask, dangerous denied).
		set := h.deps.Scopes
		if set == nil {
			set = scopes.Default()
		}
		sc := scopes.ToolScope(name)
		if csc, ok := h.deps.customScope(name); ok {
			sc = csc // a forged tool runs at its declared scope (F-069)
		}
		eff := set.EffectFor(sc)
		if eff == scopes.Ask && h.deps.envelopeCovers(name, decoded) {
			eff = scopes.Auto
		}
		switch eff {
		case scopes.Deny:
			return "tool " + name + " denied by capability scope (" + string(sc) + ")", true, nil
		case scopes.Ask:
			if h.deps.Approvals == nil {
				return "tool " + name + " unavailable: approvals queue not configured", true, nil
			}
			// The human's y/n: blocks until resolved or ctx ends — the
			// TUI answers through the same queue as every other gated op
			// (F-028 Part A). A denial keeps its named reason.
			target := "tool " + name
			if t.describe != nil {
				target = t.describe(decoded)
			}
			if err := h.deps.Approvals.AskScope(ctx, h.deps.Agent.ID, string(sc), sandbox.OpExec,
				target, "agent-requested DHI tool ("+string(sc)+")"); err != nil {
				return err.Error(), true, nil
			}
		}
		out, err := t.exec(ctx, decoded)
		if err != nil {
			return err.Error(), true, nil // tool-level failure, agent-visible
		}
		return out, false, nil
	}
	return "", false, fmt.Errorf("unknown tool %q", name)
}

// args decodes strict JSON arguments into out (unknown keys refused —
// the strict-data rule applies to tool args too).
func args(raw json.RawMessage, out any) error {
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(out); err != nil {
		return fmt.Errorf("arguments: %w", err)
	}
	return nil
}

// ---------------------------------------------------------------------------
// task tools
// ---------------------------------------------------------------------------

func (d Deps) taskTools() []tool {
	var out []tool
	if d.Tasks == nil {
		return out
	}
	out = append(out, tool{
		info: mcp.ToolInfo{
			Name:        "task_list",
			Description: "List the workspace task cards (kanban). Returns slug, status, title, assignee per card.",
			InputSchema: json.RawMessage(`{"type":"object","properties":{},"additionalProperties":false}`),
		},
		parse: func(raw json.RawMessage) (any, error) { return nil, nil },
		exec: func(ctx context.Context, _ any) (string, error) {
			cards := d.Tasks.List()
			sort.Slice(cards, func(i, j int) bool { return cards[i].Slug < cards[j].Slug })
			var b strings.Builder
			for _, tk := range cards {
				fmt.Fprintf(&b, "%s [%s] %s (assignee: %s)\n",
					tk.Slug, tk.Status, tk.Title, orNone(tk.Assignee))
			}
			if b.Len() == 0 {
				return "(no tasks)\n", nil
			}
			return untrusted.Wrap("tasks", b.String()), nil
		},
	})
	out = append(out, tool{
		info: mcp.ToolInfo{
			Name:        "task_create",
			Description: "Create a task card. Args: {\"slug\": \"short-kebab-id\", \"title\": \"what and why\", optional \"assignee\": \"agent-id\", \"team\": \"team\", \"labels\": [\"x\"], \"priority\": \"low|medium|high|urgent\", \"parent\": \"card it splits\", \"depends_on\": [\"cards to finish first\"]}. The assignee gets the brief (team channel, else a DM) and the card is bound to it; with open dependencies the brief is held and DHI hands it off when they are done.",
			InputSchema: json.RawMessage(`{"type":"object","required":["slug","title"],"properties":{"slug":{"type":"string"},"title":{"type":"string"},"assignee":{"type":"string"},"team":{"type":"string"},"labels":{"type":"array","items":{"type":"string"}},"priority":{"type":"string"},"parent":{"type":"string"},"depends_on":{"type":"array","items":{"type":"string"}}},"additionalProperties":false}`),
		},
		parse: func(raw json.RawMessage) (any, error) {
			var a taskCreateArgs
			if err := args(raw, &a); err != nil {
				return nil, err
			}
			return a, nil
		},
		exec: func(ctx context.Context, dec any) (string, error) {
			a := dec.(taskCreateArgs)
			slug := strings.TrimSpace(a.Slug)
			if err := d.Tasks.Create(slug, strings.TrimSpace(a.Title), strings.TrimSpace(a.Assignee), strings.TrimSpace(a.Team)); err != nil {
				return "", err
			}
			// Each follow-up names itself on failure; the card exists
			// either way, so the refusal says what did not apply.
			if len(a.Labels) > 0 {
				if err := d.Tasks.SetLabels(slug, a.Labels); err != nil {
					return "", fmt.Errorf("created task %s but labels refused: %w", slug, err)
				}
			}
			if a.Priority != "" {
				if err := d.Tasks.SetPriority(slug, tasks.Priority(a.Priority)); err != nil {
					return "", fmt.Errorf("created task %s but priority refused: %w", slug, err)
				}
			}
			// F-071: place the card in its decomposition; open
			// dependencies hold the brief until they are done.
			parent := strings.TrimSpace(a.Parent)
			if parent != "" || len(a.DependsOn) > 0 {
				if err := d.Tasks.SetPlan(slug, parent, a.DependsOn, false); err != nil {
					return "", fmt.Errorf("created task %s but its plan was refused: %w", slug, err)
				}
				if blockers := d.Tasks.Blockers(slug); len(blockers) > 0 {
					if err := d.Tasks.SetPlan(slug, parent, a.DependsOn, true); err != nil {
						return "", err
					}
					return fmt.Sprintf("created task %s; its brief is held until %s are done", slug, strings.Join(blockers, ", ")), nil
				}
			}
			// Hand the brief to the assignee (team channel, else DM) and
			// bind the card to it so the assignee's turn is card-bound
			// (F-036 dispatch; F-067 binding).
			assignee := strings.TrimSpace(a.Assignee)
			if assignee != "" && assignee != bus.Human && d.Bus != nil {
				ch := "dm:" + assignee
				if team := strings.TrimSpace(a.Team); team != "" {
					ch = "#" + team
				}
				posted, err := d.Bus.Post(bus.Message{Channel: ch, Author: d.Agent.ID,
					Text: fmt.Sprintf("@%s new task %s: %s", assignee, slug, strings.TrimSpace(a.Title))})
				if err == nil {
					_ = d.Tasks.BindThread(slug, posted.Channel, posted.ID)
					if d.Relay != nil {
						d.Relay(posted)
					}
				}
			}
			return "created task " + slug, nil
		},
	})
	out = append(out, tool{
		info: mcp.ToolInfo{
			Name:        "task_status",
			Description: "Move a task card to another lane. Args: {\"slug\": \"...\", \"status\": \"backlog|active|in-review|done\"}.",
			InputSchema: json.RawMessage(`{"type":"object","required":["slug","status"],"properties":{"slug":{"type":"string"},"status":{"type":"string"}},"additionalProperties":false}`),
		},
		parse: func(raw json.RawMessage) (any, error) {
			var a struct {
				Slug   string `json:"slug"`
				Status string `json:"status"`
			}
			if err := args(raw, &a); err != nil {
				return nil, err
			}
			return a, nil
		},
		exec: func(ctx context.Context, dec any) (string, error) {
			a := dec.(struct {
				Slug   string `json:"slug"`
				Status string `json:"status"`
			})
			if err := d.Tasks.SetStatusAs(strings.TrimSpace(a.Slug), tasks.Status(a.Status), d.Agent.ID); err != nil {
				return "", err
			}
			return "task " + a.Slug + " → " + a.Status, nil
		},
	})
	out = append(out, tool{
		info: mcp.ToolInfo{
			Name:        "task_comment",
			Description: "Add a durable comment to a task card (progress, findings, blockers, decisions). Args: {\"slug\": \"...\", \"text\": \"...\"}.",
			InputSchema: json.RawMessage(`{"type":"object","required":["slug","text"],"properties":{"slug":{"type":"string"},"text":{"type":"string"}},"additionalProperties":false}`),
		},
		parse: func(raw json.RawMessage) (any, error) {
			var a struct {
				Slug string `json:"slug"`
				Text string `json:"text"`
			}
			if err := args(raw, &a); err != nil {
				return nil, err
			}
			return a, nil
		},
		exec: func(ctx context.Context, dec any) (string, error) {
			a := dec.(struct {
				Slug string `json:"slug"`
				Text string `json:"text"`
			})
			if err := d.Tasks.AddComment(strings.TrimSpace(a.Slug), d.Agent.ID, a.Text); err != nil {
				return "", err
			}
			return "commented on " + a.Slug, nil
		},
	})
	out = append(out, tool{
		info: mcp.ToolInfo{
			Name:        "task_assign",
			Description: "Assign a task card to an agent id (or clear with \"\"). Args: {\"slug\": \"...\", \"assignee\": \"...\"}.",
			InputSchema: json.RawMessage(`{"type":"object","required":["slug","assignee"],"properties":{"slug":{"type":"string"},"assignee":{"type":"string"}},"additionalProperties":false}`),
		},
		parse: func(raw json.RawMessage) (any, error) {
			var a struct {
				Slug     string `json:"slug"`
				Assignee string `json:"assignee"`
			}
			if err := args(raw, &a); err != nil {
				return nil, err
			}
			return a, nil
		},
		exec: func(ctx context.Context, dec any) (string, error) {
			a := dec.(struct {
				Slug     string `json:"slug"`
				Assignee string `json:"assignee"`
			})
			if err := d.Tasks.AssignAs(strings.TrimSpace(a.Slug), strings.TrimSpace(a.Assignee), d.Agent.ID); err != nil {
				return "", err
			}
			return "task " + a.Slug + " assigned to " + orNone(a.Assignee), nil
		},
	})
	out = append(out, tool{
		info: mcp.ToolInfo{
			Name: "pr_open",
			Description: "Open a pull request for a task's changesets (one PR per member branch). Args: {\"slug\": \"...\", \"title\": \"...\", \"base\": \"main\", " +
				"\"fill\": [{\"key\": \"<key>\", \"text\": \"...\"}] for the <…> parts of the team's PR title and description}. DHI writes the rest of the title and description. Mutating: crosses approvals.",
			InputSchema: json.RawMessage(`{"type":"object","required":["slug","title"],"properties":{"slug":{"type":"string"},"title":{"type":"string"},"base":{"type":"string"},"fill":` + fillSchema + `},"additionalProperties":false}`),
		},
		parse: func(raw json.RawMessage) (any, error) {
			var a prArgs
			if err := args(raw, &a); err != nil {
				return nil, err
			}
			// F-182: every AI part of the PR template needs the agent's
			// text before an approval is spent on it.
			if cv := d.conv(); cv != nil {
				var missing []conventions.Slot
				fill := conventions.NormalizeFill(a.Fill)
				for _, sl := range append(conventions.Slots(cv.PR.Title), conventions.Slots(cv.PR.Body)...) {
					if strings.TrimSpace(fill[sl.Key]) == "" {
						missing = append(missing, sl)
					}
				}
				if len(missing) > 0 {
					return nil, fmt.Errorf("conventions: %w", fillHelp(&conventions.MissingAIError{Slots: dedupeSlots(missing)}))
				}
			}
			return a, nil
		},
		exec: func(ctx context.Context, dec any) (string, error) {
			a := dec.(prArgs)
			slug := strings.TrimSpace(a.Slug)
			if d.PR == nil {
				return "", fmt.Errorf("pr_open unavailable: no review seam wired")
			}
			// Workflow gate (F-031): tests-before-PR is a hard block.
			if reasons := d.checkGate("pr"); len(reasons) > 0 {
				return "", fmt.Errorf("workflow blocks PR: %s", strings.Join(reasons, "; "))
			}
			t, ok := d.Tasks.Get(slug)
			if !ok {
				return "", fmt.Errorf("unknown task %q", slug)
			}
			if len(t.ChangeSets) == 0 {
				return "", fmt.Errorf("task %s has no worktree — attach one first", slug)
			}
			var opened, failures []string
			for _, cs := range t.ChangeSets {
				// The review service applies pr.title and pr.body (F-182), the
				// same for this tool, the board and the reviewer.
				res, err := d.PR(ctx, PRRequest{Member: cs.Member, Branch: cs.Branch, Title: a.Title, Base: a.Base, Fill: a.Fill})
				if err != nil {
					failures = append(failures, cs.Member+": "+err.Error())
					continue
				}
				opened = append(opened, cs.Member+": "+res)
			}
			if len(failures) > 0 {
				return strings.Join(opened, "; "), fmt.Errorf("pr_open failed for %s", strings.Join(failures, "; "))
			}
			if d.OnPR != nil {
				d.OnPR(slug, opened) // F-071: a reviewer agent reviews it first
			}
			return strings.Join(opened, "; "), nil
		},
	})
	return out
}

// ---------------------------------------------------------------------------
// knowledge tools
// ---------------------------------------------------------------------------

func (d Deps) kbTools() []tool {
	var out []tool
	if d.KB == nil {
		return out
	}
	out = append(out, tool{
		info: mcp.ToolInfo{
			Name:        "kb_search",
			Description: "Search the workspace knowledge base. Args: {\"query\": \"what to look for\"}.",
			InputSchema: json.RawMessage(`{"type":"object","required":["query"],"properties":{"query":{"type":"string"}},"additionalProperties":false}`),
		},
		parse: func(raw json.RawMessage) (any, error) {
			var a struct {
				Query string `json:"query"`
			}
			if err := args(raw, &a); err != nil {
				return nil, err
			}
			return a, nil
		},
		exec: func(ctx context.Context, dec any) (string, error) {
			a := dec.(struct {
				Query string `json:"query"`
			})
			hits, err := d.KB.Search(ctx, a.Query, 5)
			if err != nil {
				return "", err
			}
			if len(hits) == 0 {
				return "(no knowledge base hits)\n", nil
			}
			var b strings.Builder
			for _, h := range hits {
				fmt.Fprintf(&b, "- %s: %s\n", h.Entry.Title, h.Snippet)
			}
			return untrusted.Wrap("kb", b.String()), nil
		},
	})
	out = append(out, tool{
		info: mcp.ToolInfo{
			Name:        "kb_contribute",
			Description: "Contribute a knowledge base entry (lands in the review queue; the human approves publication). Args: {\"title\": \"...\", \"body\": \"...\", \"tags\": [\"...\"]}.",
			InputSchema: json.RawMessage(`{"type":"object","required":["title","body"],"properties":{"title":{"type":"string"},"body":{"type":"string"},"tags":{"type":"array","items":{"type":"string"}}},"additionalProperties":false}`),
		},
		parse: func(raw json.RawMessage) (any, error) {
			var a struct {
				Title string   `json:"title"`
				Body  string   `json:"body"`
				Tags  []string `json:"tags"`
			}
			if err := args(raw, &a); err != nil {
				return nil, err
			}
			return a, nil
		},
		exec: func(ctx context.Context, dec any) (string, error) {
			a := dec.(struct {
				Title string   `json:"title"`
				Body  string   `json:"body"`
				Tags  []string `json:"tags"`
			})
			status, id, err := d.KB.Contribute(knowledge.Contribution{
				Title: a.Title, Body: a.Body, Tags: a.Tags, Author: d.Agent.ID,
			})
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("contributed %s (%s — the human reviews publication)", id, status), nil
		},
	})
	return out
}

// ---------------------------------------------------------------------------
// memory tools (the agent's own notebook — no approvals by design:
// private state, invisible to collaborators)
// ---------------------------------------------------------------------------

func (d Deps) memoryTools() []tool {
	var out []tool
	if d.Memory == nil {
		return out
	}
	out = append(out, tool{
		info: mcp.ToolInfo{
			Name:        "memory_append",
			Description: "Append a durable lesson to your journal (survives turns; keep it short). Args: {\"text\": \"...\", \"kind\": \"lesson|turn|preference\"}.",
			InputSchema: json.RawMessage(`{"type":"object","required":["text"],"properties":{"text":{"type":"string"},"kind":{"type":"string"}},"additionalProperties":false}`),
		},
		parse: func(raw json.RawMessage) (any, error) {
			var a struct {
				Text string `json:"text"`
				Kind string `json:"kind"`
			}
			if err := args(raw, &a); err != nil {
				return nil, err
			}
			return a, nil
		},
		exec: func(ctx context.Context, dec any) (string, error) {
			a := dec.(struct {
				Text string `json:"text"`
				Kind string `json:"kind"`
			})
			if strings.TrimSpace(a.Kind) == "" {
				a.Kind = "turn"
			}
			if err := d.Memory.Append(d.Agent.ID, a.Kind, a.Text); err != nil {
				return "", err
			}
			return "journaled", nil
		},
	})
	out = append(out, tool{
		info: mcp.ToolInfo{
			Name:        "memory_read_notes",
			Description: "Read your persistent notes file, a page at a time (8000 characters by default). Args: {\"offset\": 0, \"limit\": 8000}.",
			InputSchema: json.RawMessage(`{"type":"object","properties":{"offset":{"type":"integer","minimum":0},"limit":{"type":"integer","minimum":1,"maximum":32000}},"additionalProperties":false}`),
		},
		parse: func(raw json.RawMessage) (any, error) {
			var a struct {
				Offset int `json:"offset"`
				Limit  int `json:"limit"`
			}
			if len(raw) > 0 && string(raw) != "null" {
				if err := args(raw, &a); err != nil {
					return nil, err
				}
			}
			if a.Limit <= 0 {
				a.Limit = 8000
			}
			return [2]int{a.Offset, min(a.Limit, 32000)}, nil
		},
		exec: func(ctx context.Context, dec any) (string, error) {
			notes, err := d.Memory.ReadNotes(d.Agent.ID)
			if err != nil {
				return "", err
			}
			if strings.TrimSpace(notes) == "" {
				return "(notes empty)\n", nil
			}
			return untrusted.Wrap("notes", notesPage(notes, dec.([2]int)[0], dec.([2]int)[1])), nil
		},
	})
	out = append(out, tool{
		info: mcp.ToolInfo{
			Name:        "memory_write_notes",
			Description: "Replace your persistent notes file wholesale. Args: {\"content\": \"full new notes text\"}.",
			InputSchema: json.RawMessage(`{"type":"object","required":["content"],"properties":{"content":{"type":"string"}},"additionalProperties":false}`),
		},
		parse: func(raw json.RawMessage) (any, error) {
			var a struct {
				Content string `json:"content"`
			}
			if err := args(raw, &a); err != nil {
				return nil, err
			}
			return a, nil
		},
		exec: func(ctx context.Context, dec any) (string, error) {
			a := dec.(struct {
				Content string `json:"content"`
			})
			if err := d.Memory.WriteNotes(d.Agent.ID, a.Content); err != nil {
				return "", err
			}
			return "notes written", nil
		},
	})
	return out
}

// ---------------------------------------------------------------------------
// channel tools
// ---------------------------------------------------------------------------

type channelRead struct {
	Channel string `json:"channel"`
	Thread  int64  `json:"thread"`
}

// channelReadWindow is how many of a channel's newest records are looked at.
const channelReadWindow = 4000

func (d Deps) channelTools() []tool {
	var out []tool
	if d.Bus == nil {
		return out
	}
	out = append(out, tool{
		info: mcp.ToolInfo{
			Name:        "channel_read",
			Description: "Read recent messages from a group channel or your own chat with the human (default: the thread that started this turn). Other agents' direct messages are private. Args: {\"channel\": \"#name\" (optional), \"thread\": 12 (optional: a message number, to read its replies)}.",
			InputSchema: json.RawMessage(`{"type":"object","properties":{"channel":{"type":"string"},"thread":{"type":"integer"}},"additionalProperties":false}`),
		},
		parse: func(raw json.RawMessage) (any, error) {
			var a channelRead
			if err := args(raw, &a); err != nil {
				return nil, err
			}
			if a.Channel == "" {
				a.Channel = d.Channel
				if a.Thread == 0 {
					a.Thread = d.Thread
				}
			}
			if !bus.MayRead(d.Agent.ID, a.Channel) {
				return nil, fmt.Errorf("%s is a private chat between the human and %s; ask them in a group channel instead", a.Channel, bus.ChannelLabel(a.Channel))
			}
			return a, nil
		},
		exec: func(ctx context.Context, dec any) (string, error) {
			a := dec.(channelRead)
			ch := a.Channel
			history := slices.DeleteFunc(d.Bus.Recent(ch, a.Thread, channelReadWindow), func(m bus.Message) bool {
				return !bus.Conversational(m)
			})
			if len(history) > 30 {
				history = history[len(history)-30:]
			}
			if len(history) == 0 {
				return "(no messages in " + ch + ")\n", nil
			}
			var b strings.Builder
			for _, m := range history {
				who := m.Author
				if who == bus.Human {
					who = "you (the human)"
				}
				replies := ""
				if n := d.Bus.ReplyCount(ch, m.ID); n > 0 && a.Thread == 0 {
					replies = fmt.Sprintf(" (%d in thread %d)", n, m.ID)
				}
				fmt.Fprintf(&b, "%s%s: %s\n", who, replies, m.Text)
			}
			return untrusted.Wrap("channel "+ch, b.String()), nil
		},
	})
	out = append(out, tool{
		info: mcp.ToolInfo{
			Name:        "channel_post",
			Description: "Post a message to a channel (default: this turn's thread). Args: {\"text\": \"...\", \"channel\": \"...\" (optional)}.",
			InputSchema: json.RawMessage(`{"type":"object","required":["text"],"properties":{"text":{"type":"string"},"channel":{"type":"string"}},"additionalProperties":false}`),
		},
		parse: func(raw json.RawMessage) (any, error) {
			var a struct {
				Text    string `json:"text"`
				Channel string `json:"channel"`
			}
			if err := args(raw, &a); err != nil {
				return nil, err
			}
			return a, nil
		},
		exec: func(ctx context.Context, dec any) (string, error) {
			a := dec.(struct {
				Text    string `json:"text"`
				Channel string `json:"channel"`
			})
			ch := a.Channel
			if ch == "" {
				ch = d.Channel
			}
			thread := d.Thread
			if ch != d.Channel {
				thread = 0 // this turn's thread is not in that channel
			}
			posted, err := d.Bus.Post(bus.Message{
				Channel: ch, Thread: thread, Author: d.Agent.ID, Text: a.Text,
			})
			if err != nil {
				return "", err
			}
			if d.Relay != nil {
				d.Relay(posted)
			}
			return fmt.Sprintf("posted %s to %s", itoa64(posted.ID), ch), nil
		},
	})
	return out
}

// ---------------------------------------------------------------------------
// workspace search
// ---------------------------------------------------------------------------

func (d Deps) searchTools() []tool {
	var out []tool
	if d.Search == nil || d.WS == nil {
		return out
	}
	roots := make([]string, 0, len(d.WS.Members())+1)
	for _, m := range d.WS.Members() {
		roots = append(roots, m.Path)
	}
	roots = append(roots, d.WS.Root+"/.dhi")
	out = append(out, tool{
		info: mcp.ToolInfo{
			Name:        "workspace_search",
			Description: "Search member repos and .dhi for a text pattern (ripgrep). Args: {\"query\": \"pattern\"}.",
			InputSchema: json.RawMessage(`{"type":"object","required":["query"],"properties":{"query":{"type":"string"}},"additionalProperties":false}`),
		},
		parse: func(raw json.RawMessage) (any, error) {
			var a struct {
				Query string `json:"query"`
			}
			if err := args(raw, &a); err != nil {
				return nil, err
			}
			return a, nil
		},
		exec: func(ctx context.Context, dec any) (string, error) {
			a := dec.(struct {
				Query string `json:"query"`
			})
			hits, err := d.Search.Search(ctx, a.Query, roots)
			if err != nil {
				return "", err
			}
			var b strings.Builder
			n := 0
			for h := range hits {
				if d.WS.Private(h.Path) {
					continue
				}
				if n >= 30 {
					fmt.Fprintf(&b, "(more hits omitted)\n")
					break
				}
				fmt.Fprintf(&b, "%s:%d: %s\n", shortenPath(h.Path, d.WS.Root), h.Line, h.Text)
				n++
			}
			if n == 0 {
				return "(no matches)\n", nil
			}
			return b.String(), nil
		},
	})
	return out
}

// ---------------------------------------------------------------------------
// helpers
// ---------------------------------------------------------------------------

func orNone(s string) string {
	if strings.TrimSpace(s) == "" {
		return "none"
	}
	return s
}

func itoa64(v int64) string {
	return fmt.Sprintf("%d", v)
}

// shortenPath renders member-relative paths the way grounding teaches.
func shortenPath(p, root string) string {
	rel, err := filepath.Rel(root, p)
	if err == nil && !strings.HasPrefix(rel, "..") {
		return rel
	}
	return p
}

// conv is the conventions in force right now, or nil for none.
func (d Deps) conv() *conventions.Config {
	if d.Conventions == nil {
		return nil
	}
	return d.Conventions()
}

// notesPage returns one page of the notes (F-078): a large notes file
// never floods the agent's context in one tool result.
func notesPage(notes string, offset, limit int) string {
	r := []rune(notes)
	if offset >= len(r) {
		return fmt.Sprintf("(end of notes: %d characters)\n", len(r))
	}
	end := min(offset+limit, len(r))
	page := string(r[offset:end])
	if end < len(r) {
		page += fmt.Sprintf("\n\n(%d more characters; call memory_read_notes with offset=%d)\n", len(r)-end, end)
	}
	return page
}
