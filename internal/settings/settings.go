// Package settings implements DHI's configuration: a small typed schema,
// layered precedence (defaults < user < workspace), unknown-key detection
// for doctor, and live application (theme swap). Files are hand-editable
// TOML and fully round-trippable.
package settings

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/BurntSushi/toml"

	"github.com/drjzlyan/dhi/internal/agentkit/principal"
	"github.com/drjzlyan/dhi/internal/agentkit/scopes"
	"github.com/drjzlyan/dhi/internal/conventions"
	"github.com/drjzlyan/dhi/internal/langserver"
	"github.com/drjzlyan/dhi/internal/tui/theme"
)

// SchemaVersion is the config schema this build understands.
const SchemaVersion = 1

// DefaultUserPath is $XDG_CONFIG_HOME/dhi/config.toml (or ~/.config/...).
func DefaultUserPath() (string, error) {
	base := os.Getenv("XDG_CONFIG_HOME")
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("settings: locate home: %w", err)
		}
		base = filepath.Join(home, ".config")
	}
	return filepath.Join(base, "dhi", "config.toml"), nil
}

// Autosave modes (F-142).
const (
	AutosaveOff   = "off"
	AutosaveDelay = "delay"
	AutosaveFocus = "focus"
)

type Editor struct {
	TabWidth    int  `toml:"tab_width"`
	LineNumbers bool `toml:"line_numbers"`
	Wrap        bool `toml:"wrap"` // soft word wrap in the buffer view (F-136)
	// Autosave is "off", "delay" (a quiet second after the last key) or
	// "focus" (when the buffer loses focus) (F-142).
	Autosave   string `toml:"autosave"`
	Blame      bool   `toml:"blame"`       // inline blame on the cursor line (F-143)
	InlayHints bool   `toml:"inlay_hints"` // LSP inlay hints, dimmed inline (F-169)
	// SemanticTokens layers the language server's semantic token colours
	// over the syntax highlighting; off by default (F-173).
	SemanticTokens bool `toml:"semantic_tokens"`
	// Breadcrumbs shows the symbol path of the cursor in the buffer title,
	// on unless turned off; StickyScroll pins the enclosing symbols'
	// header lines at the top of the pane (F-175).
	Breadcrumbs  bool `toml:"breadcrumbs"`
	StickyScroll bool `toml:"sticky_scroll"`
	// InlineCompletion shows the language server's inline completion as ghost
	// text (F-181), on unless turned off; the server must provide it.
	InlineCompletion bool `toml:"inline_completion"`
	// RestoreSession reopens the last session's tabs and split on launch;
	// on unless turned off (F-149).
	RestoreSession bool `toml:"restore_session"`
	// Languages overrides (or adds to) the editor's built-in language
	// servers, keyed by language id (F-050).
	Languages map[string]LanguageConfig `toml:"languages,omitempty"`
}

// LanguageConfig is one [editor.languages.<id>] table. Every field is
// optional for a built-in language; a custom language needs Exts and
// Command. Command is an absolute path or a binary on the user's PATH.
type LanguageConfig struct {
	Enabled    *bool    `toml:"enabled,omitempty"`
	Name       string   `toml:"name,omitempty"`
	Command    string   `toml:"command,omitempty"`
	Args       []string `toml:"args,omitempty"`
	Exts       []string `toml:"exts,omitempty"`
	LanguageID string   `toml:"language_id,omitempty"`
	Formatter  []string `toml:"formatter,omitempty"`
}

// LanguageOverrides converts the [editor.languages] tables for the editor's
// language table (F-050).
func (e Editor) LanguageOverrides() map[string]langserver.Override {
	if len(e.Languages) == 0 {
		return nil
	}
	out := make(map[string]langserver.Override, len(e.Languages))
	for id, c := range e.Languages {
		out[id] = langserver.Override{Enabled: c.Enabled, Name: c.Name, Command: c.Command,
			Args: c.Args, Exts: c.Exts, LanguageID: c.LanguageID, Formatter: c.Formatter}
	}
	return out
}

// languageKeys are the keys a [editor.languages.<id>] table accepts.
var languageKeys = map[string]bool{
	"enabled": true, "name": true, "command": true, "args": true,
	"exts": true, "language_id": true, "formatter": true,
}

// Worktrees says where linked git worktrees live (F-053). Root "" keeps them
// inside the workspace (.dhi/tasks, .dhi/reviews); a path moves them — "~/x"
// expands against home, a relative path is taken from the workspace root. It is
// personal (machine-specific), so it is never part of the tracked conventions.
type Worktrees struct {
	Root string `toml:"root,omitempty"`
}

type Terminal struct {
	Scrollback int `toml:"scrollback"`
}

// Security holds the hardening toggles (F-010). Sandbox selects the
// OS-sandbox mode: "auto" (use seatbelt/bubblewrap when the platform
// binary exists) or "off" (path-jail + policy only). Unknown values
// sanitize back to auto.
type Security struct {
	Sandbox string `toml:"sandbox"`
}

// Agents tunes how DHI drives agent CLIs (F-066).
type Agents struct {
	// MaxTurns caps one CLI spawn's inner tool loop (0 = the adapter's
	// default), so DHI regains control between spawns.
	MaxTurns int `toml:"max_turns"`
	// Resume continues the CLI's own session across turns of one
	// episode where the adapter has a verified resume path (ADR-0031).
	Resume bool `toml:"resume"`
	// Autonomy is the envelope for task work (F-067, ADR-0032):
	// "envelope" lets DHI tools act without asking inside the task's own
	// worktree; "ask" keeps every mutation behind an approval.
	Autonomy string `toml:"autonomy"`
	// NativeWeb is whether the agent CLI's own web fetch/search tools
	// stay on (F-123): "deny" (default) switches them off where the CLI
	// has a verified way to; "allow" leaves them on. DHI's own tools and
	// the sandbox are unaffected.
	NativeWeb string `toml:"native_web"`
	// MCPTools is how connected MCP servers' tools reach an agent
	// (F-193): "direct" lists every tool, "code" serves a search tool and
	// a script tool, "auto" (default) uses code when the list is large.
	MCPTools string `toml:"mcp_tools"`
	// MaxIterations caps the verify → fix rounds of one task turn.
	MaxIterations int `toml:"max_iterations"`
	// StallSeconds kills a spawn that emits nothing for this long
	// (0 = no watchdog).
	StallSeconds int `toml:"stall_seconds"`
	// Reflect lets an agent learn from a turn that failed, needed fixing
	// or was corrected (F-068): one short, tool-less, budgeted spawn.
	Reflect bool `toml:"reflect"`
	// ReflectModel runs reflection and the /compact summary (F-135) on a
	// cheaper model ("" = the agent's).
	ReflectModel string `toml:"reflect_model"`
	// TracePrompts saves each spawn's full prompt and system text into
	// its run transcript for the trace view (F-074). Off by default:
	// prompts are large and may carry secrets from the conversation.
	TracePrompts bool `toml:"trace_prompts"`
}

// Autonomy modes.
const (
	AutonomyEnvelope = "envelope"
	AutonomyAsk      = "ask"

	// Native web modes (F-123).
	WebDeny  = "deny"
	WebAllow = "allow"
)

// Memory bounds what an agent carries and keeps (F-078), so a long-lived
// virtual employee is never overloaded by its own history.
type Memory struct {
	// PromptTokens is the estimated token budget of one assembled prompt
	// (system + prompt); every block shares it, lowest priority first.
	PromptTokens int `toml:"prompt_tokens"`
	// SessionTokens: a resumed CLI session whose last call carried more
	// than this starts fresh with a summary instead of overflowing.
	SessionTokens int `toml:"session_tokens"`
	// JournalMax entries stay in an agent's journal; older ones roll into
	// a monthly archive and the rolling digest.
	JournalMax int `toml:"journal_max"`
	// LessonsMax active lessons per file; PinnedMax pinned per prompt.
	LessonsMax int `toml:"lessons_max"`
	PinnedMax  int `toml:"pinned_max"`
	// DecayDays: an unused lesson retires after this (twice this when it
	// is well established).
	DecayDays int `toml:"decay_days"`
}

// Budgets caps agent spend (F-066); 0 = no limit. Enforced between
// spawns: a turn that would start over a limit refuses with a notice.
// Profile is the principal (F-081): the person the employees work for.
// Personal: it belongs in the user config. Empty fields take
// principal's defaults.
type Profile struct {
	Role    string         `toml:"role,omitempty"`
	Writing ProfileWriting `toml:"writing"`
	Reading ProfileReading `toml:"reading"`
}

// ProfileWriting is how work written in the user's name should sound.
type ProfileWriting struct {
	Tone     string `toml:"tone,omitempty"`
	Length   string `toml:"length,omitempty"`
	Emoji    bool   `toml:"emoji"`
	Language string `toml:"language,omitempty"`
}

// ProfileReading is how replies to the user should be shaped.
type ProfileReading struct {
	Order  string `toml:"order,omitempty"`
	Format string `toml:"format,omitempty"`
	Detail string `toml:"detail,omitempty"`
	Humour string `toml:"humour,omitempty"` // light | off (F-212)
}

// Principal converts the profile for the runtime, with the git identity.
func (p Profile) Principal(name, email string) principal.Profile {
	return principal.Profile{Name: name, Email: email, Role: p.Role,
		Tone: p.Writing.Tone, Length: p.Writing.Length, Emoji: p.Writing.Emoji, Language: p.Writing.Language,
		Order: p.Reading.Order, Format: p.Reading.Format, Detail: p.Reading.Detail, Humour: p.Reading.Humour}.Normalized()
}

type Budgets struct {
	TaskUSD         float64 `toml:"task_usd"`
	TaskTokens      int     `toml:"task_tokens"`
	AgentDayUSD     float64 `toml:"agent_day_usd"`
	WorkspaceDayUSD float64 `toml:"workspace_day_usd"`
}

// Sandbox mode values.
const (
	SandboxAuto = "auto"
	SandboxOff  = "off"
)

// Values of Agents.MCPTools.
const (
	MCPAuto   = "auto"
	MCPDirect = "direct"
	MCPCode   = "code"
)

// Config is the full typed schema; zero values never leak — Load starts
// from Defaults.
type Config struct {
	Schema        int    `toml:"schema"`
	Theme         string `toml:"theme,omitempty"`
	ReducedMotion bool   `toml:"reduced_motion"`
	// DesktopNotifications: OSC 9 notifications while the terminal is
	// blurred (F-117); on unless turned off (F-139).
	DesktopNotifications bool `toml:"desktop_notifications"`
	// OfficeFirst opens DHI on the office once there is a team (F-211);
	// off opens on the Editor.
	OfficeFirst bool `toml:"office_first"`
	// ThemeSet reports that a config layer named the theme. When none
	// did, the app follows the terminal's background (light terminals
	// get the light theme). Never written.
	ThemeSet bool `toml:"-"`
	// Engine is the workspace default engine (ADR-0019), "cli:<name>".
	// Empty means agents must name an engine in their manifest; an agent
	// that omits `engine` inherits this one.
	Engine string `toml:"engine,omitempty"`
	// Scopes is the workspace capability layer (F-030 P2): scope→effect
	// overrides applied under team and agent scopes.
	Scopes map[string]string `toml:"scopes,omitempty"`
	// Keys remaps keys (F-058): the key pressed → the key DHI acts on,
	// e.g. "ctrl+k" = "ctrl+p". Merged key by key across layers.
	Keys      map[string]string `toml:"keys,omitempty"`
	Editor    Editor            `toml:"editor"`
	Worktrees Worktrees         `toml:"worktrees"`
	Terminal  Terminal          `toml:"terminal"`
	Security  Security          `toml:"security"`
	Agents    Agents            `toml:"agents"`
	Budgets   Budgets           `toml:"budgets"`
	Memory    Memory            `toml:"memory"`
	Profile   Profile           `toml:"profile"`
	// Conventions is the team-style layer (F-042): branch names, commit
	// format, copyright header, PR text. It lives in its own tracked file
	// (ConventionsPath), so the personal config never serialises it.
	Conventions conventions.Config `toml:"-"`
}

// Defaults returns the built-in baseline every layer merges onto.
func Defaults() Config {
	return Config{
		Schema:               SchemaVersion,
		Theme:                theme.Dark().Name,
		DesktopNotifications: true,
		OfficeFirst:          true,
		Editor:               Editor{TabWidth: 4, LineNumbers: true, Autosave: AutosaveOff, RestoreSession: true, Breadcrumbs: true, InlineCompletion: true},
		Terminal:             Terminal{Scrollback: 1000},
		Security:             Security{Sandbox: SandboxAuto},
		Agents:               Agents{Resume: true, Autonomy: AutonomyEnvelope, NativeWeb: WebDeny, MCPTools: MCPAuto, MaxIterations: 3, StallSeconds: 900, Reflect: true},
		Memory:               DefaultMemory(),
		Conventions:          conventions.Defaults(),
	}
}

// DefaultMemory is the shipped memory policy (F-078).
func DefaultMemory() Memory {
	return Memory{PromptTokens: 24000, SessionTokens: 160000, JournalMax: 400,
		LessonsMax: 200, PinnedMax: 10, DecayDays: 30}
}

// Known reports the accepted top-level keys (for doctor warnings).
func Known() []string {
	return []string{"schema", "theme", "reduced_motion", "desktop_notifications", "office_first", "engine", "editor",
		"terminal", "security", "editor.tab_width", "editor.line_numbers", "editor.wrap", "editor.autosave", "editor.blame", "editor.inlay_hints", "editor.semantic_tokens", "editor.breadcrumbs", "editor.sticky_scroll", "editor.inline_completion", "editor.restore_session",
		"worktrees", "worktrees.root",
		"terminal.scrollback", "security.sandbox",
		"agents", "agents.max_turns", "agents.resume", "agents.autonomy", "agents.native_web", "agents.mcp_tools",
		"agents.max_iterations", "agents.stall_seconds", "agents.reflect", "agents.reflect_model", "agents.trace_prompts",
		"memory", "memory.prompt_tokens", "memory.session_tokens", "memory.journal_max",
		"memory.lessons_max", "memory.pinned_max", "memory.decay_days",
		"budgets", "budgets.task_usd", "budgets.task_tokens",
		"budgets.agent_day_usd", "budgets.workspace_day_usd",
		"profile", "profile.role", "profile.writing", "profile.writing.tone", "profile.writing.length",
		"profile.writing.emoji", "profile.writing.language", "profile.reading", "profile.reading.order",
		"profile.reading.format", "profile.reading.detail", "profile.reading.humour",
		"scopes.read", "scopes.write", "scopes.exec", "scopes.network",
		"scopes.git", "scopes.push", "scopes.admin",
		"conventions.branch.task", "conventions.branch.review",
		"conventions.commit.format", "conventions.commit.ticket_pattern",
		"conventions.commit.max_subject", "conventions.commit.co_author",
		"conventions.commit.co_author_enabled",
		"conventions.copyright.enabled", "conventions.copyright.holder",
		"conventions.copyright.license", "conventions.copyright.year",
		"conventions.pr.title", "conventions.pr.body",
		"conventions.worktree.task", "conventions.commit.subject", "conventions.commit.body", "conventions.commit.body_format", "conventions.active"}
}

// templateFields are the keys a [conventions.templates.<name>] table may
// carry (F-075).
var templateFields = map[string]bool{
	"description": true, "branch.task": true, "branch.review": true, "worktree.task": true,
	"commit.format": true, "commit.ticket_pattern": true, "commit.subject": true, "commit.body": true,
	"commit.body_format": true, "pr.title": true, "pr.body": true,
}

// knownTemplateKey accepts conventions.templates.<name>.<field>.
func knownTemplateKey(dotted string) bool {
	rest, ok := strings.CutPrefix(dotted, "conventions.templates.")
	if !ok {
		return false
	}
	_, field, ok := strings.Cut(rest, ".")
	return ok && templateFields[field]
}

// ConventionsFile is the name of the conventions layer that sits next to
// a config file. The workspace copy (.dhi/conventions.toml) is tracked —
// it is the team's shared contract; the user copy is personal.
const ConventionsFile = "conventions.toml"

// ConventionsPath returns the conventions file paired with a config path
// ("" stays "").
func ConventionsPath(configPath string) string {
	if configPath == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(configPath), ConventionsFile)
}

// Load merges defaults ← user ← user conventions ← team conventions
// (workspace .dhi/conventions.toml, tracked) ← workspace config
// (.dhi/config.toml, personal). Missing files are fine; malformed files
// surface as errors naming the offending path.
func Load(userPath, wsPath string) (Config, error) {
	cfg := Defaults()
	for _, path := range []string{userPath, ConventionsPath(userPath),
		ConventionsPath(wsPath), wsPath} {
		if path == "" {
			continue
		}
		data, err := os.ReadFile(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return cfg, fmt.Errorf("settings: read %s: %w", path, err)
		}
		var layer fileLayer
		if _, err := toml.Decode(string(data), &layer); err != nil {
			return cfg, fmt.Errorf("settings: parse %s: %w", path, err)
		}
		// Strict mode (ADR-0011): unknown keys refuse instead of warn.
		if unknown, err := UnknownKeys(data); err != nil {
			return cfg, fmt.Errorf("settings: %s: %w", path, err)
		} else if len(unknown) > 0 {
			return cfg, fmt.Errorf("settings: unknown keys in %s: %s (fix or remove them)",
				path, strings.Join(unknown, ", "))
		}
		if filepath.Base(path) == ConventionsFile {
			if err := onlyConventions(data); err != nil {
				return cfg, fmt.Errorf("settings: %s: %w", path, err)
			}
		}
		layer.mergeInto(&cfg)
	}
	if err := validate(cfg); err != nil {
		return cfg, err
	}
	return cfg, nil
}

// LiveConventions serves the layered conventions and re-reads them when any
// of the files behind them (user config, user conventions, team conventions,
// workspace config) changes, so a Settings edit — or a hand edit of the
// tracked .dhi/conventions.toml — governs the running crew without a restart
// (F-052). A broken edit keeps the previous rules; Err() names the problem.
func LiveConventions(userPath, wsPath string, initial conventions.Config) *conventions.Live {
	paths := []string{userPath, ConventionsPath(userPath), ConventionsPath(wsPath), wsPath}
	fingerprint := func() string {
		var b strings.Builder
		for _, p := range paths {
			if p == "" {
				continue
			}
			if st, err := os.Stat(p); err == nil {
				fmt.Fprintf(&b, "%s|%d|%d;", p, st.Size(), st.ModTime().UnixNano())
			}
		}
		return b.String()
	}
	return conventions.NewLive(initial, fingerprint, func() (conventions.Config, error) {
		c, err := Load(userPath, wsPath)
		return c.Conventions, err
	})
}

// Live returns the merged config, re-read whenever one of its files
// changed (a stat per call; the last good config while a file is
// invalid). The editor reads tab width, line numbers and scrollback
// through it, so a change in Settings shows at once (F-116).
func Live(userPath, wsPath string, initial Config) func() Config {
	var (
		mu   sync.Mutex
		last = initial
		fp   string
	)
	stamp := func() string {
		var b strings.Builder
		for _, p := range []string{userPath, wsPath} {
			if p == "" {
				continue
			}
			if st, err := os.Stat(p); err == nil {
				fmt.Fprintf(&b, "%s|%d|%d;", p, st.Size(), st.ModTime().UnixNano())
			}
		}
		return b.String()
	}
	fp = stamp()
	return func() Config {
		mu.Lock()
		defer mu.Unlock()
		if now := stamp(); now != fp {
			fp = now
			if c, err := Load(userPath, wsPath); err == nil {
				last = c
			}
		}
		return last
	}
}

// validate rejects invalid merged values by name — no silent
// substitution (F-011). Every branch names the offending key + value.
func validate(c Config) error {
	if c.Schema != SchemaVersion {
		return fmt.Errorf("settings: schema %d, want %d", c.Schema, SchemaVersion)
	}
	if !themeExists(c.Theme) {
		return fmt.Errorf("settings: unknown theme %q (want one of: %s)",
			c.Theme, strings.Join(ThemeNames(), ", "))
	}
	if c.Editor.TabWidth <= 0 || c.Editor.TabWidth > 16 {
		return fmt.Errorf("settings: editor.tab_width %d out of range 1..16", c.Editor.TabWidth)
	}
	switch c.Editor.Autosave {
	case AutosaveOff, AutosaveDelay, AutosaveFocus:
	default:
		return fmt.Errorf("settings: editor.autosave %q (want %s, %s or %s)",
			c.Editor.Autosave, AutosaveOff, AutosaveDelay, AutosaveFocus)
	}
	if c.Terminal.Scrollback < 100 {
		return fmt.Errorf("settings: terminal.scrollback %d below minimum 100", c.Terminal.Scrollback)
	}
	switch c.Security.Sandbox {
	case SandboxAuto, SandboxOff:
	default:
		return fmt.Errorf("settings: security.sandbox %q (want %q or %q)",
			c.Security.Sandbox, SandboxAuto, SandboxOff)
	}
	for name, eff := range c.Scopes {
		if _, err := scopes.ParseScope(name); err != nil {
			return fmt.Errorf("settings: scopes.%s: %w", name, err)
		}
		if _, err := scopes.ParseEffect(eff); err != nil {
			return fmt.Errorf("settings: scopes.%s: %w", name, err)
		}
	}
	for k, v := range c.Keys {
		switch {
		case k == "" || v == "":
			return fmt.Errorf("settings: keys: %q = %q: both keys must be named", k, v)
		case strings.ContainsAny(k+v, " \t") && k != "space" && v != "space":
			return fmt.Errorf("settings: keys.%s: write keys like \"ctrl+k\" or \"space\", without spaces", k)
		case k == "ctrl+c" || v == "ctrl+c":
			return fmt.Errorf("settings: keys.%s: ctrl+c always quits and cannot be remapped", k)
		}
	}
	switch c.Agents.NativeWeb {
	case WebDeny, WebAllow:
	default:
		return fmt.Errorf("settings: agents.native_web %q (want %q or %q)", c.Agents.NativeWeb, WebDeny, WebAllow)
	}
	switch c.Agents.MCPTools {
	case MCPAuto, MCPDirect, MCPCode:
	default:
		return fmt.Errorf("settings: agents.mcp_tools %q (want %q, %q or %q)", c.Agents.MCPTools, MCPAuto, MCPDirect, MCPCode)
	}
	if c.Agents.MaxTurns < 0 || c.Agents.MaxTurns > 500 {
		return fmt.Errorf("settings: agents.max_turns %d out of range 0..500 (0 = the CLI default)", c.Agents.MaxTurns)
	}
	switch c.Agents.Autonomy {
	case AutonomyEnvelope, AutonomyAsk:
	default:
		return fmt.Errorf("settings: agents.autonomy %q (want %q or %q)", c.Agents.Autonomy, AutonomyEnvelope, AutonomyAsk)
	}
	if c.Agents.MaxIterations < 1 || c.Agents.MaxIterations > 10 {
		return fmt.Errorf("settings: agents.max_iterations %d out of range 1..10", c.Agents.MaxIterations)
	}
	if c.Agents.StallSeconds != 0 && (c.Agents.StallSeconds < 60 || c.Agents.StallSeconds > 7200) {
		return fmt.Errorf("settings: agents.stall_seconds %d: 0 (off) or 60..7200", c.Agents.StallSeconds)
	}
	for key, v := range map[string]float64{
		"budgets.task_usd": c.Budgets.TaskUSD, "budgets.task_tokens": float64(c.Budgets.TaskTokens),
		"budgets.agent_day_usd": c.Budgets.AgentDayUSD, "budgets.workspace_day_usd": c.Budgets.WorkspaceDayUSD,
	} {
		if v < 0 {
			return fmt.Errorf("settings: %s %v is negative (0 = no limit)", key, v)
		}
	}
	for key, r := range map[string][3]int{
		"memory.prompt_tokens":  {c.Memory.PromptTokens, 4000, 400000},
		"memory.session_tokens": {c.Memory.SessionTokens, 20000, 2000000},
		"memory.journal_max":    {c.Memory.JournalMax, 50, 100000},
		"memory.lessons_max":    {c.Memory.LessonsMax, 10, 10000},
		"memory.pinned_max":     {c.Memory.PinnedMax, 0, 100},
		"memory.decay_days":     {c.Memory.DecayDays, 1, 3650},
	} {
		if r[0] < r[1] || r[0] > r[2] {
			return fmt.Errorf("settings: %s %d out of range %d..%d", key, r[0], r[1], r[2])
		}
	}
	for key, v := range map[string][2]any{
		"profile.writing.tone":   {c.Profile.Writing.Tone, principal.Tones},
		"profile.writing.length": {c.Profile.Writing.Length, principal.Lengths},
		"profile.reading.order":  {c.Profile.Reading.Order, principal.Orders},
		"profile.reading.format": {c.Profile.Reading.Format, principal.Formats},
		"profile.reading.detail": {c.Profile.Reading.Detail, principal.Details},
		"profile.reading.humour": {c.Profile.Reading.Humour, principal.Humours},
	} {
		val, choices := v[0].(string), v[1].([]string)
		if val != "" && !slices.Contains(choices, val) {
			return fmt.Errorf("settings: %s %q (want one of: %s)", key, val, strings.Join(choices, ", "))
		}
	}
	if err := c.Conventions.Validate(); err != nil {
		return fmt.Errorf("settings: conventions.%w", err)
	}
	if c.Engine != "" {
		kind, name, ok := strings.Cut(strings.TrimSpace(c.Engine), ":")
		if !ok || kind != "cli" || !engineNameRe.MatchString(name) {
			return fmt.Errorf("settings: engine %q must be \"cli:<name>\" (lowercase [a-z0-9._-])", c.Engine)
		}
	}
	return nil
}

// engineNameRe matches a valid engine CLI name (registration is checked
// by the runtime and doctor, which own the adapter registry).
var engineNameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)

// LoadBestEffort returns defaults merged with whatever parsed, plus the
// first error — for diagnostics (doctor) that must report ON a broken
// install rather than refuse to run. Production boot uses Load.
func LoadBestEffort(userPath, wsPath string) (Config, error) {
	cfg, err := Load(userPath, wsPath)
	if err == nil {
		return cfg, nil
	}
	return Defaults(), err
}

// fileLayer decodes one TOML document; pointers distinguish "unset"
// from false/zero so later layers only override what they set.
type fileLayer struct {
	Schema               int               `toml:"schema"`
	Theme                string            `toml:"theme"`
	ReducedMotion        *bool             `toml:"reduced_motion"`
	DesktopNotifications *bool             `toml:"desktop_notifications"`
	OfficeFirst          *bool             `toml:"office_first"`
	Engine               string            `toml:"engine"`
	Scopes               map[string]string `toml:"scopes"`
	Keys                 map[string]string `toml:"keys"`
	Editor               struct {
		TabWidth         int                       `toml:"tab_width"`
		LineNumbers      *bool                     `toml:"line_numbers"`
		Wrap             *bool                     `toml:"wrap"`
		Autosave         string                    `toml:"autosave"`
		Blame            *bool                     `toml:"blame"`
		InlayHints       *bool                     `toml:"inlay_hints"`
		SemanticTokens   *bool                     `toml:"semantic_tokens"`
		Breadcrumbs      *bool                     `toml:"breadcrumbs"`
		StickyScroll     *bool                     `toml:"sticky_scroll"`
		InlineCompletion *bool                     `toml:"inline_completion"`
		RestoreSession   *bool                     `toml:"restore_session"`
		Languages        map[string]LanguageConfig `toml:"languages"`
	} `toml:"editor"`
	Worktrees struct {
		Root string `toml:"root"`
	} `toml:"worktrees"`
	Terminal struct {
		Scrollback int `toml:"scrollback"`
	} `toml:"terminal"`
	Security struct {
		Sandbox string `toml:"sandbox"`
	} `toml:"security"`
	Agents struct {
		MaxTurns      *int    `toml:"max_turns"`
		Resume        *bool   `toml:"resume"`
		Autonomy      *string `toml:"autonomy"`
		NativeWeb     *string `toml:"native_web"`
		MCPTools      *string `toml:"mcp_tools"`
		MaxIterations *int    `toml:"max_iterations"`
		StallSeconds  *int    `toml:"stall_seconds"`
		Reflect       *bool   `toml:"reflect"`
		ReflectModel  *string `toml:"reflect_model"`
		TracePrompts  *bool   `toml:"trace_prompts"`
	} `toml:"agents"`
	Budgets struct {
		TaskUSD         *float64 `toml:"task_usd"`
		TaskTokens      *int     `toml:"task_tokens"`
		AgentDayUSD     *float64 `toml:"agent_day_usd"`
		WorkspaceDayUSD *float64 `toml:"workspace_day_usd"`
	} `toml:"budgets"`
	Profile struct {
		Role    string `toml:"role"`
		Writing struct {
			Tone     string `toml:"tone"`
			Length   string `toml:"length"`
			Emoji    *bool  `toml:"emoji"`
			Language string `toml:"language"`
		} `toml:"writing"`
		Reading struct {
			Order  string `toml:"order"`
			Format string `toml:"format"`
			Detail string `toml:"detail"`
			Humour string `toml:"humour"`
		} `toml:"reading"`
	} `toml:"profile"`
	Memory struct {
		PromptTokens  *int `toml:"prompt_tokens"`
		SessionTokens *int `toml:"session_tokens"`
		JournalMax    *int `toml:"journal_max"`
		LessonsMax    *int `toml:"lessons_max"`
		PinnedMax     *int `toml:"pinned_max"`
		DecayDays     *int `toml:"decay_days"`
	} `toml:"memory"`
	Conventions struct {
		Branch struct {
			Task   string `toml:"task"`
			Review string `toml:"review"`
		} `toml:"branch"`
		Worktree struct {
			Task string `toml:"task"`
		} `toml:"worktree"`
		Commit struct {
			Format        string `toml:"format"`
			TicketPattern string `toml:"ticket_pattern"`
			MaxSubject    int    `toml:"max_subject"`
			CoAuthor      string `toml:"co_author"`
			// A pointer, so a layer can switch the trailer off explicitly.
			CoAuthorEnabled *bool `toml:"co_author_enabled"`
			// A pointer, so a layer can set free subjects ("") explicitly.
			Subject *string `toml:"subject"`
			// Likewise the body example (F-082) and the body format (F-182).
			Body       *string `toml:"body"`
			BodyFormat *string `toml:"body_format"`
		} `toml:"commit"`
		Copyright struct {
			Enabled *bool  `toml:"enabled"`
			Holder  string `toml:"holder"`
			License string `toml:"license"`
			Year    string `toml:"year"`
		} `toml:"copyright"`
		PR struct {
			Title string `toml:"title"`
			Body  string `toml:"body"`
		} `toml:"pr"`
		// Templates merge by name across layers (F-075).
		Templates map[string]conventions.Template `toml:"templates"`
		Active    string                          `toml:"active"`
	} `toml:"conventions"`
}

// setStr overwrites dst with a trimmed non-empty layer value.
func setStr(dst *string, v string) {
	if v = strings.TrimSpace(v); v != "" {
		*dst = v
	}
}

func (f fileLayer) mergeInto(dst *Config) {
	if f.Schema != 0 {
		dst.Schema = f.Schema
	}
	if f.Theme != "" {
		dst.Theme = CanonicalTheme(strings.TrimSpace(f.Theme))
		dst.ThemeSet = true
	}
	if f.ReducedMotion != nil {
		dst.ReducedMotion = *f.ReducedMotion
	}
	if f.DesktopNotifications != nil {
		dst.DesktopNotifications = *f.DesktopNotifications
	}
	if f.OfficeFirst != nil {
		dst.OfficeFirst = *f.OfficeFirst
	}
	if f.Engine != "" {
		dst.Engine = strings.TrimSpace(f.Engine)
	}
	if f.Scopes != nil {
		dst.Scopes = f.Scopes
	}
	for k, v := range f.Keys { // per key: a workspace remap adds to the user's
		if dst.Keys == nil {
			dst.Keys = map[string]string{}
		}
		dst.Keys[strings.TrimSpace(k)] = strings.TrimSpace(v)
	}
	setStr(&dst.Profile.Role, f.Profile.Role)
	setStr(&dst.Profile.Writing.Tone, f.Profile.Writing.Tone)
	setStr(&dst.Profile.Writing.Length, f.Profile.Writing.Length)
	setStr(&dst.Profile.Writing.Language, f.Profile.Writing.Language)
	if f.Profile.Writing.Emoji != nil {
		dst.Profile.Writing.Emoji = *f.Profile.Writing.Emoji
	}
	setStr(&dst.Profile.Reading.Order, f.Profile.Reading.Order)
	setStr(&dst.Profile.Reading.Format, f.Profile.Reading.Format)
	setStr(&dst.Profile.Reading.Detail, f.Profile.Reading.Detail)
	setStr(&dst.Profile.Reading.Humour, f.Profile.Reading.Humour)
	if f.Editor.TabWidth != 0 {
		dst.Editor.TabWidth = f.Editor.TabWidth
	}
	if f.Editor.LineNumbers != nil {
		dst.Editor.LineNumbers = *f.Editor.LineNumbers
	}
	if f.Editor.Wrap != nil {
		dst.Editor.Wrap = *f.Editor.Wrap
	}
	setStr(&dst.Editor.Autosave, f.Editor.Autosave)
	if f.Editor.Blame != nil {
		dst.Editor.Blame = *f.Editor.Blame
	}
	if f.Editor.InlayHints != nil {
		dst.Editor.InlayHints = *f.Editor.InlayHints
	}
	if f.Editor.SemanticTokens != nil {
		dst.Editor.SemanticTokens = *f.Editor.SemanticTokens
	}
	if f.Editor.Breadcrumbs != nil {
		dst.Editor.Breadcrumbs = *f.Editor.Breadcrumbs
	}
	if f.Editor.StickyScroll != nil {
		dst.Editor.StickyScroll = *f.Editor.StickyScroll
	}
	if f.Editor.InlineCompletion != nil {
		dst.Editor.InlineCompletion = *f.Editor.InlineCompletion
	}
	if f.Editor.RestoreSession != nil {
		dst.Editor.RestoreSession = *f.Editor.RestoreSession
	}
	for id, lc := range f.Editor.Languages { // a later layer replaces a language wholesale
		if dst.Editor.Languages == nil {
			dst.Editor.Languages = map[string]LanguageConfig{}
		}
		dst.Editor.Languages[strings.ToLower(strings.TrimSpace(id))] = lc
	}
	if f.Worktrees.Root != "" {
		dst.Worktrees.Root = strings.TrimSpace(f.Worktrees.Root)
	}
	if f.Terminal.Scrollback != 0 {
		dst.Terminal.Scrollback = f.Terminal.Scrollback
	}
	if f.Security.Sandbox != "" {
		dst.Security.Sandbox = strings.TrimSpace(f.Security.Sandbox)
	}
	// Pointers: a later layer may set a limit back to 0 (no limit).
	setPtr(&dst.Agents.MaxTurns, f.Agents.MaxTurns)
	setPtr(&dst.Agents.Resume, f.Agents.Resume)
	setPtr(&dst.Agents.Autonomy, f.Agents.Autonomy)
	setPtr(&dst.Agents.NativeWeb, f.Agents.NativeWeb)
	setPtr(&dst.Agents.MCPTools, f.Agents.MCPTools)
	setPtr(&dst.Agents.MaxIterations, f.Agents.MaxIterations)
	setPtr(&dst.Agents.StallSeconds, f.Agents.StallSeconds)
	setPtr(&dst.Agents.Reflect, f.Agents.Reflect)
	setPtr(&dst.Agents.ReflectModel, f.Agents.ReflectModel)
	setPtr(&dst.Agents.TracePrompts, f.Agents.TracePrompts)
	setPtr(&dst.Budgets.TaskUSD, f.Budgets.TaskUSD)
	setPtr(&dst.Budgets.TaskTokens, f.Budgets.TaskTokens)
	setPtr(&dst.Budgets.AgentDayUSD, f.Budgets.AgentDayUSD)
	setPtr(&dst.Budgets.WorkspaceDayUSD, f.Budgets.WorkspaceDayUSD)
	setPtr(&dst.Memory.PromptTokens, f.Memory.PromptTokens)
	setPtr(&dst.Memory.SessionTokens, f.Memory.SessionTokens)
	setPtr(&dst.Memory.JournalMax, f.Memory.JournalMax)
	setPtr(&dst.Memory.LessonsMax, f.Memory.LessonsMax)
	setPtr(&dst.Memory.PinnedMax, f.Memory.PinnedMax)
	setPtr(&dst.Memory.DecayDays, f.Memory.DecayDays)
	cv, d := f.Conventions, &dst.Conventions
	setStr(&d.Branch.Task, cv.Branch.Task)
	setStr(&d.Branch.Review, cv.Branch.Review)
	setStr(&d.Worktree.Task, cv.Worktree.Task)
	setPtr(&d.Commit.Subject, cv.Commit.Subject)
	setPtr(&d.Commit.Body, cv.Commit.Body)
	setPtr(&d.Commit.BodyFormat, cv.Commit.BodyFormat)
	for name, t := range cv.Templates {
		if d.Templates == nil {
			d.Templates = map[string]conventions.Template{}
		}
		d.Templates[name] = t
	}
	setStr(&d.Active, cv.Active)
	setStr(&d.Commit.Format, cv.Commit.Format)
	setStr(&d.Commit.TicketPattern, cv.Commit.TicketPattern)
	setStr(&d.Commit.CoAuthor, cv.Commit.CoAuthor)
	if cv.Commit.CoAuthorEnabled != nil {
		d.Commit.CoAuthorEnabled = *cv.Commit.CoAuthorEnabled
	}
	if cv.Commit.MaxSubject != 0 {
		d.Commit.MaxSubject = cv.Commit.MaxSubject
	}
	if cv.Copyright.Enabled != nil {
		d.Copyright.Enabled = *cv.Copyright.Enabled
	}
	setStr(&d.Copyright.Holder, cv.Copyright.Holder)
	setStr(&d.Copyright.License, cv.Copyright.License)
	setStr(&d.Copyright.Year, cv.Copyright.Year)
	setStr(&d.PR.Title, cv.PR.Title)
	setStr(&d.PR.Body, cv.PR.Body)
}

// themeExists checks the theme registry (kept here to avoid an import
// cycle from theme → settings).
var themeRegistry = map[string]func() theme.Tokens{
	theme.Dark().Name:         theme.Dark,
	theme.Light().Name:        theme.Light,
	theme.HighContrast().Name: theme.HighContrast,
}

// ThemeNames lists the registered themes in a stable display order
// (default first), for pickers and error messages.
func ThemeNames() []string {
	return []string{theme.Dark().Name, theme.Light().Name, theme.HighContrast().Name}
}

// themeAliases maps retired theme names to their successors (ADR-0041),
// so configs written before the DHI identity still load.
var themeAliases = map[string]string{
	"dark-futuristic": theme.Dark().Name,
	"light-paper":     theme.Light().Name,
}

// CanonicalTheme returns the current name for a theme name, resolving
// retired aliases; other names pass through unchanged.
func CanonicalTheme(name string) string {
	if to, ok := themeAliases[name]; ok {
		return to
	}
	return name
}

func themeExists(name string) bool {
	_, ok := themeRegistry[name]
	return ok
}

// Apply sets the live theme from c.Theme (unknown names keep current)
// and the live reduced-motion switch from c.ReducedMotion (F-012);
// surfaces read theme.Motion, so a Settings toggle takes effect on the
// next frame.
func (c Config) Apply() {
	if fn, ok := themeRegistry[c.Theme]; ok {
		theme.Current = fn()
	}
	theme.SetMotion(!c.ReducedMotion)
	theme.SetNotify(c.DesktopNotifications)
}

// FollowBackground picks the live theme from the terminal background when
// no config layer named one: light terminals get the light theme. It
// does nothing when the user chose a theme.
func (c Config) FollowBackground(dark bool) {
	if c.ThemeSet {
		return
	}
	if dark {
		theme.Current = theme.Dark()
	} else {
		theme.Current = theme.Light()
	}
}

// UnknownKeys parses data and returns top-level/dotted keys not in the
// schema — doctor surfaces these as warnings (F-006 acceptance).
func UnknownKeys(data []byte) ([]string, error) {
	var raw map[string]any
	if _, err := toml.Decode(string(data), &raw); err != nil {
		return nil, err
	}
	known := map[string]bool{}
	for _, k := range Known() {
		known[k] = true
	}
	var out []string
	var walk func(prefix string, m map[string]any)
	walk = func(prefix string, m map[string]any) {
		for k, v := range m {
			dotted := k
			if prefix != "" {
				dotted = prefix + "." + k
			}
			if sub, ok := v.(map[string]any); ok {
				walk(dotted, sub)
				continue
			}
			if !known[dotted] && !knownLanguageKey(dotted) && !knownTemplateKey(dotted) && !strings.HasPrefix(dotted, "keys.") {
				out = append(out, dotted)
			}
		}
	}
	walk("", raw)
	sortStrings(out)
	return out, nil
}

// knownLanguageKey accepts editor.languages.<id>.<key> for the documented keys.
func knownLanguageKey(dotted string) bool {
	rest, ok := strings.CutPrefix(dotted, "editor.languages.")
	if !ok {
		return false
	}
	i := strings.LastIndex(rest, ".")
	return i > 0 && languageKeys[rest[i+1:]]
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

// Save writes cfg as TOML with a leading comment.
func (c Config) Save(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("settings: save: %w", err)
	}
	if !c.ThemeSet {
		c.Theme = "" // never chosen: keep following the terminal (F-055)
	}
	var sb strings.Builder
	sb.WriteString("# DHI configuration (hand-editable)\n")
	if err := toml.NewEncoder(&sb).Encode(c); err != nil {
		return fmt.Errorf("settings: encode: %w", err)
	}
	if err := os.WriteFile(path, []byte(sb.String()), 0o644); err != nil {
		return fmt.Errorf("settings: save: %w", err)
	}
	return nil
}

// onlyConventions rejects a conventions file carrying anything but
// [conventions.*] — it is a shared, tracked contract, not a second config.
func onlyConventions(data []byte) error {
	var raw map[string]any
	if _, err := toml.Decode(string(data), &raw); err != nil {
		return err
	}
	for k := range raw {
		if k != "conventions" {
			return fmt.Errorf("only [conventions.*] is allowed here, found %q", k)
		}
	}
	return nil
}

// SaveConventions writes the conventions table to path in full — the file
// is an explicit, readable contract, so defaults are written too.
func SaveConventions(path string, c conventions.Config) error {
	if err := c.Validate(); err != nil {
		return fmt.Errorf("settings: conventions: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("settings: save conventions: %w", err)
	}
	var sb strings.Builder
	sb.WriteString("# DHI team conventions (tracked; hand-editable)\n")
	if err := toml.NewEncoder(&sb).Encode(map[string]any{"conventions": c}); err != nil {
		return fmt.Errorf("settings: encode conventions: %w", err)
	}
	return os.WriteFile(path, []byte(sb.String()), 0o644)
}

// setPtr copies *src into *dst when a layer set it.
func setPtr[T any](dst *T, src *T) {
	if src != nil {
		*dst = *src
	}
}

// Check validates a merged config the way Load does (F-084: Settings
// checks a typed value before saving it).
func Check(c Config) error { return validate(c) }
