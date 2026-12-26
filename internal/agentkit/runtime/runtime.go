// Package runtime is the agent turn engine: it owns the roster, routes
// bus mentions to the right agent, assembles prompts from channel
// history, and drives each agent through its registered host CLI inside
// the OS sandbox, posting the transcript and final reply back to the
// bus. UIs subscribe to the bus; they never talk to providers directly.
// DHI ships no model engine of its own (ADR-0013): every rostered agent
// thinks through a host CLI.
package runtime

import (
	"context"
	"errors"
	"fmt"
	"github.com/drjzlyan/dhi/internal/agentkit/assign"
	"github.com/drjzlyan/dhi/internal/checkpoint"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"github.com/drjzlyan/dhi/internal/agentkit/budget"
	"github.com/drjzlyan/dhi/internal/agentkit/bus"
	"github.com/drjzlyan/dhi/internal/agentkit/clirun"
	"github.com/drjzlyan/dhi/internal/agentkit/dhitools"
	"github.com/drjzlyan/dhi/internal/agentkit/episode"
	"github.com/drjzlyan/dhi/internal/agentkit/forge"
	"github.com/drjzlyan/dhi/internal/agentkit/hooks"
	"github.com/drjzlyan/dhi/internal/agentkit/knowledge"
	"github.com/drjzlyan/dhi/internal/agentkit/lessons"
	"github.com/drjzlyan/dhi/internal/agentkit/library"
	"github.com/drjzlyan/dhi/internal/agentkit/live"
	"github.com/drjzlyan/dhi/internal/agentkit/manifest"
	"github.com/drjzlyan/dhi/internal/agentkit/mcpserver"
	"github.com/drjzlyan/dhi/internal/agentkit/memory"
	"github.com/drjzlyan/dhi/internal/agentkit/org"
	"github.com/drjzlyan/dhi/internal/agentkit/recall"
	"github.com/drjzlyan/dhi/internal/agentkit/scopes"
	"github.com/drjzlyan/dhi/internal/agentkit/setprop"
	"github.com/drjzlyan/dhi/internal/agentkit/standards"
	"github.com/drjzlyan/dhi/internal/agentkit/tools"
	"github.com/drjzlyan/dhi/internal/agentkit/workflow"
	"github.com/drjzlyan/dhi/internal/conventions"
	"github.com/drjzlyan/dhi/internal/gitcore"
	"github.com/drjzlyan/dhi/internal/ideation"
	"github.com/drjzlyan/dhi/internal/sandbox"
	"github.com/drjzlyan/dhi/internal/search"
	"github.com/drjzlyan/dhi/internal/tasks"
	"github.com/drjzlyan/dhi/internal/workspace"
)

// historyWindow caps how much channel context feeds a prompt.
const historyWindow = 50

// Config wires the runtime's seams. Every rostered agent runs through a
// registered host CLI (ADR-0012/0013); the CLI registry is required.
type Config struct {
	WS        *workspace.Workspace
	Bus       *bus.Bus
	Approvals *tools.Approvals
	// Sandbox is the OS-isolation adapter applied to every Guard built
	// for agents (F-010). Nil means Noop: path-jail + policy only.
	Sandbox sandbox.Sandbox
	// CLIs is the host CLI runtime registry (F-013, ADR-0012). Every
	// rostered agent's engine resolves against it; nil refuses all
	// agents at build time (strict, no silent fallback).
	CLIs *clirun.Registry
	// DefaultEngine is the workspace default engine (ADR-0019),
	// "cli:<name>". Agents whose manifest declares no engine inherit it;
	// when it is also empty such agents refuse at build time by name.
	DefaultEngine string
	// SkillSearch / SkillSuggest back the skill tools (F-091); nil = none.
	SkillSearch  func(query string) ([]dhitools.SkillHit, error)
	SkillSuggest func(ctx context.Context, agentID, entry, reason string) (string, error)
	// ToolSuggest backs tool_suggest (F-217); nil = none.
	ToolSuggest func(ctx context.Context, agentID, name, reason string) (string, error)
	// Secrets resolves the secrets agents request by name (F-089); nil
	// = no secret_request tool.
	Secrets SecretStore
	// PushGuard is the pre-push hook script that refuses pushes to a
	// remote's default branch; added to every agent CLI's git through
	// GIT_CONFIG_* (F-086). "" = none.
	PushGuard string
	// SandboxGitConfig returns the git config with the user's name and
	// email for a sandbox that hides ~/.gitconfig (bubblewrap, F-205);
	// "" = none set. Read per spawn: an identity set later counts.
	SandboxGitConfig func(context.Context) string
	// Redact scrubs known secret values (F-088) from tool results, run
	// records and transcripts; nil = none. The bus carries its own.
	Redact func(string) string
	// CLIEnv is the base environment for CLI spawns (the user's own,
	// F-109). The executor extends it with each CLI's
	// declared pass-through — the exact set, nothing else (ADR-0012 §4).
	CLIEnv []string
	// CLIEnvFunc, when set, is read at every spawn instead of CLIEnv, so a
	// reloaded shell environment reaches the next agent run (F-109).
	CLIEnvFunc func() []string
	// OnHelperMissing runs when a turn starts waiting for the sandbox
	// helper (bwrap): cmd raises the install card. nil = the thread
	// notice only.
	OnHelperMissing func()
	// Tasks persists run records onto task cards (F-013). Nil disables
	// card recording; the transcript still lives on the bus.
	Tasks *tasks.Store
	// Org supplies team membership for layered coding standards; nil
	// disables team layers.
	Org *org.Org
	// Standards injects layered coding instructions into every turn's
	// system prompt (built-ins apply even without a document).
	Standards bool
	// ExtraRoots are additional path-jail roots the crew may work in: the
	// external worktree base when worktrees.root is set (F-053). They must
	// exist and be absolute.
	ExtraRoots []string
	// Conventions are the team style rules (F-042): injected into the
	// system prompt and enforced at git_commit. nil = none.
	Conventions conventions.Source
	// MCPHome is the private HOME for bridged stdio servers; it must sit
	// inside the sandbox's writable roots (.dhi/mcp-home).
	MCPHome string
	// Workflows resolves and injects the agent's active feature workflow
	// (F-031) and enforces its gates at DHI's seams. A malformed
	// workflow definition refuses the turn by name (ADR-0011).
	Workflows bool
	// PR opens a PR for a task's branch (the served `pr_open` tool; the
	// review service in main). nil = pr_open refuses by name.
	PR dhitools.PRSeam
	// ConventionVars gives the template symbols for a branch ({ticket},
	// {slug}, {title}, …): the guidance shows a task's own values and
	// git_commit checks against them (F-182). nil = shapes only.
	ConventionVars func(branch string) map[string]string
	// Memory gives agents persistent context across turns (M14 P1):
	// the journal tail and notes ride the system block. Nil = no
	// memory injection (the block names it, never silent).
	Memory *memory.Store
	// Knowledge retrieves workspace KB hits relevant to the trigger
	// (M14 P1). Nil = no KB injection (named, never silent).
	Knowledge knowledge.KnowledgeStore
	// Search backs the workspace_search IDE tool (F-028); nil omits
	// the tool from the served surface.
	Search search.Searcher
	// Git is the user's git CLI runner backing git_diff (M15 P1); nil
	// makes the diff tool refuse by name (never a host fallback).
	Git *gitcore.Runner
	// Checkpoints snapshots the repos around a chat turn that is not on a
	// card, so the turn can be undone (F-120); nil turns it off.
	Checkpoints *checkpoint.Store
	// Identity resolves the user's git identity for git_commit (F-029);
	// nil makes the commit tool refuse by name.
	Identity gitcore.IdentityFunc
	// Sessions backs the ideation read tools (M15 P1); nil omits them.
	Sessions *ideation.Store
	// MCPServers are the installed third-party MCP server cards (F-034
	// part C); nil omits bridged tools. Reachable only when the agent's
	// allowlist names an mcp__<server>__<tool> and its network scope
	// permits the call.
	MCPServers *mcpserver.Store
	// MCPLoad, when set, re-reads the server files for each run.
	MCPLoad func() *mcpserver.Store
	// HooksLoad returns the plugin hooks the user turned on, and a named
	// problem for each that cannot run (F-179, ADR-0047). Re-read each
	// turn; nil = no plugin hooks.
	HooksLoad func() ([]hooks.Plugin, []string)
	// MCPAuth authorizes http MCP servers that need a sign-in (F-106);
	// nil dials them with their configured headers only.
	MCPAuth func(ctx context.Context, srv mcpserver.Server, base *http.Client) (*http.Client, error)
	// AllBots is the "give it to every bot" policy (F-107), read when an
	// agent's entry is built; nil = none.
	AllBots func() assign.Policy
	// Run executes the `run` tool's allowlisted commands (M15 P1); nil
	// makes the tool refuse by name.
	Run dhitools.CommandRunner
	// Editor is the app-owned editor seam (ADR-0023); nil makes the
	// editor/LSP tools refuse by name.
	Editor dhitools.EditorAPI
	// WorkspaceScopes is the workspace capability layer (F-030 P2):
	// resolved under team and agent scopes.
	WorkspaceScopes scopes.Set
	// Episodes keeps per-task / per-thread working state and the CLI
	// session to resume (F-066); nil = every turn starts fresh.
	Episodes *episode.Store
	// Spend is the workspace spend ledger budgets are checked against
	// (F-066); nil = no ledger, no budget enforcement.
	Spend *budget.Ledger
	// Tuning supplies max-turns, resume and budgets per turn; nil = the
	// defaults (resume on, no caps).
	Tuning func() Tuning
	// OnRun, when set, sees every finished CLI run with its tool-call
	// count (F-164 trace export). It must not block; nil = nothing.
	OnRun func(run tasks.Run, toolCalls int)
	// OnFailover, when set, hears every engine failover (F-180): the
	// agent, the engine it left and entered ("cli:<name>") and the
	// failure class. cmd raises the toast. It must not block.
	OnFailover func(agent, from, to, why string)
	// SetProps + SettingCheck serve settings_propose (F-070): agents
	// propose, the human applies in Settings. nil = no proposals.
	SetProps     *setprop.Store
	SettingCheck dhitools.SettingCheck
	// Forge holds the tools agents built (F-069): tool_propose and every
	// approved custom__<name> are served to all agents. nil = none.
	Forge *forge.Store
	// Lessons is what agents have learned (F-068): retrieved into prompts,
	// grown by reflection and lesson_record. nil = no learning.
	Lessons *lessons.Store
	// Provision creates the task's worktree for member on the convention
	// branch and records it on the card (F-067; tasks.Store.Attach in the
	// app). nil = DHI never provisions; the agent works where it is.
	Provision func(ctx context.Context, slug, member string, fill map[string]string) error

	// Toolchain says whether the tools a project's checks need are on the
	// user's system (F-110). nil = assume they are.
	Toolchain Toolchain
}

// Toolchain is the host-tool seam (cmd/dhi adapts internal/hosttools).
// Agents never install tools: a missing one fails the check by name,
// with the command the user can run (ADR-0044).
type Toolchain interface {
	// Missing reports whether name (go, node, uv, rust, jdk, maven,
	// gradle, dotnet) is absent, and how to install it.
	Missing(name string) (hint string, missing bool)
}

// Runtime manages rostered agents and executes their turns.
type Runtime struct {
	cfg    Config
	mu     sync.Mutex
	agents map[string]*entry
	roster chan struct{} // pinged after every Reload

	libMu  sync.Mutex
	libRef *library.Store

	cons consolidator // daily lesson consolidation (F-068)

	mem *recall.Store // what each agent knows, searchable (F-192)
	cal *calibration  // runes-per-token fit per CLI and model (F-135)

	// offering dedupes the access cards raised from sandbox denials
	// (F-087): agent|path → a card is pending.
	offerMu  sync.Mutex
	offering map[string]bool

	// bg tracks the turns Handle dispatches and the hand-offs the
	// runtime posts itself, so a caller can wait for them to drain
	// (WaitBackground).
	bg sync.WaitGroup

	// work tracks in-flight turns per thread so the board can show a
	// live "working" indicator (F-035 Part D). Key: channel + "#" + root.
	workMu   sync.Mutex
	work     map[string]int
	cancels  map[string]map[int]context.CancelFunc // workKey → in-flight turns (F-073)
	nextCxl  int
	waiting  map[string]int      // channel → turns queued behind a busy agent (F-117)
	live     map[int64]*liveTurn // turns queued and in flight (F-189)
	nextLive int64

	// prepared remembers each verify directory's dependency install by
	// lockfile fingerprint (F-076), so prepare runs once per change.
	prepMu   sync.Mutex
	prepared map[string]string

	// hops counts agent-authored dispatches per channel since the last
	// human message (F-036 hop budget).
	hopMu sync.Mutex
	hops  map[string]int
}

// workKey identifies the thread a turn belongs to (a top-level trigger
// is its own thread root).
func workKey(channel string, thread int64) string {
	if thread == 0 {
		return channel + "#0"
	}
	return channel + "#" + strconv.FormatInt(thread, 10)
}

// Working reports whether an agent turn is in flight for the thread.
func (r *Runtime) Working(channel string, thread int64) bool {
	if r == nil { // no crew installed: nobody is working
		return false
	}
	r.workMu.Lock()
	defer r.workMu.Unlock()
	return r.work[workKey(channel, thread)] > 0
}

// cancellable registers the turn under its thread so CancelThread can
// stop it (a card reassigned away from a busy agent — F-073).
func (r *Runtime) cancellable(ctx context.Context, key string) (context.Context, func()) {
	ctx, cancel := context.WithCancel(ctx)
	r.workMu.Lock()
	if r.cancels == nil {
		r.cancels = map[string]map[int]context.CancelFunc{}
	}
	if r.cancels[key] == nil {
		r.cancels[key] = map[int]context.CancelFunc{}
	}
	id := r.nextCxl
	r.nextCxl++
	r.cancels[key][id] = cancel
	r.workMu.Unlock()
	return ctx, func() {
		r.workMu.Lock()
		delete(r.cancels[key], id)
		if len(r.cancels[key]) == 0 {
			delete(r.cancels, key)
		}
		r.workMu.Unlock()
		cancel()
	}
}

// CancelThread stops every turn in flight on the thread (the spawned
// CLI is killed through its context) and reports how many it stopped.
func (r *Runtime) CancelThread(channel string, thread int64) int {
	if r == nil {
		return 0
	}
	r.workMu.Lock()
	var fns []context.CancelFunc
	for _, c := range r.cancels[workKey(channel, thread)] {
		fns = append(fns, c)
	}
	r.workMu.Unlock()
	for _, c := range fns {
		c()
	}
	return len(fns)
}

// CancelChannel stops every turn in flight on any thread of channel (the
// chat's stop key, F-117) and reports how many it stopped.
func (r *Runtime) CancelChannel(channel string) int {
	if r == nil {
		return 0
	}
	prefix := channel + "#"
	r.workMu.Lock()
	var fns []context.CancelFunc
	for k, cs := range r.cancels {
		if strings.HasPrefix(k, prefix) {
			for _, c := range cs {
				fns = append(fns, c)
			}
		}
	}
	r.workMu.Unlock()
	for _, c := range fns {
		c()
	}
	return len(fns)
}

// Busy reports the turns running on channel and those queued behind a
// busy agent, for the chat's "working… · 2 queued" line (F-117).
func (r *Runtime) Busy(channel string) (running, queued int) {
	if r == nil {
		return 0, 0
	}
	prefix := channel + "#"
	r.workMu.Lock()
	defer r.workMu.Unlock()
	for k, n := range r.work {
		if strings.HasPrefix(k, prefix) {
			running += n
		}
	}
	return running, r.waiting[channel]
}

func (r *Runtime) waitStart(channel string) {
	r.workMu.Lock()
	if r.waiting == nil {
		r.waiting = map[string]int{}
	}
	r.waiting[channel]++
	r.workMu.Unlock()
}

func (r *Runtime) waitDone(channel string) {
	r.workMu.Lock()
	if r.waiting[channel] > 0 {
		r.waiting[channel]--
		if r.waiting[channel] == 0 {
			delete(r.waiting, channel)
		}
	}
	r.workMu.Unlock()
}

// agentKey is the work-map key for an agent's own presence.
func agentKey(id string) string { return "@" + id }

// AgentWorking reports whether agentID has a turn in flight anywhere —
// the rail's presence dot and the board's "working" chip (F-072/F-073).
func (r *Runtime) AgentWorking(id string) bool {
	if r == nil { // no crew installed: nobody is working
		return false
	}
	r.workMu.Lock()
	defer r.workMu.Unlock()
	return r.work[agentKey(id)] > 0
}

// ActiveCount is how many agent turns are in flight right now across
// every thread (the shell's "N working" presence chip).
func (r *Runtime) ActiveCount() int {
	if r == nil { // no crew installed: nobody is working
		return 0
	}
	r.workMu.Lock()
	defer r.workMu.Unlock()
	n := 0
	for k, c := range r.work {
		if !strings.HasPrefix(k, "@") { // presence keys mirror thread keys
			n += c
		}
	}
	return n
}

func (r *Runtime) workStart(key string) {
	r.workMu.Lock()
	if r.work == nil {
		r.work = map[string]int{}
	}
	r.work[key]++
	r.workMu.Unlock()
}

func (r *Runtime) workDone(key string) {
	r.workMu.Lock()
	if r.work[key] > 0 {
		r.work[key]--
		if r.work[key] == 0 {
			delete(r.work, key)
		}
	}
	r.workMu.Unlock()
}

// lib lazily opens the behaviour library (nil-safe; a nil workspace
// keeps it nil).
func (r *Runtime) lib() *library.Store {
	if r.cfg.WS == nil {
		return nil
	}
	// Re-read when a role, skill or persona card changed on disk, so edits made
	// in Settings (or by hand) govern the next turn without a restart (F-052).
	r.libMu.Lock()
	defer r.libMu.Unlock()
	if r.libRef == nil || r.libRef.Stale(r.cfg.WS) {
		r.libRef = library.Open(r.cfg.WS)
	}
	return r.libRef
}

type entry struct {
	m       *manifest.Agent
	guard   *sandbox.Guard // isolation seam (doctor/diagnostics surface)
	cli     *clirun.CLI    // host CLI adapter
	cliPath string         // resolved binary path for the CLI runtime
	turnMu  turnLock       // one turn at a time per agent
	// primaryMissing names the agent's own CLI when its binary is not
	// installed and the entry was built on the fallback instead (F-180);
	// the turn asks and announces before it runs.
	primaryMissing string
	primary        *clirun.CLI // the missing primary's adapter, for the approval comparison
}

// New builds per-agent entries from the roster. Agents whose manifest
// fails are skipped with an error return only if none load.
func New(cfg Config, roster []*manifest.Agent) (*Runtime, error) {
	if len(roster) == 0 {
		return nil, fmt.Errorf("runtime: empty roster")
	}
	// Strict (ADR-0011): production must name an OS sandbox adapter.
	// sandbox.Noop{} is the explicit opt-out; nil is not a fallback.
	if cfg.Sandbox == nil {
		return nil, fmt.Errorf("runtime: config.Sandbox is required (pass sandbox.Noop{} to opt out explicitly)")
	}
	r := &Runtime{cfg: cfg, agents: map[string]*entry{}, roster: make(chan struct{}, 1), cal: newCalibration(cfg.WS.Root)}
	r.mem = recallStore(cfg)
	// Admit each rostered CLI's state + binary roots into the OS sandbox
	// BEFORE guards capture the adapter: claude lives under ~/.local and
	// writes ~/.claude — the workspace jail alone denies its exec (exit
	// 71 with no diagnosis). Noop and non-extending adapters skip this.
	if err := r.extendSandboxForRoster(roster); err != nil {
		return nil, err
	}
	jailRoots := make([]string, 0, len(cfg.WS.Members())+2)
	for _, m := range cfg.WS.Members() {
		jailRoots = append(jailRoots, m.Path)
	}
	// The reserved .dhi tree is jailed separately so agents can write
	// ideation artifacts under .dhi/sessions/ (F-004) while policies
	// stay deny-by-default (ADR-0006/0010).
	jailRoots = append(jailRoots, filepath.Join(cfg.WS.Root, workspace.DHIDir))
	jailRoots = append(jailRoots, cfg.ExtraRoots...)
	for _, m := range roster {
		e, err := r.buildEntry(m, jailRoots)
		if err != nil {
			return nil, err
		}
		r.agents[m.ID] = e
	}
	return r, nil
}

// extendSandboxForRoster merges every rostered CLI's sandbox roots into
// the OS adapter: the CLI's declared StateRoots (claude → ~/.claude)
// plus the binary's own directory tree (the resolved symlink target and
// its parent — claude is ~/.local/bin/claude →
// ~/.local/share/claude/versions/<v>). Adapters that don't extend
// (Noop) are skipped; extension failures refuse the runtime by name.
func (r *Runtime) extendSandboxForRoster(roster []*manifest.Agent) error {
	if r.cfg.Sandbox == nil || r.cfg.CLIs == nil {
		return nil
	}
	re, ok := r.cfg.Sandbox.(sandbox.RootExtender)
	if !ok {
		return nil // noop and test adapters have no roots to grow
	}
	seen := map[string]bool{}
	var extras, ro []string
	add := func(p string) {
		if p == "" || seen[p] {
			return
		}
		seen[p] = true
		extras = append(extras, p)
	}
	// A fallback engine (F-180) must be able to run when it takes over, so
	// its roots are admitted up front like the primary's.
	var names []string
	for _, m := range roster {
		if name, err := r.engineName(m); err == nil {
			names = append(names, name)
		} // else buildEntry names the missing engine precisely
		if m.FallbackRuntime != "" {
			names = append(names, m.FallbackRuntime)
		}
	}
	for _, name := range names {
		c, ok := r.cfg.CLIs.Get(name)
		if !ok {
			continue // buildEntry names the unknown runtime precisely
		}
		for _, root := range c.StateRoot() {
			add(root)
		}
		path, err := r.cfg.CLIs.Path(name)
		if err != nil {
			continue // same: the missing binary is the entry's named error
		}
		add(filepath.Dir(path))
		if resolved, err := filepath.EvalSymlinks(path); err == nil {
			add(filepath.Dir(resolved))
			add(filepath.Dir(filepath.Dir(resolved)))
			// A script CLI needs its interpreter too (cursor-agent is
			// "#!/usr/bin/env bash"; on PATH that was Homebrew's bash,
			// outside the exec roots — every spawn died "env: bash:
			// Operation not permitted", live M32).
			ro = append(ro, interpreterDirs(resolved, envPath(r.baseEnv()))...)
		}
	}
	if len(extras) == 0 && len(ro) == 0 {
		return nil
	}
	ext, err := re.WithExtraRoots(extras)
	if err != nil {
		return fmt.Errorf("runtime: sandbox roots for rostered CLIs: %w", err)
	}
	if roe, ok := ext.(sandbox.ReadOnlyExtender); ok && len(ro) > 0 {
		if ext, err = roe.WithExtraReadOnly(ro); err != nil {
			return fmt.Errorf("runtime: sandbox roots for CLI interpreters: %w", err)
		}
	}
	r.cfg.Sandbox = ext
	return nil
}

// interpreterDirs returns the folders holding a script's interpreter:
// "#!/usr/bin/env NAME" resolves NAME on path (as the spawn will), and an
// absolute "#!/x/y" names it directly. System dirs need nothing; others
// (Homebrew) get the binary's dir and, through symlinks, its real one.
func interpreterDirs(script, path string) []string {
	f, err := os.Open(script)
	if err != nil {
		return nil
	}
	defer func() { _ = f.Close() }() // read-only: nothing to flush
	head := make([]byte, 256)
	n, _ := f.Read(head)
	line, _, _ := strings.Cut(string(head[:n]), "\n")
	if !strings.HasPrefix(line, "#!") {
		return nil
	}
	fields := strings.Fields(strings.TrimPrefix(line, "#!"))
	if len(fields) == 0 {
		return nil
	}
	interp := fields[0]
	if filepath.Base(interp) == "env" && len(fields) > 1 {
		name := fields[1]
		interp = ""
		for _, dir := range filepath.SplitList(path) {
			cand := filepath.Join(dir, name)
			if fi, err := os.Stat(cand); err == nil && !fi.IsDir() && fi.Mode()&0o111 != 0 {
				interp = cand
				break
			}
		}
	}
	if interp == "" || !filepath.IsAbs(interp) {
		return nil
	}
	out := []string{filepath.Dir(interp)}
	if real, err := filepath.EvalSymlinks(interp); err == nil && filepath.Dir(real) != out[0] {
		out = append(out, filepath.Dir(real))
	}
	return out
}

// envPath is PATH from an env list (falls back to the process's).
func envPath(env []string) string {
	for i := len(env) - 1; i >= 0; i-- {
		if v, ok := strings.CutPrefix(env[i], "PATH="); ok {
			return v
		}
	}
	return os.Getenv("PATH")
}

// NoEngineError refuses an agent with neither its own engine nor a
// workspace default; setup's "Coding agent" step fixes it (F-185).
type NoEngineError struct{ Agent string }

func (*NoEngineError) Error() string {
	return "no engine: set `engine = \"cli:<name>\"` in the manifest or a default `engine` in settings"
}

// engineName resolves an agent's effective CLI engine: the manifest's
// engine/runtime when declared, else the workspace default engine, else
// a named refusal (ADR-0019, ADR-0011). Empty is never a silent
// fallback.
func (r *Runtime) engineName(m *manifest.Agent) (string, error) {
	if m.Runtime != "" {
		return m.Runtime, nil
	}
	def := strings.TrimSpace(r.cfg.DefaultEngine)
	if def == "" {
		return "", &NoEngineError{Agent: m.ID}
	}
	name, err := manifest.ParseEngine(def)
	if err != nil {
		return "", fmt.Errorf("default engine: %w", err)
	}
	if name == "" {
		return "", fmt.Errorf("no engine: settings default engine is empty")
	}
	return name, nil
}

// agentScopes resolves an agent's effective capability set (F-030 P2):
// default → team(s) → manifest, later wins. Team scopes are validated by
// org; an invalid entry is skipped (never a silent grant).
func (r *Runtime) agentScopes(m *manifest.Agent) scopes.Set {
	layers := []scopes.Set{scopes.Default()}
	if len(r.cfg.WorkspaceScopes) > 0 {
		layers = append(layers, r.cfg.WorkspaceScopes)
	}
	if r.cfg.Org != nil {
		for _, slug := range r.cfg.Org.TeamsOf(m.ID) {
			t, ok := r.cfg.Org.Team(slug)
			if !ok || len(t.Scopes) == 0 {
				continue
			}
			layer := scopes.Set{}
			for name, eff := range t.Scopes {
				sc, err := scopes.ParseScope(name)
				if err != nil {
					continue
				}
				e, err := scopes.ParseEffect(eff)
				if err != nil {
					continue
				}
				layer[sc] = e
			}
			layers = append(layers, layer)
		}
	}
	if len(m.Scopes) > 0 {
		layers = append(layers, m.Scopes)
	}
	return scopes.Resolve(layers...)
}

// AgentEngine reports the CLI engine an agent resolves to (effective),
// for diagnostics and profile display.
func (r *Runtime) AgentEngine(id string) (string, bool) {
	r.mu.Lock()
	e, ok := r.agents[id]
	r.mu.Unlock()
	if !ok {
		return "", false
	}
	return e.cli.Name, true
}

// buildEntry wires one agent's host CLI and OS-sandbox guard. The
// manifest's `engine` (or the workspace default) is the exec
// authorization; the guard wraps every CLI spawn through the same
// OS-sandbox seam every other exec uses (ADR-0012 §3).
func (r *Runtime) buildEntry(m *manifest.Agent, jailRoots []string) (*entry, error) {
	if r.cfg.CLIs == nil {
		return nil, fmt.Errorf("runtime: %s: engine %q needs a CLI registry (config.CLIs is nil)", m.ID, m.Engine)
	}
	name, err := r.engineName(m)
	if err != nil {
		return nil, fmt.Errorf("runtime: %s: %w", m.ID, err)
	}
	c, ok := r.cfg.CLIs.Get(name)
	if !ok {
		return nil, fmt.Errorf("runtime: %s: unknown CLI runtime %q", m.ID, name)
	}
	path, err := r.cfg.CLIs.Path(name)
	missing := ""
	if err != nil {
		// F-180: a missing primary binary is a failover cause. With a
		// fallback that resolves, the agent runs on it (announced and, if
		// its wiring differs, approved at the turn); without one the
		// roster refuses by name as before.
		fe, ferr := r.fallbackEntry(&entry{m: m, cli: c})
		if m.FallbackRuntime == "" || ferr != nil {
			return nil, fmt.Errorf("runtime: %s: %w (install %s to use this engine)", m.ID, err, c.Bin)
		}
		missing = name
		m, c, path = fe.m, fe.cli, fe.cliPath
	}
	var policy *sandbox.Policy
	if m.Policy() != nil {
		policy = m.Policy()
	} else {
		policy = &sandbox.Policy{} // deny-all default
	}
	jail, err := sandbox.NewJail(jailRoots...)
	if err != nil {
		return nil, fmt.Errorf("runtime: jail: %w", err)
	}
	guard := sandbox.NewGuard(jail, policy)
	guard.Sandbox = r.cfg.Sandbox
	if r.cfg.AllBots != nil {
		// F-107: skills and servers given to every bot, including ones
		// created after the choice.
		m = assign.Effective(m, r.cfg.AllBots())
	}
	e := &entry{m: m, guard: guard, cli: c, cliPath: path, primaryMissing: missing}
	if r.cfg.WS != nil {
		// Made now, not after the first run: bubblewrap hides only the run
		// logs that have a folder when another agent starts (ADR-0056).
		_ = os.MkdirAll(filepath.Join(r.cfg.WS.Root, workspace.DirAgents, m.ID, "runs"), 0o755)
	}
	if missing != "" {
		pc, _ := r.cfg.CLIs.Get(missing)
		e.primary = pc
	}
	return e, nil
}

// Changes pings once after every successful Reload so UIs can refresh
// rosters (best-effort delivery).
func (r *Runtime) Changes() <-chan struct{} { return r.roster }

// Reload swaps the active roster atomically: entries are rebuilt first,
// then the map is replaced under lock. Turns already running against old
// entries finish untouched (they hold their own turnMu); new turns bind
// to the new entries. An empty roster clears the crew.
func (r *Runtime) Reload(roster []*manifest.Agent) error {
	// A live-reloaded roster may introduce runtimes the boot profile
	// never admitted; extend again (the adapter merges, never shrinks).
	if err := r.extendSandboxForRoster(roster); err != nil {
		return fmt.Errorf("runtime: reload aborted; previous roster kept: %w", err)
	}
	jailRoots := make([]string, 0, len(r.cfg.WS.Members())+2)
	for _, m := range r.cfg.WS.Members() {
		jailRoots = append(jailRoots, m.Path)
	}
	jailRoots = append(jailRoots, filepath.Join(r.cfg.WS.Root, workspace.DHIDir))
	jailRoots = append(jailRoots, r.cfg.ExtraRoots...)
	next := make(map[string]*entry, len(roster))
	for _, m := range roster {
		e, err := r.buildEntry(m, jailRoots)
		if err != nil {
			return fmt.Errorf("runtime: reload aborted; previous roster kept: %w", err)
		}
		next[m.ID] = e
	}
	r.mu.Lock()
	r.agents = next
	r.mu.Unlock()
	select {
	case r.roster <- struct{}{}:
	default:
	}
	return nil
}

// AgentIDs lists rostered agents sorted.
// A nil runtime (no roster) has none (F-115: never a panic).
func (r *Runtime) AgentIDs() []string {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]string, 0, len(r.agents))
	for id := range r.agents {
		out = append(out, id)
	}
	sortStrings(out)
	return out
}

// Bus exposes the message bus for UI subscribers.
func (r *Runtime) Bus() *bus.Bus { return r.cfg.Bus }

// goHandle routes msg on a tracked goroutine (a hand-off the runtime
// posts itself must not block the turn that caused it).
func (r *Runtime) goHandle(ctx context.Context, msg bus.Message) {
	r.bg.Add(1)
	go func() {
		defer r.bg.Done()
		r.Handle(ctx, msg)
	}()
}

// WaitBackground blocks until every dispatched turn has returned.
func (r *Runtime) WaitBackground() { r.bg.Wait() }

// Approvals exposes the shared approval queue for UIs. The in-house
// tool gate that filled it is gone (ADR-0013 §3); CLI permission prompts
// will repopulate it as a forward adapter feature.
func (r *Runtime) Approvals() *tools.Approvals { return r.cfg.Approvals }

// maxAgentHops bounds how many agent-authored dispatches may follow one
// human message in a channel (F-036). Two agents addressing each other
// stop here with a visible notice instead of looping.
const maxAgentHops = 8

// systemAuthor signs runtime notices posted to the bus.
const systemAuthor = "dhi"

// Handle processes one inbound message: any mentioned rostered agent
// (or the sole DM addressee, or a team lead for a bare team-channel
// post) runs a turn in its own goroutine. Agent-authored messages
// dispatch too (F-036) so @mentions between agents form a delegation
// chain, bounded per channel by maxAgentHops. It returns immediately
// after dispatching.
//
// A nil runtime (no roster) handles nothing.
func (r *Runtime) Handle(ctx context.Context, msg bus.Message) {
	if r == nil {
		return
	}
	fromAgent := r.isAgent(msg.Author)
	// Ideation round-tables own their routing: the floor protocol hands
	// the floor on (ordered, moderated, capped at roundTableMaxTurns).
	// Dispatching an agent's @mention here too would wake the addressee
	// twice and bypass the floor accounting.
	if fromAgent && ideation.IsSessionChannel(msg.Channel) {
		return
	}
	targets := r.targets(msg)
	if !fromAgent {
		r.resetHops(msg.Channel)
		if len(targets) == 0 {
			r.teamLeadNotice(msg)
		}
	} else if len(targets) > 0 && !r.takeHop(msg.Channel) {
		_, _ = r.cfg.Bus.Post(bus.Message{
			Channel: msg.Channel, Thread: msg.Thread, Author: systemAuthor, Kind: bus.KindAlert,
			Text: fmt.Sprintf("hand-off limit (%d) reached in this channel; a human message resumes agent-to-agent routing", maxAgentHops),
		})
		return
	}
	for _, id := range targets {
		r.bg.Add(1)
		go func(id string) {
			defer r.bg.Done()
			_ = r.Turn(ctx, id, msg)
		}(id)
	}
}

func (r *Runtime) isAgent(id string) bool {
	if r == nil {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	_, ok := r.agents[id]
	return ok
}

func (r *Runtime) resetHops(channel string) {
	r.hopMu.Lock()
	delete(r.hops, channel)
	r.hopMu.Unlock()
}

// takeHop spends one hop for channel, reporting false when the budget
// is exhausted.
func (r *Runtime) takeHop(channel string) bool {
	r.hopMu.Lock()
	defer r.hopMu.Unlock()
	if r.hops == nil {
		r.hops = map[string]int{}
	}
	if r.hops[channel] >= maxAgentHops {
		return false
	}
	r.hops[channel]++
	return true
}

// teamLead resolves the agent that receives a bare post in a team
// channel: the team's lead when it is a rostered agent.
func (r *Runtime) teamLead(channel string) (team org.Team, lead string, isTeam bool) {
	if r.cfg.Org == nil || !strings.HasPrefix(channel, "#") {
		return org.Team{}, "", false
	}
	t, ok := r.cfg.Org.Team(strings.TrimPrefix(channel, "#"))
	if !ok {
		return org.Team{}, "", false
	}
	if r.isAgent(t.Lead) {
		return t, t.Lead, true
	}
	return t, "", true
}

// teamLeadNotice tells the human why a mention-less team post woke no
// one (ADR-0011: no silent no-op) — only for team channels whose lead is
// unset. A human lead reads the channel themselves, so it stays quiet.
func (r *Runtime) teamLeadNotice(msg bus.Message) {
	t, lead, isTeam := r.teamLead(msg.Channel)
	if !isTeam || lead != "" || t.Lead != "" || r.Addressed(msg.Text) {
		return
	}
	_, _ = r.cfg.Bus.Post(bus.Message{
		Channel: msg.Channel, Thread: msg.Thread, Author: systemAuthor,
		Text: fmt.Sprintf("team %s has no lead; set one in Settings → TEAMS or @mention a member", t.Name),
	})
}

// targets resolves which agents a message addresses.
func (r *Runtime) targets(msg bus.Message) []string {
	if strings.HasPrefix(msg.Channel, "dm:") {
		id := strings.TrimPrefix(msg.Channel, "dm:")
		if _, ok := r.agents[id]; ok && msg.Author != id {
			return []string{id}
		}
		return nil
	}
	var out []string
	for _, id := range bus.Mentions(msg.Text) {
		if _, ok := r.agents[id]; ok && id != msg.Author {
			out = append(out, id)
		}
	}
	// A bare human post in a team channel goes to the team lead (F-036).
	if len(out) == 0 && !r.isAgent(msg.Author) {
		if _, lead, isTeam := r.teamLead(msg.Channel); isTeam && lead != "" {
			out = append(out, lead)
		}
	}
	// A bare human post in #general goes to the default agent (F-117): it
	// used to wake no one and say nothing. Human posts only, so an agent's
	// unmentioned reply never wakes another agent; a post naming someone
	// else (even a name that is no agent) is not the default agent's.
	if len(out) == 0 && msg.Author == bus.Human && msg.Channel == GeneralChannel && !r.Addressed(msg.Text) {
		if id := r.DefaultAgent(); id != "" {
			out = append(out, id)
		}
	}
	return out
}

// Addressed reports whether text names someone, so a post without a
// recipient can go to the default agent.
func (r *Runtime) Addressed(text string) bool { return bus.Addressed(text, r.isAgent) }

// GeneralChannel is the workspace-wide channel.
const GeneralChannel = "#general"

// DefaultAgent answers what nobody was asked by name: the first team lead
// that is a rostered agent, else the only agent, else the first by name.
func (r *Runtime) DefaultAgent() string {
	if r == nil {
		return ""
	}
	if r.cfg.Org != nil {
		for _, t := range r.cfg.Org.Teams() { // sorted by name
			if r.isAgent(t.Lead) {
				return t.Lead
			}
		}
	}
	if ids := r.AgentIDs(); len(ids) > 0 {
		return ids[0]
	}
	return ""
}

// Turn executes one full conversational turn for agentID in response to
// trigger: history → prompted host CLI spawn → streamed transcript →
// final reply posted to the trigger's channel/thread (F-013/ADR-0012).
func (r *Runtime) Turn(ctx context.Context, agentID string, trigger bus.Message) error {
	r.mu.Lock()
	e, ok := r.agents[agentID]
	r.mu.Unlock()
	if !ok {
		return fmt.Errorf("runtime: unknown agent %q", agentID)
	}
	lt := r.liveQueue(agentID, trigger)
	defer r.liveEnd(lt)
	key := workKey(trigger.Channel, bus.ThreadOf(trigger))
	ctx, release := r.cancellable(ctx, key)
	defer release()
	r.waitStart(trigger.Channel)
	err := e.turnMu.LockContext(ctx)
	r.waitDone(trigger.Channel)
	if err != nil {
		return fmt.Errorf("runtime: %s: stopped while queued: %w", agentID, err)
	}
	defer e.turnMu.Unlock()

	// Strict (F-011): malformed standards refuse the turn with the
	// named path instead of silently degrading to built-ins.
	if r.cfg.Standards {
		if err := standards.Check(r.cfg.WS.Root); err != nil {
			r.alert(trigger, agentID, turnRefused(err))
			return fmt.Errorf("runtime: %s: %w", agentID, err)
		}
	}
	// Strict (ADR-0020): a malformed workflow definition refuses the turn
	// by name rather than silently falling back to the builtin.
	if r.cfg.Workflows {
		if _, _, err := r.activeWorkflow(e.m); err != nil {
			r.alert(trigger, agentID, turnRefused(err))
			return fmt.Errorf("runtime: %s: %w", agentID, err)
		}
	}

	// Strict (F-011) and ADR-0020 refusals happen before the run is
	// in flight, so a refused turn never lights the board indicator.
	r.workStart(key)
	defer r.workDone(key)
	ctx, done := r.liveStart(ctx, lt, live.PhaseWorking)
	defer done()
	r.workStart(agentKey(agentID))
	defer r.workDone(agentKey(agentID))

	// F-078: the memory bounds in force govern this turn's stores.
	mt := r.tuning().memoryTuning()
	if r.cfg.Memory != nil {
		r.cfg.Memory.SetJournalMax(mt.JournalMax)
	}
	if r.cfg.Lessons != nil {
		r.cfg.Lessons.SetPinnedMax(mt.PinnedMax)
	}
	// F-068: learn from the turn when it was learned the hard way.
	r.consolidate(agentID)
	tl := &turnLog{}
	r.remember(agentID, trigger)
	r.noteCorrection(agentID, trigger, tl)
	err = r.cliTurn(ctx, e, trigger, tl)
	if err != nil && !errors.Is(err, errAlerted) && ctx.Err() == nil {
		r.alert(trigger, agentID, "I couldn't finish: "+err.Error())
	}
	r.livePhase(lt, live.PhaseLearning)
	r.markLessonsUsed(agentID, trigger)
	r.reflect(context.WithoutCancel(ctx), e, trigger, tl)
	r.ReleaseReady(context.WithoutCancel(ctx)) // F-071: unblocked sub-cards start now
	return err
}

// activeWorkflow resolves the agent's active feature workflow (F-031),
// most specific first: agent manifest → each team → workspace default →
// builtin `feature`. It returns the slug and the loaded definition. A
// malformed local definition or a named-but-missing slug refuses.
func (r *Runtime) activeWorkflow(m *manifest.Agent) (string, *workflow.Definition, error) {
	var prec []string
	if m != nil && strings.TrimSpace(m.Workflow) != "" {
		prec = append(prec, m.Workflow)
	}
	if r.cfg.Org != nil && m != nil {
		for _, slug := range r.cfg.Org.TeamsOf(m.ID) {
			if t, ok := r.cfg.Org.Team(slug); ok && strings.TrimSpace(t.Workflow) != "" {
				prec = append(prec, t.Workflow)
			}
		}
	}
	def, err := workflow.WorkspaceDefault(r.cfg.WS.Root)
	if err != nil {
		return "", nil, err
	}
	if def != "" {
		prec = append(prec, def)
	}
	slug, err := workflow.Resolve(r.cfg.WS.Root, prec)
	if err != nil {
		return "", nil, err
	}
	wd, err := workflow.Load(r.cfg.WS.Root, slug)
	if err != nil {
		return "", nil, err
	}
	return slug, wd, nil
}

// workflowEnforcer builds the F-031 gate + run-observer for a turn's
// served tools. The gate evaluates the agent's active workflow against
// the task's real progress; the observer learns that the declared test
// command passed (tests-before-PR). Both nil when workflows are off or
// the workflow cannot be resolved (a malformed one is refused at Turn).
func (r *Runtime) workflowEnforcer(m *manifest.Agent, trigger bus.Message) (gate func(string) []string, onRun func([]string, error)) {
	if !r.cfg.Workflows {
		return nil, nil
	}
	_, def, err := r.activeWorkflow(m)
	if err != nil || def == nil {
		return nil, nil
	}
	task, hasTask := r.taskFor(trigger)
	taskSlug := ""
	if hasTask {
		taskSlug = task.Slug
	}
	// progress reads the task fresh each call so gates see durable state
	// (a worktree attached or tests passing during the turn).
	progress := func() workflow.Progress {
		p := workflow.Progress{}
		if t, ok := r.taskFor(trigger); ok {
			p.Worktree = len(t.ChangeSets) > 0
			p.TestsPass = t.TestsPass
			p.Reviewed = len(t.Bypasses) > 0
		}
		return p
	}
	gate = func(seam string) []string {
		return verdictReasons(def.CheckGate(seam, progress()))
	}
	onRun = func(argv []string, runErr error) {
		if runErr == nil && len(argv) >= 2 && argv[0] == "go" && argv[1] == "test" && taskSlug != "" {
			_ = r.cfg.Tasks.SetTestsPass(taskSlug, true)
		}
	}
	return gate, onRun
}

func verdictReasons(vs []workflow.Verdict) []string {
	if len(vs) == 0 {
		return nil
	}
	out := make([]string, 0, len(vs))
	for _, v := range vs {
		out = append(out, v.Reason)
	}
	return out
}

// taskFor returns the task bound to the trigger's thread (thread root,
// like every other card lookup — see boundTask).
func (r *Runtime) taskFor(trigger bus.Message) (tasks.Task, bool) { return r.boundTask(trigger) }

// teamLookup adapts the org registry for standards resolution; nil org
// yields a lookup that matches nothing.
func (r *Runtime) teamLookup() standards.TeamLookup {
	if r.cfg.Org == nil {
		return nil
	}
	return func(agentID string) []string { return r.cfg.Org.TeamsOf(agentID) }
}

// stripMention removes this agent's own @token from the trigger text.
func stripMention(text, id string) string {
	re := regexp.MustCompile(`(?i)@` + regexp.QuoteMeta(id) + `\b`)
	return strings.TrimSpace(re.ReplaceAllLiteralString(text, ""))
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

// Manifest returns the parsed manifest for id (false when not rostered).
// Satisfies the profile.Roster seam so inspection UIs never need the
// concrete runtime.
func (r *Runtime) Manifest(id string) (*manifest.Agent, bool) {
	if r == nil {
		return nil, false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	e, ok := r.agents[id]
	if !ok {
		return nil, false
	}
	return e.m, true
}

// Guard exposes the isolation seam for agent id (false when not
// rostered): doctor and diagnostics read the active OS-sandbox adapter
// from it; tool code never bypasses it.
func (r *Runtime) Guard(id string) (*sandbox.Guard, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	e, ok := r.agents[id]
	if !ok {
		return nil, false
	}
	return e.guard, true
}

// baseEnv is the environment agent CLIs start from.
func (r *Runtime) baseEnv() []string {
	if r.cfg.CLIEnvFunc != nil {
		return r.cfg.CLIEnvFunc()
	}
	return r.cfg.CLIEnv
}
