// Package clirun declares DHI's host agent CLI runtimes (ADR-0012,
// F-013): user-owned agent CLIs (Claude Code, Codex, …) that a rostered
// agent runs on. Every agent thinks through one of these — DHI no longer
// ships its own engine (ADR-0013). Each adapter declares its binary, the
// tested version, its headless invocation, its stream parser, its cost
// extraction, and the EXACT environment pass-through. The registry is
// static and strict: an unknown runtime name is a refusal and a missing
// binary is a named doctor row — never a fallback. A CLI is installed
// with the user's package manager after they confirm the exact command
// (ADR-0044, install.go); authentication stays the CLI's own.
package clirun

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// Stream event kinds emitted by every adapter's ParseStream.
const (
	EventProgress = "progress" // assistant text worth showing
	EventCommand  = "command"  // a tool command the CLI ran
	EventError    = "error"    // an error inside the stream
	EventFinal    = "final"    // terminal line; Detail carries the raw JSON
	EventUsage    = "usage"    // one model call's prompt size (Context); nothing to show
	EventSession  = "session"  // the CLI's session id (Session), from its first line
)

// StreamEvent is one neutral transcript event from any CLI's stream.
type StreamEvent struct {
	Kind   string // Event* constant
	Detail string // human-readable one-liner (command, error, raw final)
	// Denied is the path the OS sandbox refused to let a tool write
	// (F-087): parsed from an EPERM tool error, "" otherwise.
	Denied string
	// Context is an EventUsage's prompt size for that call.
	Context int
	// Session is an EventSession's id: known before the run ends, so a
	// run DHI stops (relaunch) can still be resumed.
	Session string
	// Call is an EventCommand's tool name plus its full normalized input
	// (G-C4), the identity repeated-call detection compares. Detail is a
	// truncated display line and for some tools names no input at all, so
	// it cannot tell two different calls apart. "" = the adapter does not
	// expose one; such calls are never counted.
	Call string
	// Spend is an EventUsage's own spend, when the CLI streams it before
	// the final line (G-C4); the in-flight budget check sums it. UsageID
	// names the model message it belongs to so a message streamed in
	// several lines is counted once (the last line wins); "" = always new.
	Spend   Spend
	UsageID string
}

// Spend is what one streamed model call cost so far. Tokens counts the
// same things the spend ledger does (fresh input, output, cache read and
// write); CostUSD is only what the CLI itself reported, never a guess.
type Spend struct {
	Tokens  int
	CostUSD float64
}

// Usage is what a finished run reports about itself. -1 tokens mean the
// CLI reported nothing (rendered "n/a", never fudged to 0).
type Usage struct {
	TokensIn  int     // -1 = unknown
	TokensOut int     // -1 = unknown
	CostUSD   float64 // 0 when HasCost is false
	HasCost   bool
	// Prompt-cache accounting (F-065); 0 = not reported. Every adapter
	// normalizes to one invariant: TokensIn is FRESH input only, so
	// TokensIn + CacheRead + CacheWrite is the whole prompt. CacheRead is
	// input served from the CLI's prompt cache, CacheWrite input written
	// to it (billed, often at a premium).
	CacheRead  int
	CacheWrite int
	// SessionID is the CLI's conversation id for this run ("" = none
	// reported), the handle a later turn resumes (F-066, ADR-0031).
	SessionID string
}

// RunInput is everything an adapter needs to build one headless run.
type RunInput struct {
	Prompt  string // the task prompt (flattened history + trigger)
	System  string // grounding + standards block ("" = none)
	Model   string // "" = the CLI's default model
	Workdir string // run cwd (the task worktree); "" = inherit
	// MCPConfig names a temp config file registering DHI's IDE-tools
	// server (F-028/ADR-0017). Adapters with a verified MCP flag wire
	// it; every shipped adapter is MCP-wired today.
	MCPConfig string
	// MCPURL is the loopback endpoint the per-turn config file carries;
	// argv-delivered adapters (codex) reference it directly.
	MCPURL string
	// OwnMCPOff switches off the MCP servers the CLI would load by itself
	// (F-197), as CLI.OwnMCPOff rendered it. Only adapters with
	// ListOwnMCP read it.
	OwnMCPOff string
	// RunDir is the folder CLI.PrepareRun filled for this run; "" = none.
	RunDir string
	// MCPGeminiDir is the per-turn config directory for adapters that
	// take it on argv (antigravity: --gemini_dir); "" = none.
	MCPGeminiDir string
	// HooksConfig names a per-run settings file carrying plugin hooks for
	// the CLI's native tools (F-179); "" = none. Only adapters with
	// HooksArgs honor it.
	HooksConfig string
	// Resume continues the CLI's own session with this id (F-066,
	// ADR-0031); "" = a fresh session. Only adapters with ResumeOK honor
	// it — the runner never sets it for the rest.
	Resume string
	// MaxTurns caps the CLI's inner tool loop for one spawn (0 = the
	// adapter default), so DHI regains control between spawns.
	MaxTurns int
	// Stdin overrides argv delivery (F-014 M14 P1): when non-empty the
	// adapter emits a stdin-reading argv and the runner feeds this as
	// the process stdin. The runner sets it only when the assembled
	// system+prompt exceeds maxPromptArg and the adapter declares
	// StdinOK; adapters without verified stdin delivery refuse by name
	// (ADR-0011) instead of dying on E2BIG.
	Stdin string
	// DenyWeb switches the CLI's own web fetch/search tools off (F-123).
	// Only adapters with WebDenyOK honor it; the runtime sets it from
	// agents.native_web.
	DenyWeb bool
	// ReadOnly runs the turn without any write tool (F-144 plan, review
	// and ask modes). Only adapters with ReadOnlyOK honor it; the runtime
	// refuses the mode by name for the rest.
	ReadOnly bool
	// Images are absolute paths of image files to attach to the turn
	// (G-X3). Only adapters with ImagesFlag read them; for ImagesOK
	// adapters without one the runtime names the paths in the prompt.
	Images []string
}

// maxPromptArg is the largest single argv element DHI will build
// (Linux MAX_ARG_STRLEN is 128 KiB; 96 KiB leaves env headroom).
// Beyond it, prompt delivery moves to stdin where the adapter
// supports it.
const maxPromptArg = 96 << 10

// MaxPromptArg exports the argv budget for the runner's overflow
// decision (one constant, two packages).
func MaxPromptArg() int { return maxPromptArg }

// PromptWithSystem is the shared delivery shape for adapters without
// a system-prompt flag: the system block rides ahead of the prompt
// inside explicit tags every model treats as instructions.
func PromptWithSystem(system, prompt string) string {
	if strings.TrimSpace(system) == "" {
		return prompt
	}
	return "<dhi-system>\n" + system + "\n</dhi-system>\n\n" + prompt
}

// CLI is one adapter: the complete declaration of how DHI engages one
// host CLI (ADR-0012). All fields are required; EnvPass is the exact
// pass-through set (doctor reports it — nothing else crosses).
type CLI struct {
	Name      string // registry key = manifest runtime value
	Bin       string // binary name looked up on PATH
	Tested    string // the exact version this adapter was verified against
	EnvPass   []string
	StateRoot func() []string // per-CLI rw roots for the sandbox profile
	// TempEnv names env vars the CLI reads for its own temp base beyond
	// TMPDIR (claude: CLAUDE_CODE_TMPDIR — it ignores TMPDIR for its
	// per-uid Bash dir and dies on a sandboxed /tmp). The runtime points
	// TMPDIR and each of these at a private writable dir (F-086).
	TempEnv []string
	// WaitEnv names env vars bounding how long the CLI waits on one MCP
	// tool call (claude: MCP_TOOL_TIMEOUT, ms). DHI's tools may wait on a
	// human (an approval, a masked secret), so the runtime sets them to
	// an hour; the CLI's default gave up while the card was still open.
	WaitEnv []string

	// BuildArgs renders the headless argv (without the binary).
	BuildArgs func(in RunInput) []string
	// ParseStream consumes the CLI's stdout and emits neutral events;
	// the terminal line is delivered as EventFinal (Detail = raw line),
	// then the channel closes. Malformed lines become EventError and
	// the stream continues.
	ParseStream func(r io.Reader) <-chan StreamEvent
	// Finalize turns the EventFinal payload into (summary, usage, err).
	Finalize func(final string) (string, Usage, error)
	// Version probes `path --version` and extracts the version token.
	Version func(ctx context.Context, path string) (string, error)
	// StdinOK reports whether the adapter has a verified stdin prompt
	// path (the runner may move oversized prompts off argv). Adapters
	// without one refuse by name at spawn (ADR-0011) — the E2BIG death
	// is never the fallback.
	StdinOK bool
	// ResumeOK reports a live-verified session-resume path (F-066): the
	// adapter honors RunInput.Resume and Finalize reports SessionID.
	// Unverified adapters always start fresh, and doctor says so.
	ResumeOK bool
	// WebDenyOK reports a live-verified way to switch the CLI's own web
	// fetch/search tools off (F-123): either BuildArgs honors
	// RunInput.DenyWeb or DenyWebEnv carries it. Adapters without one
	// cannot be restricted, and doctor and Settings say so by name.
	WebDenyOK bool
	// ReadsAgentsMD reports that the CLI itself loads AGENTS.md from its
	// working directory (F-124). Only a live canary run sets it; the
	// runtime then leaves that one file out of the prompt so it is never
	// shown twice. Members below the cwd are still the prompt's job.
	ReadsAgentsMD bool
	// ReadOnlyOK reports a way to run a turn with no write tools
	// (F-144): BuildArgs honors RunInput.ReadOnly. Adapters without one
	// are refused by name in the read-only modes, with ReadOnlyWhy.
	ReadOnlyOK bool
	// ReadOnlyWhy says why an adapter has no ReadOnlyOK. A test requires
	// one for every adapter without it.
	ReadOnlyWhy string
	// ImagesOK reports that the CLI's headless mode takes an image the
	// user attached (G-X3, @image: mentions): either the adapter's argv
	// (ImagesFlag, BuildArgs honors RunInput.Images) or a file path named
	// in the prompt that the CLI's own read tool opens. Adapters without it
	// are refused by name when a turn carries an image (ADR-0011), with
	// ImagesWhy; a test requires one for every adapter without it.
	ImagesOK         bool
	ImagesFlag       bool
	ImagesWhy        string
	ReadsClaudeRules bool
	// DenyWebEnv is the env that does it for CLIs that take it there
	// (opencode: OPENCODE_PERMISSION). Set after the pass-through, so the
	// user's own value never wins.
	DenyWebEnv []string
	// WebDenyWhy says why an adapter has no WebDenyOK, in the evidence's
	// own terms (cursor). Doctor prints it; a test requires one for every
	// adapter that cannot deny, so "unsupported" is never unexplained.
	WebDenyWhy string
	// DenyWebDir marks a denial that rides the per-turn MCPGeminiDir
	// (antigravity: a PreToolUse hook). A spawn without an IDE-tools
	// mirror gets a deny-only one; one that cannot be built is refused by
	// name.
	DenyWebDir bool
	// MCPOK reports whether the adapter has a verified MCP-server
	// wiring (F-028): the runtime serves DHI's IDE tools to these
	// adapters over a per-turn loopback endpoint. Adapters without it
	// serve DHI's tools over the per-turn loopback endpoint.
	MCPOK bool
	// ListsToolsAtStart: the CLI was seen to ask the endpoint for its tools
	// at every start, before its first model request. Only then does a run
	// that never asked mean the agent had no DHI tools (F-206).
	ListsToolsAtStart bool
	// ListOwnMCP and OwnMCPOff keep a run to DHI's servers on a CLI with no
	// flag for it (F-197): the argv that lists the servers a run in
	// workdir would load, and the RunInput.OwnMCPOff that disables them.
	// The runtime refuses the run when either fails.
	ListOwnMCP func(workdir string) []string
	OwnMCPOff  func(list []byte) (string, error)
	// ListOwnMCPEnv is added to the listing's environment only.
	ListOwnMCPEnv []string
	// OwnMCPEnv delivers what OwnMCPOff rendered through the environment,
	// with DHI's endpoint ("" = none), on a CLI that takes no flag for it.
	OwnMCPEnv func(off, endpoint string) ([]string, error)
	// MCPConfigFile renders the temp config file body that registers
	// DHI's loopback endpoint in the adapter's own format. Optional:
	// argv-delivered adapters (codex) need no file.
	MCPConfigFile func(endpoint string) string
	// MCPConfigEnv names the env var that points the CLI at that config
	// file ("" = the adapter takes it via argv instead).
	MCPConfigEnv string
	// PrepareRun fills dir, a folder made for one run and removed after it,
	// and returns the env that points the CLI there (F-202, cursor). It
	// keeps the run to DHI's servers and delivers endpoint ("" = none);
	// BuildArgs sees dir as RunInput.RunDir. An error stops the run.
	PrepareRun func(dir, workdir, endpoint string) (env []string, err error)
	// Helper is the subcommand of a background process of the CLI's own that
	// outlives a run and serves nothing after it; DHI stops it. "" = none.
	Helper string
	// MCPConfigArgs returns argv additions that register the endpoint
	// (nil = the adapter takes it via env instead). It receives both
	// the temp config path and the raw endpoint: file-based adapters
	// reference the path, inline adapters reference the URL.
	MCPConfigArgs func(configPath, endpoint string) []string
	// MCPGeminiDir, when set, builds a per-turn config *directory* for
	// adapters that read MCP servers only from a fixed path under a
	// global dir and accept that dir on argv (antigravity:
	// --gemini_dir). It receives a writable base dir and the rendered
	// config body, returning the dir and a cleanup. Optional; when set
	// it supersedes the temp-file/env delivery.
	// denyWeb adds the CLI's web-tool block to the same directory (F-123);
	// an empty configBody keeps the user's own MCP config.
	MCPGeminiDir func(baseDir, configBody string, denyWeb bool) (dir string, cleanup func(), err error)
	// MCPGeminiDirFlag is the argv flag that takes that directory.
	MCPGeminiDirFlag string
	// HooksArgs returns the argv that hands the CLI a settings file with
	// plugin hooks for this run only (F-179, ADR-0047: claude --settings).
	// nil = the CLI has no verified per-run hook input; plugin hooks then
	// cover DHI-served tools only and doctor names the gap. The file lives
	// in a DHI temp path; the user's own CLI config is never edited.
	HooksArgs func(settingsPath string) []string
	// HooksWhy says why an adapter has no HooksArgs, in the evidence's own
	// terms. Doctor prints it; a test requires one for every adapter
	// without, so the gap is never unexplained.
	HooksWhy string
}

// MCPWired reports whether the adapter declares a complete per-turn MCP
// injection (a delivery path exists).
func (c *CLI) MCPWired() bool {
	return c.MCPOK && (c.MCPConfigFile != nil || c.MCPConfigEnv != "" || c.MCPConfigArgs != nil || c.MCPGeminiDir != nil || c.PrepareRun != nil)
}

// MCPEnv returns the env additions that point this CLI at configPath
// (nil when the adapter takes its config via argv, or when there is
// no per-turn config).
func (c *CLI) MCPEnv(configPath string) []string {
	if configPath == "" || c.MCPConfigEnv == "" {
		return nil
	}
	return []string{c.MCPConfigEnv + "=" + configPath}
}

// MCPArgs returns the argv additions that register the endpoint (nil
// when the adapter takes its config via env, or when there is no
// per-turn endpoint).
func (c *CLI) MCPArgs(configPath, endpoint string) []string {
	if endpoint == "" || c.MCPConfigArgs == nil {
		return nil
	}
	return c.MCPConfigArgs(configPath, endpoint)
}

// Registry is the declared set of runtimes. Adapters are compiled in;
// Detect only reports availability (ADR-0012 §2).
type Registry struct {
	byName map[string]*CLI
	order  []string
	look   func(file string) (string, error)
}

// NewRegistry compiles the full adapter set. look is injectable for
// tests (production passes exec.LookPath).
func NewRegistry(look func(string) (string, error)) *Registry {
	if look == nil {
		look = exec.LookPath
	}
	r := &Registry{byName: map[string]*CLI{}, look: look}
	for _, c := range allAdapters() {
		r.byName[c.Name] = c
		r.order = append(r.order, c.Name)
	}
	sort.Strings(r.order)
	return r
}

// All returns every registered CLI, sorted by name.
func (r *Registry) All() []*CLI {
	out := make([]*CLI, 0, len(r.order))
	for _, n := range r.order {
		out = append(out, r.byName[n])
	}
	return out
}

// CannotDenyWeb names the adapters with no verified way to switch the
// CLI's own web tools off (F-123), sorted. Doctor and Settings print it,
// so what they say cannot drift from the adapters.
func (r *Registry) CannotDenyWeb() []string {
	var out []string
	for _, n := range r.order {
		if !r.byName[n].WebDenyOK {
			out = append(out, n)
		}
	}
	return out
}

// Get returns one adapter by registry name.
func (r *Registry) Get(name string) (*CLI, bool) {
	c, ok := r.byName[name]
	return c, ok
}

// Path resolves the binary abs path for a registered CLI name (""
// + error when the name is unknown or the binary is missing on PATH).
func (r *Registry) Path(name string) (string, error) {
	c, ok := r.byName[name]
	if !ok {
		return "", fmt.Errorf("clirun: unknown runtime %q", name)
	}
	p, err := r.look(c.Bin)
	if err != nil {
		return "", fmt.Errorf("clirun: %s not found on PATH or in DHI's managed folder (install it: ctrl+p → Run setup wizard)", c.Bin)
	}
	return p, nil
}

// Names lists the registered CLI runtime values (sorted, the full valid
// `runtime` value set).
func (r *Registry) Names() []string {
	out := make([]string, len(r.order))
	copy(out, r.order)
	return out
}

// Probe is what detection found for one CLI: where its binary is and
// the version it reports. Path set with Version "" means the binary is
// there but its --version failed or printed no version (Err says which);
// that is a CLI to fix, not a missing one.
type Probe struct {
	Path, Version string
	Err           error
}

// versionProbeTimeout bounds one --version call. Node CLIs on a cold
// cache (npm, nvm, volta shims) can take several seconds to start.
const versionProbeTimeout = 20 * time.Second

// Detect reports each registered CLI's version ("" when it is not
// usable); DetectAll says why.
func (r *Registry) Detect() map[string]string {
	all := r.DetectAll()
	out := make(map[string]string, len(all))
	for n, p := range all {
		out[n] = p.Version
	}
	return out
}

// DetectAll finds every registered CLI and asks it for its version.
func (r *Registry) DetectAll() map[string]Probe {
	// Each CLI answers --version on its own; asking them all at once makes
	// detection as slow as the slowest one, not their sum (~2.5s live).
	all := r.All()
	probes := make([]Probe, len(all))
	var wg sync.WaitGroup
	for i, c := range all {
		path, err := r.look(c.Bin)
		if err != nil {
			continue
		}
		probes[i].Path = path
		wg.Add(1)
		go func(i int, c *CLI, path string) {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(context.Background(), versionProbeTimeout)
			defer cancel()
			probes[i].Version, probes[i].Err = c.Version(ctx, path)
		}(i, c, path)
	}
	wg.Wait()
	out := make(map[string]Probe, len(all))
	for i, c := range all {
		out[c.Name] = probes[i]
	}
	return out
}

// ValidRuntime reports whether name is an accepted manifest `runtime`
// value: one of the registered CLIs. Used by manifest validation so a
// typo is a parse error naming the valid set. There is no default any
// more — a manifest without a registered runtime is invalid (ADR-0013).
func (r *Registry) ValidRuntime(name string) bool {
	return ValidRuntimeStatic(name)
}

// ValidRuntimeStatic reports whether name is an accepted runtime value
// without constructing a registry (manifest.Parse uses it: single source
// of truth is the compiled adapter set).
func ValidRuntimeStatic(name string) bool {
	return IsCLIRuntime(name)
}

// IsCLIRuntime reports whether name is a registered host CLI runtime.
// Agents on a CLI runtime run via the adapter; secrets reach them only
// through its declared pass-through (ADR-0012 §4).
func IsCLIRuntime(name string) bool {
	for _, a := range allAdapters() {
		if a.Name == name {
			return true
		}
	}
	return false
}

// CLINames lists the registered CLI runtime names, sorted. Used for
// error text without building a registry.
func CLINames() []string {
	var names []string
	for _, a := range allAdapters() {
		names = append(names, a.Name)
	}
	sort.Strings(names)
	return names
}

// ValidRuntimeNames is the error text for an unknown runtime value.
func (r *Registry) ValidRuntimeNames() string {
	return strings.Join(r.Names(), ", ")
}

// ---------------------------------------------------------------------------
// Stream helpers shared by adapters.
// ---------------------------------------------------------------------------

// lineStream splits r into trimmed non-empty lines (folds CRLF).
func lineStream(r io.Reader) <-chan string {
	ch := make(chan string)
	go func() {
		defer close(ch)
		sc := bufio.NewScanner(r)
		sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
		for sc.Scan() {
			line := strings.TrimRight(sc.Text(), "\r")
			if strings.TrimSpace(line) == "" {
				continue
			}
			ch <- line
		}
	}()
	return ch
}

// truncate caps s at n runes for one-line transcript rows.
func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

// firstJSONLineError wraps a malformed terminal line.
var ErrMalformedFinal = errors.New("clirun: malformed final line")

// parseJSONLine decodes one JSON object line into a map.
func parseJSONLine(line string) (map[string]any, error) {
	var m map[string]any
	if err := json.Unmarshal([]byte(line), &m); err != nil {
		return nil, fmt.Errorf("%w: %s", ErrMalformedFinal, truncate(line, 80))
	}
	return m, nil
}

// probeVersion runs `path --version` (context-bounded) and returns its
// stdout and stderr together, colour codes removed: some CLIs print the
// banner on stderr, or exit non-zero after printing it (an update
// notice). The output is kept whenever it holds a version.
func probeVersion(ctx context.Context, path string) (string, error) {
	cmd := exec.CommandContext(ctx, path, "--version")
	out, err := cmd.CombinedOutput()
	text := strings.TrimSpace(ansiRe.ReplaceAllString(string(out), ""))
	if err != nil {
		if ctx.Err() != nil {
			return "", fmt.Errorf("clirun: %s --version timed out", filepath.Base(path))
		}
		if firstVersionToken(text) == "" {
			return "", fmt.Errorf("clirun: %s --version: %w (%s)", filepath.Base(path), err, truncate(text, 80))
		}
	}
	return text, nil
}

var ansiRe = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]`)

// firstVersionToken scans a `--version` banner for the first
// version-shaped token ("2.1.177 (Claude Code)", "codex-cli 0.147.0",
// "v1.2.3", "GitHub Copilot CLI 1.0.88.", "1.0.90-1"): a leading "v",
// surrounding punctuation and a prerelease or build suffix are dropped,
// so every adapter reads banners the same way.
func firstVersionToken(out string) string {
	for _, f := range strings.Fields(out) {
		if v := versionCore(f); v != "" {
			return v
		}
	}
	return ""
}

// versionCore is f's X.Y[.Z] core, or "" when f is not a version.
func versionCore(f string) string {
	f = strings.Trim(f, ".,;:()[]'\"")
	f = strings.TrimPrefix(strings.TrimPrefix(f, "v"), "V")
	if i := strings.IndexAny(f, "-+"); i > 0 {
		f = f[:i]
	}
	if isVersionLike(f) {
		return f
	}
	return ""
}

// safeTitle renders a "task slug" for CLIs that want a session title on
// the command line (opencode --title): the workdir basename when one is
// set, else a generic label — never the full prompt.
func safeTitle(workdir, fallback string) string {
	if workdir != "" {
		return "dhi-" + strings.TrimPrefix(filepath.Base(workdir), ".")
	}
	return fallback
}

// xdgDir is the XDG base dir kind ("config", "data", "cache", "state")
// joined with app: $XDG_<KIND>_HOME when set, else the spec default
// under home (~/.config, ~/.local/share, ~/.cache, ~/.local/state). CLIs
// that follow XDG write there; hard-coding ~/.config broke them under a
// set XDG_CONFIG_HOME (live, M32). "" when home is unknown.
func xdgDir(kind, app string) string {
	if v := os.Getenv("XDG_" + strings.ToUpper(kind) + "_HOME"); v != "" && filepath.IsAbs(v) {
		return filepath.Join(v, app)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	def := map[string]string{"config": ".config", "data": ".local/share", "cache": ".cache", "state": ".local/state"}[kind]
	return filepath.Join(home, filepath.FromSlash(def), app)
}
