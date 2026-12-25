// Package editor is DHI's IDE surface (F-002): multi-repo file navigation,
// modal buffers, terminal drawer, git view, chat sidebar, preview. This
// chunk ships component 1 — workspace nav tree grouped by member repo,
// fuzzy find, and cross-repo ripgrep search; buffers/terminal/git/chat
// land in later M2 chunks.
package editor

import (
	"context"
	"fmt"
	"github.com/drjzlyan/dhi/internal/checkpoint"
	"github.com/drjzlyan/dhi/internal/editorconfig"
	"github.com/drjzlyan/dhi/internal/editshim"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"github.com/drjzlyan/dhi/internal/agentkit/crew"
	"github.com/drjzlyan/dhi/internal/agentkit/runtime"
	"github.com/drjzlyan/dhi/internal/fuzzy"
	"github.com/drjzlyan/dhi/internal/gitcore"
	"github.com/drjzlyan/dhi/internal/langserver"
	"github.com/drjzlyan/dhi/internal/localhistory"
	"github.com/drjzlyan/dhi/internal/lsp"
	"github.com/drjzlyan/dhi/internal/preview"
	"github.com/drjzlyan/dhi/internal/search"
	"github.com/drjzlyan/dhi/internal/swapfile"
	"github.com/drjzlyan/dhi/internal/testrun"
	"github.com/drjzlyan/dhi/internal/textbuf"
	"github.com/drjzlyan/dhi/internal/tui/branding"
	"github.com/drjzlyan/dhi/internal/tui/kit"
	"github.com/drjzlyan/dhi/internal/tui/surfaces"
	"github.com/drjzlyan/dhi/internal/tui/theme"
	"github.com/drjzlyan/dhi/internal/tutorial"
	"github.com/drjzlyan/dhi/internal/unread"
	"github.com/drjzlyan/dhi/internal/workspace"
)

const (
	findCapRows = 200 // finder result rows rendered
	indexCap    = 20000
	// agentEditWindow is how long an agent-applied edit keeps its
	// active-editing indicator visible (F-035 Part B).
	agentEditWindow = 6 * time.Second
	// largeFileThreshold is the file size at which we ask before opening (F-138).
	largeFileThreshold = 5 << 20 // 5 MiB
	// binarySniff is how much of a file is read to tell text from binary.
	binarySniff = 8 << 10
)

// pendingFileOpen tracks a large file awaiting confirmation before opening (F-138).
type pendingFileOpen struct {
	node *node
	size int64
}

type mode uint8

const (
	modeNav mode = iota
	modeFind
	modeSearchQuery
	modeResults
	modeSymbols
	modeTests
	modeDebug
	modeTasks
	modeWorkspaceSyms
	modeCalls // :calls call-hierarchy tree (F-173)
)

// Option configures optional editor capabilities.
type Option func(*Model)

// WithSearcher enables cross-repo search (ripgrep from the user's PATH).
func WithSearcher(s search.Searcher) Option {
	return func(m *Model) { m.searcher = s }
}

// WithTermEnv sets a fixed environment for terminals, tests, the
// debugger and formatters.
func WithTermEnv(env []string) Option {
	return func(m *Model) { m.termEnv = func() []string { return env } }
}

// WithTermEnvFunc reads the environment at every start, so a reloaded
// shell environment (F-109) reaches the next terminal or test run.
func WithTermEnvFunc(fn func() []string) Option {
	return func(m *Model) { m.termEnv = fn }
}

// env is the environment for child processes (nil when none was given).
func (m *Model) env() []string {
	if m.termEnv == nil {
		return nil
	}
	return m.termEnv()
}

// WithLSP enables language-server integration (nil disables).
func WithLSP(mgr *lsp.Manager) Option {
	return func(m *Model) { m.lspMgr = mgr }
}

// SetEmitter implements surfaces.Emitter: the shell learns what the user
// just did so a running tutorial can advance on the real action.
func (m *Model) SetEmitter(fn func(event string)) { m.emit = fn }

// act reports one user action (UI goroutine only).
func (m *Model) act(event string) {
	if m.emit != nil {
		m.emit(event)
	}
}

// WithLanguages sets the language table (built-ins plus the user's
// [editor.languages] overrides). Without it the built-ins apply.
func WithLanguages(r langserver.Registry) Option {
	return func(m *Model) { m.langs = r }
}

// Prefs are the editor and terminal settings the view reads live (F-116).
type Prefs struct {
	TabWidth    int
	LineNumbers bool
	Wrap        bool   // soft word wrap (F-136)
	Autosave    string // "off", "delay" or "focus" (F-142)
	Blame       bool   // inline blame on the cursor line (F-143)
	InlayHints  bool   // LSP inlay hints, dimmed inline (F-169)
	// SemanticTokens layers the server's semantic colours over syntax (F-173).
	SemanticTokens bool
	Breadcrumbs    bool // symbol path of the cursor in the buffer title (F-175)
	// StickyScroll pins the enclosing symbols' headers at the top of the pane (F-175).
	StickyScroll bool
	// InlineCompletion shows the server's inline completion as ghost text (F-181).
	InlineCompletion bool
	// RestoreSession saves the open tabs and split on quit and reopens them
	// on launch (F-149).
	RestoreSession bool
	Scrollback     int
}

// DefaultPrefs match the settings defaults.
var DefaultPrefs = Prefs{TabWidth: 4, LineNumbers: true, Breadcrumbs: true, InlineCompletion: true, RestoreSession: true, Scrollback: 1000}

// WithPrefs reads the editor settings at each render, so a change in
// Settings shows at once.
func WithPrefs(fn func() Prefs) Option {
	return func(m *Model) { m.prefs = fn }
}

func (m *Model) editorPrefs() Prefs {
	p := DefaultPrefs
	if m.prefs != nil {
		p = m.prefs()
	}
	if p.TabWidth <= 0 || p.TabWidth > 16 {
		p.TabWidth = DefaultPrefs.TabWidth
	}
	if p.Scrollback < 100 {
		p.Scrollback = DefaultPrefs.Scrollback
	}
	return p
}

// WithChat attaches the agent runtime powering the crew sidebar (F-007).
// nil leaves ctrl+a inert.
func WithChat(rt *runtime.Runtime) Option {
	return func(m *Model) {
		m.chat = newChat(rt)
		m.chat.expand, m.chat.suggest = m.expandMentions, m.mentionSuggestions // F-120
	}
}

// WithCrewProblem tells the editor why the roster's agents cannot start
// (F-185): ctrl+a then names the reason and opens the step that fixes it.
func WithCrewProblem(p crew.Problem) Option { return func(m *Model) { m.crew = p } }

// SecretSaver stores a secret an agent asked for (F-089); the editor's
// crew chat collects it masked, like the workspace chat (F-104).
type SecretSaver interface {
	SetIn(root, name, value string) error
}

// WithSecrets lets the crew chat answer secret requests.
func WithSecrets(s SecretSaver) Option {
	return func(m *Model) {
		if m.chat != nil && s != nil {
			m.chat.secrets = s
			if m.ws != nil {
				m.chat.root = m.ws.Root
			}
		}
	}
}

// WithUnread shares the F-017 read-mark store with the chat sidebar so
// both surfaces see one read state (rail markers clear in lockstep).
func WithUnread(us *unread.Store) Option {
	return func(m *Model) {
		if m.chat != nil {
			m.chat.unread = us
		}
	}
}

// CommitConventions give the commit buffer the team's message shape
// (F-182): Draft is the prefilled start for the repo at dir (its subject
// and body format, AI parts as {ai:…} markers); Write fills markers left
// in a message from the staged changes (it may take a minute, so it runs
// off the UI). Either may be nil.
type CommitConventions struct {
	Draft func(dir string) string
	Write func(ctx context.Context, dir, text string) (string, error)
}

// WithCommitConventions installs the commit buffer's conventions.
func WithCommitConventions(c CommitConventions) Option {
	return func(m *Model) { m.commitConv = c }
}

// WithIdentity installs the git identity resolver used by the git
// panel's commit path (F-029). A nil resolver refuses by name.
func WithIdentity(fn gitcore.IdentityFunc) Option {
	return func(m *Model) { m.gitIdentity = fn }
}

// Model is the Editor surface.
type Model struct {
	commitConv    CommitConventions // F-182: the commit buffer's draft and AI writer
	commitWriting bool              // a message's AI parts are being written
	crew          crew.Problem      // why the roster's agents cannot start (F-185)
	// start wires the start page (F-097); startZones are its click spans
	// from the last render, startOX/OY where the page sat on screen.
	start            StartDeps
	startZones       []startZone
	startOX, startOY int
	// worktrees are task worktrees the human took (F-073), shown as extra
	// tree roots after the members.
	worktrees []memberRef
	version   string
	ws        *workspace.Workspace
	members   []memberRef
	roots     []*node
	rows      []treeRow
	list      kit.List
	// treeGits caches each member's branch + changed paths for the
	// file tree (F-064), read off the UI goroutine; treeGitGen drops a
	// read that an invalidation overtook.
	treeGits   map[string]*treeGit
	treeGitGen int
	width      int
	height     int

	mode      mode
	query     []rune
	results   []fuzzy.Result
	items     *fuzzy.Index // pre-lowered vpaths for fuzzy find
	findList  kit.List
	openPath  string // absolute path of opened file
	openVPath string

	bufs      []*bufTab
	activeTab int
	bufFocus  bool
	now       func() time.Time // test clock (F-142); nil = time.Now
	lastKey   time.Time        // the last key the editor saw
	// split panes (F-057, F-166): the layout tree (nil = one pane), the
	// focused leaf, the rects of the last render, the pending ctrl+w
	// prefix, and the box being rendered (paneW/paneH, 0 = whole area;
	// renderingSplit keeps popups on the focused pane).
	layout         *pane
	focus          *pane
	panes          []paneRect
	pendingW       bool
	renderingSplit bool
	paneW, paneH   int

	// agentEditPath/agentEditAt mark the last agent-applied edit so the
	// buffer title can show an active-editing indicator (F-035 Part B).
	agentEditPath string
	agentEditAt   time.Time

	// Pair programming (F-038): agent suggestions awaiting review.
	proposals      []proposal
	reviewOpen     bool
	pairNote       string
	breakpoints    map[string][]int // abs path → sorted 1-based lines (F-039)
	dbg            *dbgState
	dapStart       dapStarter                  // adapter launcher; nil = delve (tests inject)
	testing        *testState                  // :test results (modeTests)
	syms           *symbolPicker               // :sym outline picker (modeSymbols)
	wsym           *wsymPicker                 // :wsym workspace picker (modeWorkspaceSyms, F-154)
	wrapOverride   *bool                       // :set wrap|nowrap for this session; nil follows Settings (F-136)
	inlayOverride  *bool                       // :set inlayhints|noinlayhints for this session; nil follows Settings (F-169)
	inlay          map[string]*inlayState      // per file: cached LSP inlay hints (F-169)
	inlayCfg       map[*lsp.Client]bool        // clients last told whether to emit hints
	ghost          *ghostState                 // the ghost text on offer (F-181)
	ghostSeq       int                         // generation of the debounced inline-completion request
	ghostOverride  *bool                       // :set ghost|noghost for this session; nil follows Settings (F-181)
	ghostErrNoted  bool                        // the server's inline-completion error was shown once
	sug            *suggestState               // a :suggest call in flight (F-181)
	sugGen         int                         // generation of :suggest calls
	suggestHook    *suggestHook                // tests: replaces the default agent's runtime
	crumbOverride  *bool                       // :set [no]breadcrumbs for this session; nil follows Settings (F-175)
	stickyOverride *bool                       // :set [no]sticky for this session; nil follows Settings (F-175)
	outline        map[string]*outlineState    // per file: cached document outline (F-175)
	calls          *callPicker                 // :calls tree (modeCalls, F-173)
	peek           *peekState                  // gp / :peek popup (F-173)
	semOverride    *bool                       // :set semantic|nosemantic for this session; nil follows Settings (F-173)
	blameOverride  *bool                       // :set blame|noblame for this session; nil follows Settings (F-143)
	nowFn          func() time.Time            // blame ages; nil = time.Now (tests pin it)
	ec             *editorconfig.Resolver      // .editorconfig lookups, cached per folder (F-160)
	formatOnSave   bool                        // :set fmt|nofmt; default on (Go + live server only)
	pairNext       string                      // pair with them once a file is picked (F-208)
	pairAgent      string                      // pairing partner (F-038); "" = no session
	taskPick       *kit.Palette                // :task picker (modeTasks, F-146)
	taskDiags      map[string][]lsp.Diagnostic // problems from the last task's output (F-146)

	drawerOpen    bool
	termCopy      string // text a terminal program copied (OSC 52), not yet sent
	bufGeom       bufGeom
	dragFrom      *textbuf.Pos // where a mouse drag in the buffer started
	termFocus     bool
	chatAfterTerm bool // the chat had the keyboard before the terminal took it (F-204)
	terms         []*termTab
	activeTerm    int
	termSplit     [2]int // tab ids shown side by side, left then right (F-141); 0 = none
	cancelTerms   []context.CancelFunc
	termMsgs      chan teaMsg
	termEnv       func() []string

	memEvents chan struct{} // workspace roster pings (P1 re-resolution)
	memCancel func()

	previewOn  bool
	previewKey string // content hash of last rendered preview
	previewDoc string

	gitOpen       bool
	gitFocus      bool
	gitTab        int // 0 status, 1 log
	gitCursor     int
	gitRepo       *gitcore.Repo
	gitCLI        *gitcore.Runner // the user's git for diff, apply, branches, blame (F-121)
	diff          *diffView
	branches      *branchPicker
	stash         *stashView           // F-129
	hist          *fileHistory         // F-140
	graph         *graphView           // F-162
	lh            *localHist           // F-155
	lhStore       *localhistory.Store  // F-155
	swaps         *swapfile.Store      // F-161
	swapCard      *swapCard            // F-161: recovery card for a file opened with a dead DHI's swap
	pid           int                  // F-161: id written into swaps; 0 = this process
	pidAlive      func(int) bool       // F-161: nil = swapfile.PIDAlive
	commitDone    *textbuf.Editor      // the message buffer that just committed
	rebase        *rebaseState         // the shim that lets the rebase edit in a buffer (F-165)
	commitRepo    *gitcore.Repo        // the repo a COMMIT_EDITMSG buffer commits to
	gitIdentity   gitcore.IdentityFunc // F-029 commit identity; nil refuses
	gitEntries    []gitcore.FileStatus
	gitLoading    bool // a panel read is in flight (refreshGitData)
	committing    bool // a commit is running off the UI goroutine (startCommit)
	gitWriting    bool // a stage or unstage is running off the UI goroutine (gitWrite)
	undoLoading   bool // undo-turn is diffing the snapshots (openUndoTurn)
	tasksLoading  bool // :task is running `just --list` (taskCommand)
	gitDataGen    int  // drops a panel read that a newer one overtook
	gitLog        []gitcore.CommitEntry
	gitErr        string
	gitInput      []rune
	gitInputMode  bool
	gitMessage    string
	gitConflicts  map[string]string        // unmerged path (repo-relative) -> porcelain code, "UU" (F-156)
	conflictStage string                   // absolute path whose last conflict was resolved and saved: y stages it
	conflictSeen  map[*textbuf.Editor]bool // buffers that held conflict markers

	searcher      search.Searcher
	searchQuery   []rune
	hits          []hitRow
	hitList       kit.List
	hitsCh        <-chan search.Hit
	queued        tea.Cmd // drained by the shell after a key (surfaces.CmdSource)
	searchCancel  context.CancelFunc
	searchGen     int  // generation of the newest search (F-187)
	searchSeq     int  // newest live-search tick
	liveSearch    bool // the running search is the as-you-type one
	liveCapped    bool // it stopped at liveSearchCap
	searching     bool
	searchErr     string
	lastQueryText string
	// F-056: regex search mode (ctrl+r in the query box), the mode the
	// shown results used, the open replace prompt and its last outcome.
	searchRegex    bool
	lastQueryRegex bool
	replace        *replaceState
	replaceNote    string

	lspMgr         *lsp.Manager
	emit           func(event string) // tutorial action events (F-051); nil = not wired
	lspNoted       map[string]bool    // languages already told about a missing server (F-011, F-050)
	prefs          func() Prefs
	saving         bool                 // format-on-save in progress: shorter formatter waits
	toast          *kit.Toast           // for the shell's toaster seam (F-117)
	startNote      string               // why a start-page key did nothing yet (F-118)
	savedAt        map[string]time.Time // when you last saved each file (F-120)
	termSeq        int                  // last terminal tab id (F-121)
	cps            *checkpoint.Store    // chat-turn snapshots (F-120)
	undo           *undoState
	recent         []string // recently opened files, newest first (F-119)
	recentLoaded   bool
	restoring      bool             // reopening the saved session: not a "recent" event (F-149)
	closed         []string         // closed tabs, for reopen
	treeOp         *treeOp          // the open file-operation dialog (F-119)
	treeNote       string           // the last file operation, on the status row
	pendingOpen    *pendingFileOpen // pending large-file open confirmation (F-138)
	sbuf           *searchBuf       // the search results buffer's listing (F-168)
	sbApply        *searchApply     // the card before :w writes its edits
	grepLast       *grepArgs        // what :grep! repeats
	grepCancel     context.CancelFunc
	grepGen        int
	lspStarting    map[string]bool      // a server start is in flight (F-116)
	lspWaiting     map[string][]string  // files to open once their server is up
	lspPumped      map[*lsp.Client]bool // clients whose events are already read
	langs          langserver.Registry
	tools          HostTools         // finds and installs host tools (F-110)
	toolCard       *ToolPlan         // the open install card
	trust          Trust             // restricted mode (F-148); nil trusts everything
	trustCard      *trustAsk         // the open trust card
	trustDeclined  map[string]bool   // folders the user said "not now" to this session
	lspSent        map[string]string // vpath → last pushed text
	lspDiags       map[string][]lsp.Diagnostic
	compOpen       bool
	compItems      []lsp.CompletionItem
	compCur        int
	snip           *textbuf.SnippetSession // live tab-stop session (F-171)
	userSnips      map[string]userSnipSet  // member root → its .vscode snippets, cached (F-171)
	lspPendingG    bool                    // `g` prefix armed (F-009 sequences)
	pendingZ       bool                    // `z` prefix armed: fold commands (F-176)
	pendingBracket string                  // "]" or "[" armed for ]d / [d (F-116)
	compSeq        int                     // completion debounce generation (F-116)
	resultsTitle   string                  // results pane holds a list (references, problems), not a search
	hoverOpen      bool
	hoverLines     []string
	sigHelp        *lsp.SignatureHelp // the open signature-help popup (F-128)
	sigSeq         int                // signature request generation; stale answers are dropped
	sigPath        string             // the file the popup belongs to
	renameMode     bool
	renameOld      string
	renameInput    []rune
	actionOpen     bool
	actionItems    []lsp.CodeAction
	actionCur      int
	bulbKey        string // cursor line the quick-fix probe last asked about (F-158)
	bulbOn         bool   // that probe found a quick fix

	chat *chatModel
}

type hitRow struct {
	hit  search.Hit
	vp   string // vpath label for display
	text string // line content
}

var _ surfaces.Surface = (*Model)(nil)

// New builds the editor for a workspace; nil ws renders the empty state.
func New(version string, ws *workspace.Workspace, opts ...Option) *Model {
	m := &Model{
		version:     version,
		ws:          ws,
		termMsgs:    make(chan teaMsg, 128),
		memEvents:   make(chan struct{}, 8),
		lspSent:     map[string]string{},
		lspNoted:    map[string]bool{},
		lspStarting: map[string]bool{},
		lspWaiting:  map[string][]string{},
		lspPumped:   map[*lsp.Client]bool{},
		lspDiags:    map[string][]lsp.Diagnostic{},

		formatOnSave: true,
	}
	m.langs, _ = langserver.Resolve(nil) // built-ins until WithLanguages says otherwise
	if ws != nil {
		for _, mem := range ws.Members() {
			m.members = append(m.members, memberRef{name: mem.Name, path: mem.Path})
		}
		m.roots = buildRoots(m.navRefs())
		m.refreshRows()
	}
	for _, opt := range opts {
		opt(m)
	}
	m.restoreSession() // F-149: after the options, which carry the prefs and the language table
	return m
}

func (m *Model) Meta() surfaces.Meta { return surfaces.Meta{ID: "editor", Title: "Editor"} }

// StatusContext feeds the app statusline (F-025): which zone owns the
// keys, and the live mode chip (buffer modal states, finder, chat).
func (m *Model) StatusContext() (string, string) {
	switch {
	case m.reviewOpen && len(m.proposals) > 0:
		return "suggestion", "REVIEW"
	case m.chat != nil && m.chat.open && m.chat.focus:
		return "crew", "CHAT"
	case m.mode == modeFind:
		return "files", "FIND"
	case m.mode == modeSearchQuery:
		return "search", "SEARCH"
	case m.mode == modeResults:
		return "results", ""
	case m.mode == modeSymbols:
		return "symbols", "SYMBOLS"
	case m.mode == modeWorkspaceSyms:
		return "workspace symbols", "SYMBOLS"
	case m.mode == modeCalls:
		return "call hierarchy", "CALLS"
	case m.mode == modeTests:
		return "tests", "TESTS"
	case m.mode == modeTasks:
		return "tasks", "TASKS"
	case m.mode == modeDebug:
		return "debugger", "DEBUG"
	case m.drawerOpen && m.termFocus:
		return "terminal", "TERM"
	case m.gitOpen && m.gitFocus:
		return "git", "GIT"
	case m.bufFocus && m.active() != nil:
		switch m.active().Mode() {
		case textbuf.ModeInsert:
			return "buffer", "INSERT"
		case textbuf.ModeVisual:
			if m.active().VisualBlock() {
				return "buffer", "V-BLOCK"
			}
			return "buffer", "VISUAL"
		}
		return "buffer", ""
	}
	return "files", ""
}

// Hints implements surfaces.HintProvider (ADR-0040): the keymap of the
// zone that owns the keys — the same switch StatusContext names — shown
// once on the shell status row instead of inside the panes.
func (m *Model) Hints() (string, []string) {
	switch {
	case m.cardOpen():
		return "", nil // F-186: the card names its own keys
	case m.reviewOpen && len(m.proposals) > 0:
		return "", nil // the suggestion card names its own keys
	case m.chat != nil && m.chat.open && m.chat.focus:
		return "", []string{"enter send", "@ mention", "^x stop", "^f apply", "[ ] channel", "esc blur"}
	case m.drawerOpen && m.termFocus:
		hints := []string{"ctrl+t blur", "shift+pgup scroll back", kit.AltLabel("alt+n new tab"), kit.AltLabel("alt+w close tab"), kit.AltLabel("alt+s split"), kit.AltLabel("alt+o other pane"), kit.AltLabel("alt+1..9 tab")}
		if t := m.activeTermTab(); t != nil && t.exited {
			hints = append([]string{kit.AltLabel("alt+r restart")}, hints...)
		}
		return "", hints
	case m.gitOpen && m.gitFocus:
		return "", []string{"enter diff", "s stage", "S all", "u unstage", "c commit", "C message", "b branch", "z stash", "h history", "p pull", "P push", "tab status/log", "esc blur"}
	case m.mode != modeNav:
		return "", nil // finder, search, symbols, tests: their prompts say it
	case m.bufFocus && m.active() != nil:
		if m.active().Mode() == textbuf.ModeInsert {
			return "", []string{"esc normal"}
		}
		return "", []string{"i insert", ": cmd", "esc tree", "gd definition", "gR references", "K hover", "]d problem", "gr rename", "ga actions"}
	}
	if m.ws == nil { // F-118: only what works here
		hints := []string{"c create a workspace"}
		if m.start.StartTour != nil {
			hints = append(hints, "t tour")
		}
		return "", hints
	}
	hints := []string{"enter open", "/ find", "s search", "a new", "r rename", "d delete"}
	if m.drawerOpen && !m.termFocus {
		hints = append(hints, "ctrl+t terminal")
	}
	if m.startVisible() {
		if _, next := m.pendingSteps(); next != "" && m.start.RunStep != nil {
			hints = append([]string{"c continue setup"}, hints...)
		}
		if m.start.StartTour != nil {
			hints = append(hints, "t tour")
		}
	}
	return m.treeNote, hints
}

// CapturesInput implements surfaces.InputCapturer. A focused buffer owns
// every plain key (insert text, vim counts like 3dd, tab); so do the
// terminal, chat composer, git panel and the file/search/symbol prompts.
// Leave the buffer with esc to get the digit view-switch keys back, or
// use the command palette from anywhere.
func (m *Model) CapturesInput() bool {
	switch {
	case m.cardOpen(),
		m.drawerOpen && m.termFocus,
		m.chat != nil && m.chat.open && m.chat.focus,
		m.gitOpen && m.gitFocus:
		return true
	case m.mode == modeFind, m.mode == modeSearchQuery, m.mode == modeSymbols, m.mode == modeWorkspaceSyms, m.mode == modeCalls, m.mode == modeTasks:
		return true
	case m.mode == modeResults && m.replace != nil:
		return true
	}
	return m.bufFocus && m.active() != nil
}

// Wheel routes wheel events to the focused pane (F-026 P2): three
// rows per tick, synthesized through the same key path as j/k — mode
// guards keep the wheel out of input surfaces (finder, composer,
// terminal, rename/action prompts, insert mode).
func (m *Model) Wheel(dy int) bool {
	if dy == 0 {
		return false
	}
	key := "k"
	if dy > 0 {
		key = "j"
	}
	switch {
	case m.mode == modeFind || m.mode == modeSearchQuery:
		return false
	case m.chat != nil && m.chat.open && m.chat.focus:
		return false
	case m.drawerOpen && m.termFocus:
		return false
	case m.renameMode || m.actionOpen:
		return false
	case m.bufFocus && m.active() != nil && m.active().Mode() != textbuf.ModeNormal:
		return false
	}
	scrolled := false
	for i := 0; i < 3; i++ {
		if m.HandleKey(key) {
			scrolled = true
		}
	}
	return scrolled
}

// HelpSections feeds the shell's contextual help (F-026 P7): the live
// mode's keys, wording matching the editor's own hint rows.
func (m *Model) HelpSections() [][2]string {
	out := [][2]string{
		{"enter", "open the selected file"},
		{"/", "find a file"},
		{"s", "search the workspace (ripgrep)"},
		{"a · r · d", "new file or folder · rename/move · delete to DHI's trash (in the tree)"},
		{": in the tree", "commands without a file: :e path · :reopen · :diag"},
	}
	switch {
	case m.chat != nil && m.chat.open && m.chat.focus:
		out = append(out,
			[2]string{"enter", "send to the crew (no @name: the default agent answers)"},
			[2]string{"ctrl+x", "stop the turns running in this channel"},
			[2]string{"/ · tab", "skills and commands: /export, @image:<path>, a skill with user-invocable: true"},
			[2]string{"alt+y · alt+n · /yes /no", "answer an agent's approval"},
			[2]string{"ctrl+f", "apply the suggestion block (replaces a visual selection)"})
	case m.drawerOpen && m.termFocus:
		out = append(out,
			[2]string{"ctrl+t", "blur/close the drawer"},
			[2]string{"shift+pgup · shift+pgdown", "scroll back through the output (any key returns)"},
			[2]string{kit.AltLabel("alt+n · alt+w · alt+r"), "new tab · close this tab · restart an exited one"},
			[2]string{kit.AltLabel("alt+s · alt+o"), "split the terminal beside a new shell · move focus between the two panes (alt+w closes one)"},
			[2]string{kit.AltLabel("alt+k · alt+j"), "previous / next command prompt (needs a shell that sends OSC 133 marks; a ✗ marks failed commands)"},
			[2]string{kit.AltLabel("alt+1..9"), "switch terminal tab"})
	case m.gitOpen && m.gitFocus:
		out = append(out,
			[2]string{"s/S/u", "stage · unstage"},
			[2]string{"c", "commit"})
	case m.bufFocus && m.active() != nil:
		out = append(out,
			[2]string{"i / esc", "insert · back to normal (ctrl+c too)"},
			[2]string{":w :q :wq · ctrl+s", "save · quit · save and quit · save in any mode"},
			[2]string{":e path · :w path · :reopen", "open · save as · reopen the last closed file"},
			[2]string{":e! · :w!", "reload from disk · overwrite an outside change"},
			[2]string{kit.AltLabel("alt+enter · :send"), "send the selection (visual) or the line to the terminal, without running it"},
			[2]string{":42 · 42G", "go to line"},
			[2]string{"v · V · > <", "select · select lines · indent / outdent (>> << on a line)"},
			[2]string{"ctrl+v", "select a block by column: motions and $ extend it, o O swap corners; d y c I A r > < ~ u U act on every line, p pastes the block"},
			[2]string{"gcc · gc{motion} · ctrl+/", "comment / uncomment lines (counts and visual gc work; ctrl+/ also in insert)"},
			[2]string{"za zc zo · zA zC zO · zM zR · zj zk", "fold: toggle / close / open (capitals: all levels around the cursor) · close / open every fold · next fold start / previous fold end; click the ▸ ▾ gutter mark. Folds come from the language server, else indentation (messages say which); j/k and d y c > skip a closed fold as one line; a search, jump or edit inside one opens it"},
			[2]string{kit.AltLabel("alt+o · alt+i"), "expand / shrink the selection (language server's syntax tree, else word → quotes → brackets → line → paragraph → buffer; the status line names which)"},
			[2]string{kit.AltLabel("gb · gB · alt+n · alt+up/down"), "multi-cursor: add the next occurrence of the word (or selection) · skip it · a cursor above / below (:cursor next|skip|above|below|off); edits, motions, d c y and text objects run at every cursor, esc collapses"},
			[2]string{"iw aw i( a( i[ i{ i\" i' ip ap", "text objects after d c y gc, or in visual mode (b and B for ( and {)"},
			[2]string{".", "repeat the last change"},
			[2]string{"f F t T · ; , · %", "find/until char on line · repeat/reverse · match bracket"},
			[2]string{"gd · gR · K", "go to definition · references · hover"},
			[2]string{"gp · :peek refs", "peek the definition (or references) in a popup under the cursor: enter jumps, esc closes, ↑/↓ step through several"},
			[2]string{":wsym [query]", "workspace symbols: search every language server's index, enter jumps"},
			[2]string{":calls · :calls out", "call hierarchy tree: who calls this function · what it calls (→ opens a level, enter jumps)"},
			[2]string{"]d · [d · :diag", "next / previous problem · all problems"},
			[2]string{"gr · ga · :organize", "rename · code actions (quick fixes first; visual: selection) · organize imports"},
			[2]string{"]x · [x · :conflict ours|theirs|both|base", "next / previous merge conflict · accept a side (one undo step)"},
			[2]string{"ctrl+space", "completions (they also open as you type)"},
			[2]string{"tab · shift+tab (insert, in a snippet)", "next / previous snippet stop (snippets: server items and .vscode/*.code-snippets)"},
			[2]string{"tab (insert, ghost text showing)", "accept the dimmed suggestion after the cursor; esc drops it, typing its next character walks through it. Order: completion popup, then snippet stop, then ghost text, then indent"},
			[2]string{kit.AltLabel("alt+\\ · :suggest"), "ask your default agent for a short continuation at the end of this line (one read-only call, counted in the budget as \"suggest\"; never automatic). Language servers with inline completion show ghost text on their own (:set ghost|noghost)"},
			[2]string{":pair <agent>", "invite an agent to pair (:ask · :unpair)"},
			[2]string{":break · :debug", "breakpoint · start debugging (:cont :next :step :out :stop :eval)"},
			[2]string{":test [all|name]", "run Go tests · failures list jumps to the line"},
			[2]string{":task [name]", "run a package.json script, make target or just recipe in a terminal tab · its errors join :diag"},
			[2]string{":trust · :untrust", "allow / stop language servers, format on save, tasks, tests and the debugger in this folder"},
			[2]string{":set wrap|blame|inlayhints|ghost|semantic|breadcrumbs|sticky", "session toggles (prefix no to turn one off: :set nowrap); Settings holds the defaults"},
			[2]string{":fmt · :sym", "format · outline / go to symbol (format on save: :set nofmt)"},
			[2]string{"ctrl+y", "review agent suggestions"},
			[2]string{"ctrl+g", "markdown preview"},
			[2]string{":s/old/new/[g]", "replace"},
			[2]string{":grep [-C n] pat [glob]", "search results buffer: enter / gd opens a row, :w applies edited rows after a card, :grep! refreshes"},
			[2]string{"ctrl+w v · s · h j k l · w", "split side by side · stacked · focus a pane · cycle (:vs · :sp)"},
			[2]string{"ctrl+w c · o · =", "close the pane · keep only it · equalize (up to 4 panes; :close · :only)"})
	case m.mode == modeResults:
		out = append(out, [2]string{"enter", "jump to the hit"},
			[2]string{"r", "replace across every hit (preview, then enter)"},
			[2]string{"o", "open the hits as an editable buffer (:w asks before writing rows back)"})
	}
	return out
}

// Init starts the terminal and chat message pumps plus the workspace
// roster watcher (live re-resolution without restart, P1).
func (m *Model) Init() tea.Cmd {
	cmds := []tea.Cmd{m.listenTerm(), diskTick(), autosaveTick()}
	if m.ws != nil {
		ch, cancel := m.ws.Subscribe()
		m.memCancel = cancel
		go func() {
			for range ch {
				select {
				case m.memEvents <- struct{}{}:
				default:
				}
			}
		}()
		cmds = append(cmds, m.listenMembers())
	}
	if m.chat != nil {
		cmds = append(cmds, m.chat.start())
	}
	return tea.Batch(cmds...)
}

type membersChangedMsg struct{}

func (m *Model) listenMembers() tea.Cmd {
	ch := m.memEvents
	return func() tea.Msg {
		_, ok := <-ch
		if !ok {
			return nil
		}
		return membersChangedMsg{}
	}
}

// reloadMembers rebuilds the tree/search roots/fuzzy index from the
// current roster, closing buffers and terminal sessions that belonged
// to removed members. New members appear lazily (tree roots now;
// terminal tabs on next drawer open).
func (m *Model) reloadMembers() {
	if m.ws == nil {
		return
	}
	snap := m.ws.Members()
	aliveName := map[string]bool{}
	alivePath := map[string]bool{}
	m.members = nil
	for _, mem := range snap {
		aliveName[mem.Name] = true
		alivePath[mem.Path] = true
		m.members = append(m.members, memberRef{name: mem.Name, path: mem.Path})
	}
	m.roots = buildRoots(m.navRefs())
	m.refreshRows()
	m.items = nil // fuzzy find reindexes lazily
	// Close terminals pinned to removed member dirs.
	var terms []*termTab
	var cancels []context.CancelFunc
	for i, t := range m.terms {
		if alivePath[t.dir] || t.exited {
			terms = append(terms, t)
			cancels = append(cancels, m.cancelTerms[i])
			continue
		}
		if m.cancelTerms[i] != nil {
			m.cancelTerms[i]()
		}
	}
	m.terms, m.cancelTerms = terms, cancels
	if m.activeTerm >= len(m.terms) {
		m.activeTerm = maxInt(len(m.terms)-1, 0)
	}

	// Close buffers whose vpath member vanished.
	var bufs []*bufTab
	for _, b := range m.bufs {
		member, _, _ := strings.Cut(b.vp, "/")
		if member == "" || aliveName[member] {
			bufs = append(bufs, b)
		} else if b.ed != nil {
			m.lspDidClose(b.vp, b.path) // F-132: notify LSP of close
			b.ed.SetCommandDelegate(nil)
		}
	}
	m.bufs = bufs
	if m.activeTab >= len(m.bufs) {
		m.activeTab = maxInt(len(m.bufs)-1, 0)
	}
	if len(m.bufs) == 0 {
		m.bufFocus = false
		// Drop stale identity so the tab strip stops rendering the
		// removed member's file.
		m.openPath, m.openVPath = "", ""
	}
	if m.list.Cursor > len(m.rows)-1 {
		m.list.Cursor = maxInt(len(m.rows)-1, 0)
	}
}

func (m *Model) listenTerm() tea.Cmd {
	ch := m.termMsgs
	return func() tea.Msg {
		msg, ok := <-ch
		if !ok {
			return nil
		}
		return msg
	}
}

// drainTerm processes any pending drawer messages synchronously.
// Production drains via listenTerm cmds; this keeps headless tests
// deterministic without a running program loop.
func (m *Model) drainTerm() {
	for {
		select {
		case msg := <-m.termMsgs:
			m.Update(msg)
		default:
			return
		}
	}
}

// teaMsg is the union of async drawer/LSP events.
type teaMsg struct {
	kind      uint8 // termMsgOut | termMsgClosed | lspMsgDiag | lspMsgComp | lspMsgHover | lspMsgEdit | lspMsgAction
	tab       int
	chunk     []byte
	diags     []lsp.Diagnostic
	diagPath  string
	compItems []lsp.CompletionItem
	hoverText string
	sig       *lsp.SignatureHelp
	sigSeq    int
	inlay     []lsp.InlayHint    // lspMsgInlay: the answer; note = path, sigSeq = request generation, bufSeq = the text it answers
	folds     []lsp.FoldingRange // lspMsgFold: the server's ranges; note = path, sigSeq = generation (F-176)
	bufSeq    uint64
	outline   []lsp.Symbol // lspMsgOutline: the answer; note = path, sigSeq = request generation, bufSeq = the text it answers (F-175)
	hoverOK   bool
	edit      *lsp.WorkspaceEdit
	actions   []lsp.CodeAction
	note      string
	lang      string // toolMsgInstalled: the tool
	installOK bool   // toolMsgInstalled: the tool is now found
	blame     *blameResult
	treeGit   *treeGitResult
	gitData   *gitDataResult
	commit    *commitResult
	undoReady *undoReady
	undoDone  *undoDone
	tasks     *tasksFound
	stashRes  *stashResult
	sem       *semMsg // semMsgTick / semMsgDone (F-173)
	testRep   *testrun.Report
	dbgStart  *dbgStarted
	editReq   *editshim.Request // editMsgOpen

	inline   []lsp.InlineItem // lspMsgGhost: the server's proposals (note = path, sigSeq = generation, bufSeq = the text, ghostPos = the cursor) (F-181)
	ghostPos textbuf.Pos

	selRanges      []lsp.Range // lspMsgSel: the server's chain, innermost first (note: its error)
	selFrom, selTo textbuf.Pos // lspMsgSel: the selection the request was made for
}

const (
	termMsgOut uint8 = iota
	termMsgClosed
	lspMsgDiag
	lspMsgComp
	lspMsgHover
	lspMsgEdit
	lspMsgAction
	lspMsgNote
	lspMsgSig
	lspMsgRun          // a resolved code action, ready to apply (F-158)
	lspMsgBulb         // quick-fix probe result for the cursor line (F-158)
	lspMsgSel          // selectionRange answer for an expand (F-167)
	lspMsgInlay        // inlay hints for a file arrived (F-169)
	lspMsgInlayRefresh // the server's hints changed: drop the cache (F-169)
	lspMsgInlayDue     // the inlay debounce elapsed: send the request (F-169)
	lspMsgOutline      // the document outline for a file arrived (F-175)
	lspMsgOutlineDue   // the outline debounce elapsed: send the request (F-175)
	lspMsgFold         // folding ranges for a file arrived (F-176)
	lspMsgFoldDue      // the folding debounce elapsed: send the request (F-176)
	toolMsgInstalled   // an approved install tab exited (lang: the tool; note: the outcome)
	testMsgDone
	blameMsgDone // git blame for a tab finished (F-143)
	semMsgTick   // semantic tokens: the debounce after an edit elapsed (F-173)
	semMsgDone   // semantic tokens: the server answered (F-173)
	dbgMsgStarted
	dbgMsgUpdate
	editMsgOpen      // a program asks for a file to be edited (F-165)
	lspMsgGhostDue   // the ghost-text debounce elapsed: send the request (F-181)
	lspMsgGhost      // inline completion answered (F-181)
	sugMsgTick       // :suggest spinner frame (F-181)
	sugMsgDone       // :suggest answered (F-181)
	commitMsgWritten // the AI parts of a commit message were written (F-182): note = message, hoverText = error
	treeGitMsgDone   // a member's tree git status was read (treeGit)
	gitDataMsgDone   // the git panel's status, log and conflicts were read (gitData)
	commitMsgDone    // a commit finished (commit)
	undoMsgReady     // undo-turn: the turn's diff is ready (undoReady)
	undoMsgDone      // undo-turn: the restore finished (undoDone)
	taskMsgFound     // :task: the task listing is ready (tasks)
	stashMsgDone     // a stash command finished (stashRes)
	gitOpMsgDone     // a panel stage/unstage finished: hoverText = error
)

func (m *Model) Resize(w, h int) {
	m.width, m.height = w, h
	m.list.Width = m.railW() - 4
	m.list.Height = h - 3
	m.list.Inset = true // shaded sidebar zone (F-025)
	m.findList.Width = 60 - 4
	m.findList.Height = min(12, h-6)
	m.hitList.Width = maxInt(w-m.railW()-7, 10)
	m.hitList.Height = h - 5

	m.syncTermSize()
}

// Messages.

// hitMsg and searchDoneMsg carry the generation of their search, so one a
// newer search cancelled cannot land in its results (F-187).
type hitMsg struct {
	hit search.Hit
	gen int
}

type searchDoneMsg struct{ gen int }

// searchTickMsg starts the live search once typing pauses.
type searchTickMsg struct{ seq int }

const (
	searchDebounce = 180 * time.Millisecond
	liveSearchMin  = 2   // characters before a live search starts
	liveSearchCap  = 500 // hits a live search collects
)

// Update handles streaming search and terminal messages routed by the shell.
func (m *Model) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case hitMsg:
		if msg.gen != m.searchGen || m.hitsCh == nil {
			return nil // a cancelled search's last hit
		}
		m.addHit(msg.hit)
		if m.liveSearch && len(m.hits) >= liveSearchCap {
			m.cancelSearch()
			m.liveCapped = true
			return nil
		}
		return m.listenHits()
	case searchDoneMsg:
		if msg.gen == m.searchGen {
			m.searching = false
			m.hitsCh = nil
		}
		return nil
	case searchTickMsg:
		m.onSearchTick(msg.seq)
		return m.TakeCmd()
	case membersChangedMsg:
		m.reloadMembers()
		return m.listenMembers()
	case diskTickMsg:
		m.checkDisk()
		return diskTick()
	case autosaveTickMsg:
		m.autosaveDelayed()
		m.swapTick() // F-161
		return autosaveTick()
	case compTickMsg:
		m.onCompTick(msg)
		return m.TakeCmd()
	case navMsg:
		m.onNav(msg)
		return m.TakeCmd()
	case peekMsg:
		m.onPeek(msg)
		return m.TakeCmd()
	case callsMsg:
		m.onCalls(msg)
		return m.TakeCmd()
	case callsPrepMsg:
		m.onCallsPrep(msg) // the root's load stays queued for the shell to drain
		return nil
	case symsMsg:
		m.onSyms(msg)
		return nil
	case grepDoneMsg:
		m.onGrepDone(msg)
		return m.TakeCmd()
	case wsymTickMsg:
		return m.onWsymTick(msg)
	case wsymMsg:
		m.onWsym(msg)
		return nil
	case lspReadyMsg:
		m.onLSPReady(msg)
		return nil
	case lspSlowMsg:
		m.onLSPSlow(msg)
		return nil
	case teaMsg:
		switch msg.kind {
		case termMsgOut:
			m.ingestTermChunk(msg.tab, msg.chunk)
			if text := m.takeTermCopy(); text != "" {
				return tea.Batch(m.listenTerm(), kit.Copy(text))
			}
		case termMsgClosed:
			m.termExited(msg.tab)
		case lspMsgDiag, lspMsgComp, lspMsgHover, lspMsgEdit, lspMsgAction, lspMsgNote, lspMsgSig, lspMsgRun, lspMsgBulb, lspMsgSel, lspMsgInlay, lspMsgInlayDue, lspMsgInlayRefresh, lspMsgOutline, lspMsgOutlineDue, lspMsgFold, lspMsgFoldDue:
			m.applyLSPUpdate(msg)
		case lspMsgGhostDue, lspMsgGhost, sugMsgTick, sugMsgDone:
			m.applyGhostMsg(msg)
		case commitMsgWritten:
			m.onCommitWritten(msg)
		case toolMsgInstalled:
			m.applyToolInstalled(msg)
		case testMsgDone:
			m.applyTestDone(msg.testRep)
		case blameMsgDone:
			m.applyBlame(msg.blame)
		case treeGitMsgDone:
			m.applyTreeGit(msg.treeGit)
		case gitDataMsgDone:
			m.applyGitData(msg.gitData)
		case commitMsgDone:
			m.applyCommit(msg.commit)
		case undoMsgReady:
			m.applyUndoReady(msg.undoReady)
		case undoMsgDone:
			m.applyUndoDone(msg.undoDone)
		case taskMsgFound:
			m.applyTasksFound(msg.tasks)
		case stashMsgDone:
			m.applyStash(msg.stashRes)
		case gitOpMsgDone:
			m.applyGitWrite(msg)
		case semMsgTick:
			m.onSemanticTick(msg.sem)
		case semMsgDone:
			m.onSemanticDone(msg.sem)
		case dbgMsgStarted:
			m.applyDebugStarted(msg.dbgStart)
		case dbgMsgUpdate:
			m.applyDebugUpdate()
		case editMsgOpen:
			m.applyEditRequest(msg.editReq)
		}
		return m.listenTerm()
	case chatEvent:
		if msg.roster && m.chat != nil && !m.chat.closed() {
			m.chat.refreshRoster()
		}
		if msg.any && m.chat != nil {
			m.chat.noteReply(msg.msg)
		}
		// Transcript renders straight from bus history; just re-arm.
		if m.chat != nil && !m.chat.closed() {
			return m.chat.listen()
		}
		return nil
	}
	return nil
}

func (m *Model) addHit(h search.Hit) {
	label := filepath.Base(h.Path)
	if vp, err := m.ws.VPathFor(h.Path); err == nil {
		label = vp.String()
	}
	m.hits = append(m.hits, hitRow{hit: h, vp: label, text: strings.TrimSpace(h.Text)})
	path := theme.Hint().Render(label + ":" + itoa(h.Line))
	m.hitList.Items = append(m.hitList.Items, kit.Item{
		Title: path + "  " + theme.TextDim().Render(truncateRunes(strings.TrimSpace(h.Text), 80)),
	})
}

func (m *Model) listenHits() tea.Cmd {
	ch, gen := m.hitsCh, m.searchGen
	if ch == nil {
		return nil
	}
	return func() tea.Msg {
		h, ok := <-ch
		if !ok {
			return searchDoneMsg{gen}
		}
		return hitMsg{h, gen}
	}
}

// queue adds cmd to what TakeCmd hands the shell next.
func (m *Model) queue(cmd tea.Cmd) {
	if m.queued == nil {
		m.queued = cmd
		return
	}
	m.queued = tea.Batch(m.queued, cmd)
}

// TakeCmd implements surfaces.CmdSource: work a key started.
func (m *Model) TakeCmd() tea.Cmd {
	c := m.queued
	m.queued = nil
	return c
}

// HandleKey implements surface key routing.
func (m *Model) HandleKey(key string) bool {
	m.lastKey = m.clock()
	prev, prevFocus := m.focusedTab(), m.bufFocus
	handled := m.handleKey(key)
	m.probeBulb()
	m.autosaveFocusChange(prev, prevFocus)
	if t := m.focusedTab(); t != nil && t.ed != nil && !t.ed.Buffer().Dirty() {
		t.noAutosave = false // :w!/:e! settled it (F-142)
	}
	return handled
}

func (m *Model) handleKey(key string) bool {
	if m.toolCard != nil {
		return m.handleToolCardKey(key)
	}
	if m.trustCard != nil {
		return m.handleTrustKey(key)
	}
	if m.pendingOpen != nil {
		return m.pendingOpenKey(key)
	}
	if m.sbApply != nil {
		return m.searchApplyKey(key)
	}
	if m.treeOp != nil {
		return m.treeOpKey(key)
	}
	if m.undo != nil {
		return m.undoKey(key)
	}
	if m.diff != nil {
		return m.diffKey(key)
	}
	if m.branches != nil {
		return m.branchKey(key)
	}
	if m.stash != nil {
		return m.stashKey(key)
	}
	if m.hist != nil {
		return m.histKey(key)
	}
	if m.swapCard != nil {
		return m.swapKey(key)
	}
	if m.graph != nil {
		return m.graphKey(key)
	}
	if m.lh != nil {
		return m.lhKey(key)
	}
	if m.ws == nil {
		return m.startVisible() && m.startKey(key)
	}

	if m.reviewOpen && len(m.proposals) > 0 {
		return m.handleReviewKey(key)
	}
	// A focused terminal keeps every key its program uses (readline's
	// ctrl+a/ctrl+y/ctrl+j, ctrl+d for EOF); ctrl+t is the one way out,
	// so it stays the drawer toggle (F-101).
	if m.drawerOpen && m.termFocus && key != "ctrl+t" {
		return m.handleTermKey(key)
	}
	if key == "ctrl+d" && m.dbg != nil && m.dbg.st.Stopped {
		m.mode = modeDebug
		return true
	}
	if key == "ctrl+y" && len(m.proposals) > 0 {
		m.reviewOpen = true
		return true
	}
	if key == "ctrl+t" {
		m.ToggleDrawer()
		return true
	}
	if key == "ctrl+j" {
		m.ToggleGitPanel()
		return true
	}
	if key == "ctrl+a" && m.chat != nil && (!m.chat.open || !m.chat.focus) { // typing: line start
		m.chat.Toggle()
		return true
	}
	if key == "ctrl+a" && m.chat == nil && (!m.bufFocus || m.active() == nil || m.active().Mode() != textbuf.ModeInsert) {
		m.askWithoutTeam() // F-118: ctrl+a was silently inert until a team existed
		return true
	}
	if m.chat != nil && m.chat.open && m.chat.focus {
		if handled := m.chat.handleKey(key, m.applySuggestion); handled {
			return true
		}
	}
	if m.gitOpen && m.gitFocus {
		return m.handleGitKey(key)
	}

	// preview toggle works whenever a buffer is open
	if key == "ctrl+g" && m.active() != nil {
		e := m.active()
		if !preview.IsMarkdown(e.Path()) {
			e.SetMessage("preview: not a markdown file")
			return true
		}
		m.previewOn = !m.previewOn
		m.previewKey = "" // force re-render on next View
		return true
	}

	switch m.mode {
	case modeFind:
		return m.handleFindKey(key)
	case modeSearchQuery:
		return m.handleSearchKey(key)
	case modeResults:
		return m.handleResultsKey(key)
	case modeSymbols:
		return m.handleSymbolKey(key)
	case modeWorkspaceSyms:
		return m.handleWsymKey(key)
	case modeCalls:
		return m.handleCallsKey(key)
	case modeTests:
		return m.handleTestKey(key)
	case modeTasks:
		return m.handleTaskKey(key)
	case modeDebug:
		return m.handleDebugKey(key)
	}

	if m.bufFocus && m.active() != nil {
		e := m.active()
		if key == "ctrl+c" { // vim: leave insert/visual/command (F-115)
			key = "esc"
		}
		if key == "esc" {
			m.ghostEsc() // F-181: the suggestion goes, a pending :suggest stops; esc still acts
		}
		if key == "ctrl+k" && e.Mode() != textbuf.ModeInsert { // F-120: inline edit with an agent
			return m.startAgentEdit()
		}
		if key == "ctrl+s" { // F-119: save in any mode, staying in it
			if err := e.Save(); err != nil {
				e.SetMessage(err.Error())
			} else {
				e.SetMessage(`"` + m.openVPath + `" written`)
			}
			m.offerConflictStage(e)
			return true
		}

		if m.conflictStage != "" && m.answerConflictStage(e, key) {
			return true
		}

		// completion popup intercepts navigation/accept keys
		if m.compOpen {
			if handled := m.handleCompletionKey(key); handled || key == "esc" {
				return true
			}
		}

		// F-009 LSP flows intercept before the modal editor sees keys.
		if m.renameMode {
			return m.handleRenameKey(key)
		}
		if m.actionOpen {
			if handled := m.handleActionKey(key); handled || key == "esc" {
				return true
			}
		}
		if m.peek != nil { // F-173: esc closes, enter jumps
			return m.handlePeekKey(key)
		}
		if m.hoverOpen {
			m.hoverOpen = false
			m.hoverLines = nil
			if key != "esc" {
				e.Key(key) // close-and-process (movement etc.)
				m.lspSync()
			}
			return true
		}

		// ctrl+w window prefix (F-057), normal mode only: insert-mode
		// ctrl+w stays the buffer's.
		if e.Mode() == textbuf.ModeNormal {
			if m.pendingW {
				m.pendingW = false
				m.splitKey(key)
				return true
			}
			if key == "ctrl+w" {
				m.pendingW = true
				return true
			}
		}

		// F-167: alt+o / alt+i grow / shrink the selection (normal and visual).
		if (key == "alt+o" || key == "alt+i") && (e.Mode() == textbuf.ModeNormal || e.Mode() == textbuf.ModeVisual) {
			m.selectionKey(key)
			return true
		}

		// F-157: alt+enter sends the visual selection to the terminal.
		if key == "alt+enter" && e.Mode() == textbuf.ModeVisual {
			if text, _, _, ok := e.Selection(); ok {
				e.Key("esc")
				e.SetMessage(m.sendToTerm(text))
			}
			return true
		}

		// F-176: z commands fold (za zc zo zA zC zO zM zR zj zk); `z` is
		// dead in textbuf, so the surface owns the two-key chord.
		raw := e.WantsRawKey() // the key is a target/object character: no surface chord may take it
		if m.pendingZ {
			m.pendingZ = false
			m.foldZKey(e, key)
			return true
		}
		if key == "z" && (e.Mode() == textbuf.ModeNormal || e.Mode() == textbuf.ModeVisual) && !raw {
			m.pendingZ = true
			return true
		}

		// `gr`/`ga` sequences and `K` hover (normal mode only; `g` is
		// dead in textbuf so the surface owns the two-key chords).
		if m.lspPendingG && e.Mode() == textbuf.ModeVisual {
			m.lspPendingG = false // visual: gc comments the selection (F-150); other keys carry on
			if key == "a" {       // F-158: code actions for the selection
				m.requestCodeActions(true)
				return true
			}
			if key == "c" {
				e.Key("gc")
				m.lspSync()
				return true
			}
			if key == "b" { // F-174: the selection becomes a cursor, and the next match another
				e.Key("gb")
				return true
			}
			if key != "esc" { // gg and any other g-motion belong to the buffer
				e.Key("g" + key)
				return true
			}
		} else if m.lspPendingG {
			if e.Mode() == textbuf.ModeNormal {
				m.lspPendingG = false
				switch key {
				case "esc":
					// release the prefix and let esc fall through
				case "c": // gc{motion}, gcc: the comment operator (F-150)
					e.Key("gc")
					return true
				case "r":
					m.startRename()
					return true
				case "d": // F-116: definition
					if m.isSearchBuf(e) { // F-168: gd on a result row opens it
						m.openSearchRow(e)
						return true
					}
					m.requestNav(false)
					return true
				case "R": // F-116: references
					m.requestNav(true)
					return true
				case "p": // F-173: peek the definition (vim's gp, put-and-move, is not implemented)
					m.requestPeek(false)
					return true
				case "a":
					m.requestCodeActions(false)
					return true
				case "b", "B": // F-174: add the next occurrence as a cursor / skip it
					e.Key("g" + key)
					return true
				case "g": // gg: first line (F-102)
					e.Key("gg")
					return true
				default:
					return true // unknown g-sequence swallowed
				}
			} else {
				m.lspPendingG = false // mode changed; release
			}
		} else if (e.Mode() == textbuf.ModeNormal || e.Mode() == textbuf.ModeVisual) && key == "g" && !raw {
			m.lspPendingG = true
			return true
		}
		if e.Mode() == textbuf.ModeNormal && key == "K" && !raw {
			m.requestHover()
			return true
		}
		// ]d / [d: next / previous problem (F-116).
		// Don't intercept if the buffer is awaiting a character for f/F/t/T (F-133).
		if b := m.pendingBracket; b != "" {
			m.pendingBracket = ""
			if e.Mode() == textbuf.ModeNormal && key == "d" {
				m.jumpDiag(map[string]int{"]": 1, "[": -1}[b])
				return true
			}
			if e.Mode() == textbuf.ModeNormal && key == "x" { // F-156: next / previous merge conflict
				e.Key(b + "x")
				return true
			}
		} else if e.Mode() == textbuf.ModeNormal && (key == "]" || key == "[") && !raw {
			m.pendingBracket = key
			return true
		}

		if key == "enter" && e.Mode() == textbuf.ModeNormal && m.isSearchBuf(e) { // F-168
			m.openSearchRow(e)
			return true
		}

		// esc in normal mode hands focus back to the tree
		if key == "esc" && e.Mode() == textbuf.ModeNormal && e.CursorCount() > 1 {
			e.Key("esc") // F-174: the first esc collapses the extra cursors
			return true
		}
		if key == "esc" && e.Mode() == textbuf.ModeNormal {
			if e.Highlight() != "" { // first esc clears the search marks, the next leaves
				e.ClearHighlight()
				return true
			}
			m.bufFocus = false
			return true
		}

		// explicit completion request (ctrl+space arrives as either form)
		if e.Mode() == textbuf.ModeInsert && (key == "ctrl+space" || key == "ctrl+@") {
			m.requestCompletion()
			return true
		}

		if m.snipKey(e, key) { // F-171: tab / shift+tab walk the snippet's stops
			return true
		}
		if m.ghostKey(e, key) { // F-181: tab accepts the ghost text, alt+backslash asks the agent
			return true
		}
		was := e.Mode()
		e.SetPageSize(m.height - 4) // ctrl+d/u and pgup/pgdown step by the visible rows
		e.Key(key)
		if text, ok := e.TakeYank(); ok { // y also copies to the system clipboard (F-103)
			m.queue(kit.Copy(text))
		}
		if e.Mode() == textbuf.ModeInsert && was != textbuf.ModeInsert {
			m.act(tutorial.EvEditorInsert)
		}
		if e.CloseRequested() && e.TakeClose() {
			m.closeBuffer()
		} else if m.commitDone == e { // F-121: :w on the message committed
			m.closeBuffer()
		}
		if m.commitDone == e {
			m.commitDone = nil
			m.gitOpen, m.gitFocus = true, true
			m.loadGit()
		}
		m.offerConflictStage(e)
		m.snipAfterKey(e)
		m.lspSync()
		m.ghostAfterKey(e, key)
		if e.Mode() == textbuf.ModeInsert && was == textbuf.ModeInsert {
			m.autoComplete(key)
		}
		m.signatureKey(e, key, was)
		return true
	}
	return m.handleNavKey(key)
}

// handleTermKey routes keys to the focused terminal session.
func (m *Model) handleTermKey(key string) bool {
	if idx := altDigitIndex(key, len(m.terms)); idx >= 0 {
		m.activeTerm = idx
		m.syncTermSize() // a split pair shows at pane width, a lone tab at full
		return true
	}
	switch key {
	case "alt+n":
		dir, label := m.activeTermDir()
		if dir != "" {
			m.newTermTab(dir, label+"-"+itoa(len(m.terms)+1))
			m.activeTerm = len(m.terms) - 1
			m.syncTermSize()
		}
		return true
	case "alt+w": // F-121: close this tab (the program is stopped)
		m.closeTermPane()
		return true
	case "alt+s": // F-141: a new shell beside this one
		m.splitTerm()
		return true
	case "alt+o": // F-141: focus the other pane
		m.focusOtherPane()
		return true
	case "alt+r": // F-121: restart an exited tab in the same folder
		m.restartTerm(m.activeTerm)
		return true
	case "alt+k", "alt+j": // F-157: previous / next command prompt (a full-screen program keeps them)
		if t := m.activeTermTab(); t != nil && !t.screen.AltScreen() {
			m.jumpPrompt(map[string]int{"alt+k": -1, "alt+j": 1}[key])
			return true
		}
	}
	t := m.activeTermTab()
	if t != nil {
		switch key { // F-121: scroll back through what scrolled away
		case "shift+pgup", "shift+up":
			step := 1
			if key == "shift+pgup" {
				_, rows := m.termGeom(false)
				step = max(rows-1, 1)
			}
			t.scroll += step
			t.hasJump = false
			return true
		case "shift+pgdown", "shift+down":
			step := 1
			if key == "shift+pgdown" {
				_, rows := m.termGeom(false)
				step = max(rows-1, 1)
			}
			t.scroll = max(t.scroll-step, 0)
			t.hasJump = false
			return true
		}
		t.scroll, t.hasJump = 0, false // typing returns to the live screen
	}
	if t == nil || t.sess == nil || t.exited {
		return true
	}
	if text, ok := strings.CutPrefix(key, "paste:"); ok {
		t.screen.Paste(text) // bracketed when the program asked for it
		return true
	}
	if data, ok := termKeyBytes(key); ok {
		_ = t.sess.Write(data)
	}
	return true
}

func (m *Model) activeTermTab() *termTab {
	if m.activeTerm < len(m.terms) {
		return m.terms[m.activeTerm]
	}
	return nil
}

func (m *Model) activeTermDir() (string, string) {
	if t := m.activeTermTab(); t != nil {
		if t.sess == nil { // a refused start keeps no session
			return t.dir, filepath.Base(t.dir)
		}
		return t.workDir(), t.sess.Label() // where the shell is now (F-157)
	}
	if len(m.members) > 0 {
		return m.members[0].path, m.members[0].name
	}
	return "", ""
}

// altDigitIndex maps "alt+1".."alt+9" to a tab index.
func altDigitIndex(key string, count int) int {
	if !strings.HasPrefix(key, "alt+") || len(key) != 5 {
		return -1
	}
	n := int(key[4] - '1')
	if n < 0 || n >= count {
		return -1
	}
	return n
}

// termKeyBytes converts keystroke strings into pty input bytes.
func termKeyBytes(key string) ([]byte, bool) {
	// Full key encoding for programs in the terminal (F-061): vim, htop
	// and shells need every ctrl-letter, alt combos, navigation and
	// function keys, in the xterm encoding.
	if b, ok := termSpecialKeys[key]; ok {
		return []byte(b), true
	}
	if rest, ok := strings.CutPrefix(key, "ctrl+"); ok && len(rest) == 1 {
		c := rest[0]
		switch {
		case c >= 'a' && c <= 'z':
			return []byte{c - 'a' + 1}, true
		case c == '@' || c == ' ':
			return []byte{0}, true
		case c >= '[' && c <= '_': // ctrl+[ \ ] ^ _
			return []byte{c - '@'}, true
		}
	}
	if rest, ok := strings.CutPrefix(key, "alt+"); ok {
		if b, ok := termKeyBytes(rest); ok {
			return append([]byte{0x1b}, b...), true // meta = ESC prefix
		}
	}
	if r := []rune(key); len(r) == 1 && r[0] >= 32 {
		return []byte(key), true
	}
	return nil, false
}

// termSpecialKeys are the named keys' xterm sequences.
var termSpecialKeys = map[string]string{
	"enter": "\r", "backspace": "\x7f", "tab": "\t", "shift+tab": "\x1b[Z",
	"esc": "\x1b", "space": " ", " ": " ",
	"up": "\x1b[A", "down": "\x1b[B", "right": "\x1b[C", "left": "\x1b[D",
	"home": "\x1b[H", "end": "\x1b[F", "pgup": "\x1b[5~", "pgdown": "\x1b[6~",
	"insert": "\x1b[2~", "delete": "\x1b[3~",
	"alt+up": "\x1b[1;3A", "alt+down": "\x1b[1;3B", "alt+right": "\x1b[1;3C", "alt+left": "\x1b[1;3D",
	"shift+up": "\x1b[1;2A", "shift+down": "\x1b[1;2B", "shift+right": "\x1b[1;2C", "shift+left": "\x1b[1;2D",
	"ctrl+up": "\x1b[1;5A", "ctrl+down": "\x1b[1;5B", "ctrl+right": "\x1b[1;5C", "ctrl+left": "\x1b[1;5D",
	"f1": "\x1bOP", "f2": "\x1bOQ", "f3": "\x1bOR", "f4": "\x1bOS",
	"f5": "\x1b[15~", "f6": "\x1b[17~", "f7": "\x1b[18~", "f8": "\x1b[19~",
	"f9": "\x1b[20~", "f10": "\x1b[21~", "f11": "\x1b[23~", "f12": "\x1b[24~",
}

func (m *Model) handleNavKey(key string) bool {
	if m.startVisible() && m.startKey(key) {
		return true
	}
	m.treeNote = ""
	switch key {
	case ":": // F-119: ex commands from the tree
		return m.startTreeOp(opCommand)
	case "a": // F-119 file operations
		return m.startTreeOp(opNew)
	case "r":
		return m.startTreeOp(opRename)
	case "d":
		return m.startTreeOp(opDelete)
	case "/":
		m.openFind()
		return true
	case "s":
		if m.searcher != nil && len(m.members) > 0 {
			m.openSearch()
			return true
		}
		return false
	case "enter", "l":
		n := m.cursorNode()
		if n == nil {
			return true
		}
		switch n.kind {
		case nodeFile:
			m.open(n)
		default:
			n.toggle()
			m.refreshRows()
		}
		return true
	case "h":
		if n := m.cursorNode(); n != nil && n.kind != nodeFile && n.expanded {
			n.toggle()
			m.refreshRows()
		}
		return true
	}
	return m.list.HandleKey(key)
}

func (m *Model) cursorNode() *node {
	if m.list.Cursor < len(m.rows) {
		return m.rows[m.list.Cursor].node
	}
	return nil
}

// bufTab is one open buffer with its display identity.
type bufTab struct {
	ed     *textbuf.Editor
	vp     string
	path   string
	syntax *highlighter // per-tab buffer colorizer (F-026 P4)
	gutter gutterState  // git change markers (F-040)
	blame  blameState   // inline blame, loaded off the UI goroutine (F-143)
	sem    semState     // semantic tokens from the language server (F-173)
	fold   foldSrc      // where the fold ranges come from; the folds live in the buffer, shared by every pane (F-176)

	tabWidth    int       // .editorconfig tab_width for this buffer; 0 = the setting (F-160)
	diskWarned  bool      // the current on-disk change was already reported (F-115)
	noAutosave  bool      // autosave hit a changed-on-disk or write error; off until the buffer is clean (F-142)
	baseHash    string    // hash of the disk text this tab loaded or last saved (F-161)
	baseMTime   int64     // that file's mtime, unix nanoseconds
	swapSeen    string    // text at the last change the swap saw
	swapAt      time.Time // when it changed
	swapKnown   bool
	swapPending bool     // changed since the last swap write
	swapWritten bool     // a swap exists for this tab's edits
	noSwap      bool     // another DHI owns the swap, or the recovery card is undecided
	edit        *editJob // a program (the rebase) waits for this buffer (F-165)
}

// active returns the focused tab's editor, or nil.
func (m *Model) active() *textbuf.Editor {
	if m.activeTab < len(m.bufs) {
		return m.bufs[m.activeTab].ed
	}
	return nil
}

func (m *Model) open(n *node) { m.openNode(n, false) }

// openNode is the one open path. confirmed skips the large-file check
// (the user already said yes, F-138).
func (m *Model) openNode(n *node, confirmed bool) {
	vpath := n.name
	if vp, err := m.ws.VPathFor(n.path); err == nil {
		vpath = vp.String()
	}
	for i, t := range m.bufs {
		if t.path == n.path {
			m.openPath, m.openVPath = n.path, vpath
			m.activeTab = i // reuse existing buffer
			m.bufFocus = true
			m.act(tutorial.EvEditorOpen)
			return
		}
	}
	if !confirmed {
		if size, big := largeTextFile(n.path); big { // F-138
			m.pendingOpen = &pendingFileOpen{node: n, size: size}
			m.bufFocus = true
			return
		}
	}
	m.openPath, m.openVPath = n.path, vpath

	be, err := textbuf.OpenFile(n.path)
	if err != nil {
		m.searchErr = err.Error()
		m.bufFocus = false
		return
	}
	be.SetCommandDelegate(m)
	be.SetIndent(m.indentFor(n.path, be.Buffer().Text())) // F-119
	be.SetTabWidth(m.editorPrefs().TabWidth)              // F-159
	m.applyEditorConfigOpen(be)                           // F-160
	be.SetBeforeSave(m.beforeSave)
	be.SetAfterSave(func(ed *textbuf.Editor) {
		m.snapshotSave(ed.Path(), ed.Buffer().Text()) // F-155: local history
		m.editorConfigSaved(ed.Path())                // F-160: a saved .editorconfig applies now
		m.savedSwap(ed.Path())                        // F-161: the swap is stale now
		m.lspDidSave(ed)                              // F-132: notify LSP of save
		if m.isSearchBuf(ed) {                        // F-168: :w on the search buffer asks before writing rows back
			m.searchBufSaved(ed)
			return
		}
		m.invalidateBlame(ed.Path())                            // F-143: lines moved
		if ed.Path() == m.commitPath() && m.commitRepo != nil { // F-121: :w commits
			m.gitMessage = m.commitFromBuffer(ed.Buffer().Text())
			m.commitDone = ed // closed once the key that saved it is handled
			return
		}
		if m.savedAt == nil {
			m.savedAt = map[string]time.Time{}
		}
		m.savedAt[ed.Path()] = time.Now() // F-120: undo-turn never reverts your own save
		m.act(tutorial.EvEditorSave)
		m.invalidateTreeGit() // the saved file's status letter may change
		m.refreshRows()
	})
	tab := &bufTab{ed: be, vp: m.openVPath, path: n.path, syntax: &highlighter{path: n.path}}
	tab.tabWidth = m.configFor(n.path).TabWidth
	m.bufs = append(m.bufs, tab)
	m.activeTab = len(m.bufs) - 1
	m.bufFocus = true
	m.lspOpenDoc(n.path, be.Buffer().Text())
	m.swapOnOpen(tab) // F-161
	m.noteRecent(n.path)
	m.act(tutorial.EvEditorOpen)
}

// closeBuffer drops the active tab; focus lands on the neighbor or the
// tree when none remain.
func (m *Model) closeBuffer() {
	if m.activeTab >= len(m.bufs) {
		m.bufFocus = false
		return
	}
	closing := m.activeTab
	m.finishEdit(m.bufs[closing])                           // F-165: a waiting rebase carries on or aborts
	m.dropSwap(m.bufs[closing])                             // F-161
	m.lspDidClose(m.bufs[closing].vp, m.bufs[closing].path) // F-132: notify LSP of close
	m.closed = append(m.closed, m.bufs[closing].path)       // F-119: :reopen
	m.bufs = append(m.bufs[:m.activeTab], m.bufs[m.activeTab+1:]...)
	switch {
	case len(m.bufs) == 0:
		m.bufFocus = false
		m.openPath, m.openVPath = "", "" // the start page comes back (F-119)
	case m.activeTab >= len(m.bufs):
		m.activeTab = len(m.bufs) - 1
	}
	m.splitActive() // a closed buffer leaves its panes; focus moves to a neighbor (F-166)
}

// refreshRows re-flattens the tree into list items.
func (m *Model) refreshRows() {
	m.rows = flatten(m.roots)
	items := make([]kit.Item, len(m.rows))
	for i, r := range m.rows {
		items[i] = m.treeItem(r)
	}
	cur := m.list.Cursor
	m.list.SetItems(items)
	if cur < len(items) {
		m.list.Cursor = cur
	}
}

func (m *Model) View() string {
	if m.toolCard != nil {
		return m.toolCardView(m.view())
	}
	if m.trustCard != nil {
		return m.trustCardView(m.view())
	}
	if m.pendingOpen != nil {
		return m.pendingOpenView(m.view())
	}
	if m.sbApply != nil {
		return m.searchApplyView(m.view())
	}
	if m.treeOp != nil {
		return m.treeOpView(m.view())
	}
	if m.undo != nil {
		return m.undoView(m.view())
	}
	if m.diff != nil {
		return m.diffView(m.view())
	}
	if m.branches != nil {
		return m.branchView(m.view())
	}
	if m.stash != nil {
		return m.stashViewOverlay(m.view())
	}
	if m.hist != nil {
		return m.histOverlay(m.view())
	}
	if m.swapCard != nil {
		return m.swapOverlay(m.view())
	}
	if m.graph != nil {
		return m.graphOverlay(m.view())
	}
	if m.lh != nil {
		return m.lhOverlay(m.view())
	}
	return m.view()
}

// cardOpen reports a card or dialog drawn over the editor by View; it owns
// every key, so the status row and the shell leave them to it (F-186).
func (m *Model) cardOpen() bool {
	return m.toolCard != nil || m.trustCard != nil || m.pendingOpen != nil || m.sbApply != nil ||
		m.treeOp != nil || m.undo != nil || m.diff != nil || m.branches != nil || m.stash != nil ||
		m.hist != nil || m.swapCard != nil || m.graph != nil || m.lh != nil
}

// mainPanelW is the width of the main (buffer) panel: the surface less the
// rail (flush with the full-width bottom panels, F-064) and the crew
// panel, which docks right while the buffer gives way.
func (m *Model) mainPanelW() int {
	w := m.width - m.railW()
	if m.railW() == 0 {
		w = m.width
	}
	if m.chat != nil && m.chat.open {
		w -= chatWidth
	}
	return maxInt(w, 10)
}

func (m *Model) view() string {
	if m.ws == nil {
		if m.startVisible() {
			return m.noWorkspaceStart()
		}
		return branding.NoWorkspace(m.width, m.height, m.version)
	}
	if m.fullScreenTerm() { // vim/htop/less in the terminal take the body
		return m.fullTermView()
	}
	if m.reviewOpen && len(m.proposals) > 0 {
		return m.reviewView()
	}
	if m.mode == modeSymbols && m.syms != nil {
		return m.symbolsView()
	}
	if m.mode == modeWorkspaceSyms && m.wsym != nil {
		return m.wsymView()
	}
	if m.mode == modeCalls && m.calls != nil {
		return m.callsView()
	}
	if m.mode == modeTasks && m.taskPick != nil {
		return m.taskPickView()
	}
	if m.mode == modeTests && m.testing != nil {
		return m.testsView()
	}
	if m.mode == modeDebug && m.dbg != nil {
		return m.debugView()
	}
	switch m.mode {
	case modeFind:
		return m.findView()
	case modeSearchQuery:
		return m.searchView()
	default:
		return m.navView()
	}
}

// Click implements the shell's click seam (F-055): a file-tree row is
// selected (and the tree focused); clicking the selected row again opens
// the file or toggles the folder, like enter.
func (m *Model) Click(x, y int) bool {
	if m.splitActive() && m.mode == modeNav && !m.reviewOpen {
		if r := m.paneAt(x, y); r != nil { // a click focuses the pane under it (F-166)
			if r.leaf != m.focus {
				m.focusPane(r.leaf)
				m.bufGeom = r.geom
			}
			m.bufFocus = true
			if _, ok := m.bufferPos(x, y); !ok {
				return true
			}
		}
	}
	if m.foldClick(x, y) { // the gutter marker of a fold toggles it (F-176)
		return true
	}
	if p, ok := m.bufferPos(x, y); ok { // a click in the text places the cursor (F-103)
		e := m.active()
		if e.Mode() == textbuf.ModeVisual {
			e.Key("esc")
		}
		e.Buffer().SetCursor(p)
		m.bufFocus, m.dragFrom = true, &p
		return true
	}
	if m.startVisible() && !m.reviewOpen && (m.ws == nil || x >= m.railW()) {
		return m.startClick(x-m.startOX, y-m.startOY)
	}
	if m.ws == nil || m.mode != modeNav || m.reviewOpen {
		return false
	}
	railW := m.railW()
	if railW == 0 || x >= railW {
		return false
	}
	i, ok := m.list.RowAt(y - 1) // panel top border
	if !ok {
		return false
	}
	m.bufFocus = false
	if m.list.Cursor == i {
		m.HandleKey("enter")
		return true
	}
	m.list.Cursor = i
	return true
}

func (m *Model) navView() string {
	bodyH := m.bodyHeight()
	rail := kit.NewPanel("files", false)
	savedListH := m.list.Height
	m.list.Width = maxInt(m.railW()-4, 8)
	m.list.Height = bodyH - 2 // panel header + foot; the keymap is on the status row (ADR-0040)
	content := splitLines(m.list.View())
	sb := m.list.Scroller() // capture with the live window height (F-025)
	// The inset well runs the rail's full height (F-064): a shade that
	// stopped at the last row made the empty rail read as another surface.
	well := theme.InsetBg().Render(strings.Repeat(" ", m.list.Width))
	for len(content) < bodyH-2 {
		content = append(content, well)
	}
	rail.SetContent(content...)
	rail.Width = maxInt(m.railW(), 1)
	rail.Height = bodyH
	rail.SetScroll(sb)
	m.list.Height = savedListH

	var main string
	title := mainTitle(m.openVPath)
	switch {
	case m.mode == modeResults: // search results win over an open buffer
		main = m.resultsBlock()
		title = "results"
	case m.active() != nil && m.previewOn && preview.IsMarkdown(m.active().Path()):
		main = m.previewView()
		title = "preview — " + title
	case m.active() != nil:
		e := m.active()
		chips := m.diagChip(e) + m.agentChip(e) + m.pairBadge() + m.pairChip(e.Path())
		vp := ""
		if t := m.focusedTab(); t != nil {
			vp = t.vp
		}
		title = m.bufferTitle(e, vp, m.mainPanelW(), chips) + chips
		main = m.bufferView()
	case m.openPath != "":
		main = strings.Join([]string{
			theme.TabActive().Render(m.openVPath),
			"",
			theme.Hint().Render("press enter on a file to edit"),
		}, "\n")
	default:
		title = "start"
		pageW := m.width - m.railW() - 5 // divider, padding both sides, and one spare from centring
		if m.chat != nil && m.chat.open {
			pageW -= chatWidth
		}
		main = strings.Join(m.startPage(maxInt(pageW, 20)), "\n")
	}

	railW := m.railW()
	if railW >= m.width { // narrow, nothing open: the tree is the view
		return m.withBottomPanels(rail.View())
	}
	mainW := m.mainPanelW()
	chatOpen := m.chat != nil && m.chat.open
	centered := kit.Center(main, maxInt(mainW-2, 10), maxInt(bodyH-2, 3))
	if m.startVisible() {
		// The page's zones are page-relative: record where Center put it
		// (inside the pane: one divider column, one header row).
		top, left := m.centerOffsets(splitLines(main), maxInt(mainW-2, 10), maxInt(bodyH-2, 3))
		m.startOX, m.startOY = railW+1+left, 1+top
	}
	if m.mode == modeResults || m.active() != nil {
		centered = main // lists and buffers are left-aligned
	}
	m.bufGeom.ok = false
	if m.active() != nil && m.mode != modeResults {
		strip := tabStrip(m.bufs, m.activeTab, mainW-2)
		centered = joinV(strip, centered)
		mdPrev := m.previewOn && preview.IsMarkdown(m.active().Path())
		if !mdPrev {
			// Inside the pane: one divider column, one header row, the tabs.
			m.bufGeom.ok, m.bufGeom.ox, m.bufGeom.oy = true, railW+1, 1+len(splitLines(strip))
		}
	}
	mainPanel := kit.NewPanel(title, true)
	mainPanel.SetContent(splitLines(centered)...)
	mainPanel.Width = mainW
	mainPanel.Height = bodyH

	out := mainPanel.View()
	mdPreview := m.previewOn && m.active() != nil && preview.IsMarkdown(m.active().Path())
	if m.mode != modeResults && !mdPreview && m.splitActive() {
		if panes := m.splitPanels(mainW, bodyH); panes != "" {
			out = panes
		}
	}
	if railW > 0 {
		out = joinH(rail.View(), out)
	}
	if chatOpen {
		chatPanel := kit.NewPanel("crew", true)
		body := m.chat.view(bodyH)
		chatPanel.SetContent(splitLines(body)...)
		chatPanel.Width = chatWidth
		chatPanel.Height = bodyH
		out = joinH(out, chatPanel.View())
	}
	return m.withBottomPanels(out)
}

// withBottomPanels stacks the git panel and the terminal drawer under
// the main row when they are open.
func (m *Model) withBottomPanels(out string) string {
	if m.gitOpen {
		out += "\n" + m.gitPanelView()
	}
	if m.drawerOpen {
		out += "\n" + m.drawerView()
	}
	return out
}

// railW is the file tree's width for the current terminal (F-054): it
// shrinks with the window, and below the compact breakpoint only one
// pane shows — the open buffer (rail 0) or, with nothing open, the
// tree at full width.
func (m *Model) railW() int {
	switch {
	case m.width >= kit.WWide:
		return 34
	case m.width >= kit.WDock:
		return 28
	case m.width >= kit.WCompact:
		return 24
	case m.active() != nil:
		return 0
	}
	return m.width
}

// ExecEx implements textbuf.CommandDelegate: buffer-list ex commands.
func (m *Model) ExecEx(requester *textbuf.Editor, cmd string) bool {
	if msg, ok := m.splitCommand(cmd); ok {
		requester.SetMessage(msg)
		return true
	}
	if msg, ok := m.pairCommand(cmd); ok {
		requester.SetMessage(msg)
		if strings.HasPrefix(cmd, "pair") && m.pairAgent != "" {
			m.act(tutorial.EvEditorPair)
		}
		return true
	}
	if msg, ok := m.lspCommand(cmd); ok {
		requester.SetMessage(msg)
		return true
	}
	if msg, ok := m.installCommand(cmd); ok {
		requester.SetMessage(msg)
		return true
	}
	if msg, ok := m.trustCommand(cmd); ok {
		requester.SetMessage(msg)
		return true
	}
	if msg, ok := m.wrapCommand(cmd); ok {
		requester.SetMessage(msg)
		return true
	}
	if msg, ok := m.inlayCommand(cmd); ok {
		requester.SetMessage(msg)
		return true
	}
	if msg, ok := m.ghostCommand(cmd); ok {
		requester.SetMessage(msg)
		return true
	}
	if msg, ok := m.outlineCommand(cmd); ok {
		requester.SetMessage(msg)
		return true
	}
	if msg, ok := m.rebaseCommand(requester, cmd); ok {
		requester.SetMessage(msg)
		return true
	}
	if msg, ok := m.blameCommand(cmd); ok {
		requester.SetMessage(msg)
		return true
	}
	if msg, ok := m.semanticCommand(cmd); ok {
		requester.SetMessage(msg)
		return true
	}
	if msg, ok := m.callsCommand(cmd); ok {
		requester.SetMessage(msg)
		return true
	}
	if msg, ok := m.peekCommand(cmd); ok {
		requester.SetMessage(msg)
		return true
	}
	if msg, ok := m.fmtCommand(cmd); ok {
		requester.SetMessage(msg)
		if strings.TrimSpace(cmd) == "fmt" && msg == "formatted" {
			m.act(tutorial.EvEditorFormat)
		}
		return true
	}
	if msg, ok := m.grepCommand(cmd); ok {
		requester.SetMessage(msg)
		return true
	}
	if msg, ok := m.fileCommand(requester, cmd); ok {
		requester.SetMessage(msg)
		return true
	}
	if msg, ok := m.sendCommand(requester, cmd); ok {
		requester.SetMessage(msg)
		return true
	}
	if msg, ok := m.symCommand(cmd); ok {
		requester.SetMessage(msg)
		return true
	}
	if msg, ok := m.wsymCommand(cmd); ok {
		requester.SetMessage(msg)
		return true
	}
	if msg, ok := m.taskCommand(cmd); ok {
		requester.SetMessage(msg)
		return true
	}
	if msg, ok := m.testCommand(cmd); ok {
		requester.SetMessage(msg)
		if msg == "running tests…" {
			m.act(tutorial.EvEditorTest)
		}
		return true
	}
	if msg, ok := m.debugCommand(cmd); ok {
		requester.SetMessage(msg)
		if strings.HasPrefix(cmd, "break") && strings.HasPrefix(msg, "breakpoint set") {
			m.act(tutorial.EvEditorBreak)
		}
		return true
	}
	switch {
	case cmd == "bn" && len(m.bufs) > 0:
		m.activeTab = (m.activeTab + 1) % len(m.bufs)
		requester.SetMessage("")
		return true
	case cmd == "bp" && len(m.bufs) > 0:
		m.activeTab = (m.activeTab - 1 + len(m.bufs)) % len(m.bufs)
		requester.SetMessage("")
		return true
	case strings.HasPrefix(cmd, "b "):
		pat := strings.TrimSpace(strings.TrimPrefix(cmd, "b "))
		var hits []int
		for i, t := range m.bufs {
			if strings.Contains(t.vp, pat) || strings.Contains(t.path, pat) {
				hits = append(hits, i)
			}
		}
		switch len(hits) {
		case 0:
			requester.SetMessage("no matching buffer: " + pat)
		case 1:
			m.activeTab = hits[0]
			requester.SetMessage("")
		default:
			requester.SetMessage("more than one match for " + pat)
		}
		return true
	}
	return false
}

// Finder (file names).

// askWithoutTeam answers ctrl+a before any agent exists: it opens the
// team step (DHI relaunches with the crew in a few seconds) or says how.
func (m *Model) askWithoutTeam() {
	if m.crew.Any() { // F-185: there is a team; building another would not help
		m.toast = &kit.Toast{Kind: kit.ToastWarning, Title: "Your agents can't start",
			Detail: m.crew.Why + " — " + m.crew.Action()}
		if m.crew.Fix != "" && m.start.RunStep != nil {
			m.start.RunStep(m.crew.Fix)
		} else if e := m.active(); e != nil {
			e.SetMessage(m.crew.Line())
		}
		return
	}
	m.toast = &kit.Toast{Kind: kit.ToastInfo, Title: "No agents yet",
		Detail: "pick a team — agents then answer in the chat (ctrl+a)"}
	if m.start.RunStep != nil {
		m.start.RunStep("team")
		return
	}
	if e := m.active(); e != nil {
		e.SetMessage("no agents yet — ctrl+p → Set up: Pick a team")
	}
}

func (m *Model) openFind() {
	if m.ws == nil {
		m.startNote = "Create a workspace first — press c (about 10 seconds)."
		return
	}
	if m.items == nil {
		m.items = fuzzy.NewIndex(indexFiles(m.roots, indexCap))
	}
	m.query, m.pairNext = nil, ""
	m.mode = modeFind
	m.applyQuery()
}

func (m *Model) applyQuery() {
	pat := string(m.query)
	m.results = m.items.Rank(pat)
	limit := len(m.results)
	if limit > findCapRows {
		limit = findCapRows
	}
	index := m.items.Items()
	items := make([]kit.Item, 0, limit)
	for _, r := range m.results[:limit] {
		items = append(items, kit.Item{Title: index[r.Index]})
	}
	m.findList.SetItems(items)
}

func (m *Model) handleFindKey(key string) bool {
	switch key {
	case "esc":
		m.mode = modeNav
		return true
	case "enter":
		return m.pickResult()
	}
	if q, ok := kit.EditRunes(m.query, key); ok {
		if string(q) != string(m.query) {
			m.query = q
			m.applyQuery()
		}
		return true
	}
	return m.findList.HandleKey(key)
}

// OpenPaths opens each absolute path in its own buffer, revealing it in
// the nav tree, and reports how many buffers opened. It is the
// cross-surface handoff seam used by the Reviewer's "open in editor"
// completion flow (F-005).
// OpenPaths opens files preloaded and focused.
func (m *Model) OpenPaths(paths ...string) int {
	opened := 0
	for _, p := range paths {
		if p == "" {
			continue
		}
		abs, err := filepath.Abs(p)
		if err != nil {
			continue
		}
		revealTo(m.roots, abs)
		m.refreshRows()
		m.open(&node{kind: nodeFile, path: abs, name: filepath.Base(abs)})
		opened++
	}
	return opened
}

// navRefs is every nav-tree root: members, then taken task worktrees.
func (m *Model) navRefs() []memberRef {
	return append(append([]memberRef(nil), m.members...), m.worktrees...)
}

// OpenWorktree adds dir to the nav tree as its own root — a task
// worktree the human just took (F-073) — expands it and puts the tree
// cursor on it, so the next keys browse and edit the task's files.
func (m *Model) OpenWorktree(label, dir string) bool {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return false
	}
	if st, err := os.Stat(abs); err != nil || !st.IsDir() {
		return false
	}
	known := false
	for _, w := range m.worktrees {
		known = known || w.path == abs
	}
	if !known {
		m.worktrees = append(m.worktrees, memberRef{name: label, path: abs})
	}
	m.roots = buildRoots(m.navRefs())
	for _, r := range m.roots {
		if r.path == abs && !r.expanded {
			r.toggle()
		}
	}
	m.refreshRows()
	for i, row := range m.rows {
		if row.node.path == abs {
			m.list.Cursor = i
			break
		}
	}
	m.items = nil // fuzzy find reindexes with the new root
	m.bufFocus = false
	return true
}

// FocusChat opens the chat sidebar focused (F-016 approval jump). False
// when this editor has no chat (no runtime wired).
func (m *Model) FocusChat() bool {
	if m.chat == nil {
		return false
	}
	m.termFocus, m.chatAfterTerm = false, false
	m.chat.Focus()
	return true
}

func (m *Model) pickResult() bool {
	sel, ok := m.findList.Selected()
	if !ok || sel.Title == "" {
		return true
	}
	idx := m.findList.Cursor
	if idx >= len(m.results) {
		return true
	}
	vpathStr := m.items.Items()[m.results[idx].Index]
	vp, err := workspace.ParseVPath(vpathStr)
	if err != nil {
		return true
	}
	abs, err := m.ws.Resolve(vp)
	if err != nil {
		return true
	}
	revealTo(m.roots, abs)
	m.refreshRows()
	if n := findByPath(m.roots, abs); n != nil {
		if i, ok := rowIndex(m.rows, n); ok {
			m.list.Cursor = clampIdx(i, len(m.rows)-1)
		}
	}
	m.open(&node{kind: nodeFile, path: abs, name: filepath.Base(abs)})
	if who := m.pairNext; who != "" {
		m.pairNext = ""
		m.pairWith(who)
	}
	m.mode = modeNav
	return true
}

func (m *Model) findView() string {
	head := "> " + string(m.query) + "▌"
	var body []string
	body = append(body, theme.Brand().Render(head), "")
	if len(m.findList.Items) == 0 {
		body = append(body, theme.TextDim().Render("  no matches"))
	}
	body = append(body, splitLines(m.findList.View())...)
	title := "find a file"
	if m.pairNext != "" {
		title += " to pair on with " + m.pairNext
	}
	return m.promptOver(title, body, min(64, m.width-2), "enter open · esc cancel · type to filter")
}

// promptOver draws a prompt box over the editor: what you were looking at
// stays in place around it (F-187).
func (m *Model) promptOver(title string, body []string, w int, hint string) string {
	body = append(body, "", theme.Hint().Render(hint))
	box := kit.Modal{Title: title, Lines: body, Width: max(w, 20)}
	return kit.Overlay(strings.Split(m.navView(), "\n"), box.View(), m.width, m.height)
}

// Content search (ripgrep fan-out across members).

func (m *Model) openSearch() {
	m.cancelSearch()
	m.searchQuery = nil
	m.searchErr = ""
	m.hits = nil
	m.lastQueryText = ""
	m.liveSearch, m.liveCapped = false, false
	m.mode = modeSearchQuery
}

// queueLiveSearch searches as you type (F-187): the running search stops
// at once, the next starts when typing pauses.
func (m *Model) queueLiveSearch() {
	m.cancelSearch()
	m.searchSeq++
	if len([]rune(strings.TrimSpace(string(m.searchQuery)))) < liveSearchMin {
		m.hits, m.lastQueryText, m.searchErr, m.liveCapped = nil, "", "", false
		return
	}
	seq := m.searchSeq
	m.queue(tea.Tick(searchDebounce, func(time.Time) tea.Msg { return searchTickMsg{seq} }))
}

// onSearchTick starts the live search unless a newer key or a mode change
// overtook its tick.
func (m *Model) onSearchTick(seq int) {
	q := strings.TrimSpace(string(m.searchQuery))
	if seq != m.searchSeq || m.mode != modeSearchQuery || len([]rune(q)) < liveSearchMin {
		return
	}
	m.startSearch(q)
	m.mode, m.liveSearch = modeSearchQuery, true
}

func (m *Model) handleSearchKey(key string) bool {
	switch key {
	case "esc":
		m.cancelSearch()
		m.searchSeq++ // a pending tick finds nothing to do
		m.mode = modeNav
		return true
	case "ctrl+r":
		m.searchRegex = !m.searchRegex
		m.queueLiveSearch()
		return true
	case "enter":
		if q := strings.TrimSpace(string(m.searchQuery)); q != "" {
			m.searchSeq++
			if m.liveSearch && !m.liveCapped && m.searchErr == "" && q == m.lastQueryText && m.searchRegex == m.lastQueryRegex {
				m.liveSearch = false
				m.mode = modeResults // the live search already reads everything
				return true
			}
			m.startSearch(q)
			return true
		}
		return true
	}
	q, ok := kit.EditRunes(m.searchQuery, key)
	if ok && string(q) != string(m.searchQuery) {
		m.searchQuery = q
		m.queueLiveSearch()
	}
	return ok
}

func (m *Model) startSearch(q string) {
	m.cancelSearch()
	ctx, cancel := context.WithCancel(context.Background())
	m.searchCancel = cancel
	m.searchGen++
	m.liveSearch, m.liveCapped = false, false
	m.hits = nil
	m.hitList = kit.List{Width: m.hitList.Width, Height: m.hitList.Height}
	m.lastQueryText = q
	m.lastQueryRegex = m.searchRegex
	m.resultsTitle = ""
	m.replace, m.replaceNote = nil, ""
	m.mode = modeResults

	roots := make([]string, len(m.members))
	for i, mem := range m.members {
		roots[i] = mem.path
	}
	var ch <-chan search.Hit
	var err error
	if m.searchRegex {
		rx, ok := m.searcher.(search.RegexSearcher)
		if !ok {
			err = fmt.Errorf("regex search is not available here (ctrl+r for fixed-string)")
		} else {
			ch, err = rx.SearchRegex(ctx, q, roots)
		}
	} else {
		ch, err = m.searcher.Search(ctx, q, roots)
	}
	if err != nil {
		m.searching = false
		m.hitsCh = nil
		m.searchErr = m.searchFailure(err)
		return
	}
	m.searchErr = ""
	m.searching = true
	m.hitsCh = ch
	m.queue(m.listenHits()) // the shell pumps the stream from here
}

func (m *Model) cancelSearch() {
	if m.searchCancel != nil {
		m.searchCancel()
		m.searchCancel = nil
	}
	m.hitsCh = nil
	m.searching = false
}

func (m *Model) handleResultsKey(key string) bool {
	if m.replace != nil {
		return m.handleReplaceKey(key)
	}
	switch key {
	case "esc":
		m.cancelSearch()
		m.mode = modeNav
		return true
	case "enter", "l":
		return m.jumpHit()
	case "o": // F-168: the hits as an editable buffer
		m.openResultsAsBuffer()
		return true
	case "r":
		if m.resultsTitle == "" { // a list (references, problems) has nothing to replace
			m.openReplace()
		}
		return true
	}
	return m.hitList.HandleKey(key)
}

func (m *Model) jumpHit() bool {
	if m.hitList.Cursor >= len(m.hits) {
		return true
	}
	row := m.hits[m.hitList.Cursor]
	vp, err := workspace.ParseVPath(row.vp)
	if err != nil {
		return true
	}
	abs, err := m.ws.Resolve(vp)
	if err != nil {
		return true
	}
	revealTo(m.roots, abs)
	m.refreshRows()
	if n := findByPath(m.roots, abs); n != nil {
		if i, ok := rowIndex(m.rows, n); ok {
			m.list.Cursor = clampIdx(i, len(m.rows)-1)
		}
	}
	m.open(&node{kind: nodeFile, path: abs, name: filepath.Base(abs)})
	if e := m.active(); e != nil && row.hit.Line > 0 { // land on the hit (F-116)
		e.Buffer().SetCursor(textbuf.Pos{Line: row.hit.Line - 1, Col: hitCol(row.hit)})
	}
	return true
}

// hitCol converts a hit's byte column to the rune column the buffer uses.
func hitCol(h search.Hit) int {
	if h.Column <= 0 || h.Column > len(h.Text) {
		return 0
	}
	return utf8.RuneCountInString(h.Text[:h.Column])
}

func (m *Model) resultsBlock() string {
	if m.replace != nil {
		return m.replaceBlock(maxInt(m.width-m.railW()-8, 20))
	}
	head := theme.TabActive().Render("results for " + strconv.Quote(m.lastQueryText))
	if m.resultsTitle != "" {
		head = theme.TabActive().Render(m.resultsTitle)
	}
	if m.lastQueryRegex {
		head += theme.Hint().Render(" (regex)")
	}
	if m.replaceNote != "" {
		head += "\n" + theme.SuccessText().Render(theme.GlyphCheck+" "+m.replaceNote)
	}
	switch {
	case m.searchErr != "":
		return head + "\n\n" + theme.DangerText().Render(m.searchErr)
	case len(m.hits) == 0 && m.searching:
		return head + "\n\n" + theme.TextDim().Render("searching…")
	case len(m.hits) == 0:
		return head + "\n\n" + theme.TextDim().Render("no matches")
	}
	count := theme.Hint().Render(kit.Count(len(m.hits), "hit") + searchStateSuffix(m.searching))
	lines := append([]string{head + "  " + count, ""}, splitLines(m.hitList.View())...)
	lines = append(lines, "", theme.Hint().Render("⏎ jump · r replace · o as buffer · esc back"))
	return strings.Join(lines, "\n")
}

func searchStateSuffix(searching bool) string {
	if searching {
		return " · searching…"
	}
	return ""
}

func (m *Model) searchView() string {
	mode, other := "text", "ctrl+r regex"
	if m.searchRegex {
		mode, other = "regex", "ctrl+r plain text"
	}
	w := min(100, m.width-2)
	rows := min(max(m.height-10, 3), 14)
	body := []string{theme.Brand().Render("/ " + string(m.searchQuery) + "▌"), ""}
	status := mode + " search in every repo"
	switch {
	case m.searchErr != "":
		status = theme.DangerText().Render(m.searchErr)
	case m.lastQueryText == "" && !m.searching:
		status = theme.TextDim().Render(status)
	case len(m.hits) == 0 && m.searching:
		status = theme.TextDim().Render("searching…")
	case len(m.hits) == 0:
		status = theme.TextDim().Render("no matches")
	case m.liveCapped:
		status = theme.TextDim().Render("first " + kit.Count(len(m.hits), "hit") + " · enter reads the rest")
	default:
		status = theme.TextDim().Render(kit.Count(len(m.hits), "hit") + searchStateSuffix(m.searching))
	}
	body = append(body, status, "")
	for i := 0; i < rows; i++ { // a fixed height: the box must not jump while hits stream in
		line := ""
		if i < len(m.hits) {
			h := m.hits[i]
			at := h.vp + ":" + itoa(h.hit.Line)
			line = theme.AccentText().Render(at) + "  " + theme.TextDim().Render(strings.ReplaceAll(truncateRunes(h.text, w), "\t", " "))
		}
		body = append(body, line)
	}
	return m.promptOver("search", body, w, "enter results · "+other+" · esc cancel")
}

// applySuggestion inserts text at the cursor of the active buffer, if any.
// ApplyReplace edits a file the way the editor would: through the live
// buffer when the file is open (one undo step, saved by the human),
// else the file on disk. Refuses absent/ambiguous matches unless all
// (ADR-0023 editor_apply_edit).
func (m *Model) ApplyReplace(abs, old, new string, all bool) error {
	for _, t := range m.bufs {
		if t.path == abs {
			_, err := t.ed.Buffer().ReplaceText(old, new, all)
			if err != nil {
				return err
			}
			m.markAgentEdit(abs)
			return nil
		}
	}
	data, err := os.ReadFile(abs)
	if err != nil {
		return err
	}
	content := string(data)
	count := strings.Count(content, old)
	switch {
	case count == 0:
		return fmt.Errorf("old text not found in %s", abs)
	case count > 1 && !all:
		return fmt.Errorf("old text appears %d times in %s (set replace_all or narrow it)", count, abs)
	}
	var replaced string
	if all {
		replaced = strings.ReplaceAll(content, old, new)
	} else {
		replaced = strings.Replace(content, old, new, 1)
	}
	if err := os.WriteFile(abs, []byte(replaced), 0o644); err != nil {
		return err
	}
	m.markAgentEdit(abs)
	return nil
}

// markAgentEdit stamps the last agent-applied edit so the title shows the
// active-editing indicator (F-035 Part B).
func (m *Model) markAgentEdit(abs string) {
	m.agentEditPath = abs
	m.agentEditAt = time.Now()
}

// agentChip is the active-editing indicator appended to the buffer title:
// non-empty only while e is the buffer an agent just edited.
func (m *Model) agentChip(e *textbuf.Editor) string {
	if e == nil || m.agentEditPath == "" {
		return ""
	}
	if e.Path() != m.agentEditPath {
		return ""
	}
	if time.Since(m.agentEditAt) > agentEditWindow {
		return ""
	}
	return "  " + theme.SuccessText().Render("● agent editing")
}

func (m *Model) applySuggestion(text string) {
	e := m.active()
	if e == nil || text == "" {
		return
	}
	b := e.Buffer()
	// F-117: a visual selection is replaced, as in an inline edit; with
	// none the block goes in at the cursor as whole lines.
	if e.BlockSelection() { // its bounds enclose text outside the block (F-159)
		e.SetMessage("a block selection cannot take a suggestion: use v or V")
		return
	}
	if _, from, to, ok := e.Selection(); ok {
		b.ApplyEdit(from, to, text)
		e.Key("esc")
		m.lspSync()
		return
	}
	b.BeginUndoGroup()
	for _, line := range strings.Split(text, "\n") {
		b.InsertString(line)
		b.InsertString("\n")
	}
	b.EndUndoGroup()
	m.lspSync()
}

// Small local helpers.

func itoa(n int) string { return strconv.Itoa(n) }

func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

// bufGeom is where the active buffer's text sits in the surface, recorded
// by the last render (F-103).
type bufGeom struct {
	ok        bool
	rowLine   []int               // wrap on: buffer line of each shown row (F-136)
	rowStart  []int               // wrap on: first rune (tab-expanded) of each shown row
	ox, oy    int                 // surface cell of the first text row's gutter
	textX     int                 // cells of gutter before the text
	top, rows int                 // first buffer line shown, and how many
	lines     []int               // closed folds hide lines: the buffer line of each shown row (F-176)
	left      int                 // columns scrolled off the left (F-119)
	inlay     map[int][]inlayCell // shown lines' inlay hints: virtual cells a click skips (F-169)
	sticky    []int               // buffer line of each pinned top row; a click jumps there (F-175)
}

// bufferPos maps a surface cell to a buffer position (false outside the
// text).
func (m *Model) bufferPos(x, y int) (textbuf.Pos, bool) {
	g := m.bufGeom
	e := m.active()
	if !g.ok || e == nil || m.mode != modeNav || m.reviewOpen || y < g.oy || y >= g.oy+g.rows || x < g.ox {
		return textbuf.Pos{}, false
	}
	line := g.top + y - g.oy
	if r := y - g.oy; r < len(g.sticky) { // a pinned header row: its symbol
		return textbuf.Pos{Line: g.sticky[r]}, true
	}
	if g.lines != nil { // closed folds hide lines between the rows (F-176)
		if y-g.oy >= len(g.lines) {
			return textbuf.Pos{}, false
		}
		line = g.lines[y-g.oy]
	}
	if g.rowLine != nil { // wrapped: rows map to a line and where it starts
		r := y - g.oy
		if r >= len(g.rowLine) {
			return textbuf.Pos{}, false
		}
		line = g.rowLine[r]
		plain := expandTabs(e.Buffer().Line(line))
		idx := runeAtCellHinted(plain, g.rowStart[r], max(x-g.ox-g.textX, 0), g.inlay[line])
		return textbuf.Pos{Line: line, Col: runeCol(e.Buffer().Line(line), idx)}, true
	}
	if line >= e.Buffer().LineCount() {
		return textbuf.Pos{}, false
	}
	vc := max(x-g.ox-g.textX, 0) + g.left
	if cells := g.inlay[line]; len(cells) > 0 {
		vc = devirtCell(cells, vc) // hints are not text
	}
	return textbuf.Pos{Line: line, Col: runeCol(e.Buffer().Line(line), vc)}, true
}

// runeCol is the rune index under visual column vc (tabs expanded).
func runeCol(raw string, vc int) int {
	v := 0
	rs := []rune(raw)
	for i, r := range rs {
		w := 1
		if r == '\t' {
			w = tabStop - v%tabStop
		}
		if vc < v+w {
			return i
		}
		v += w
	}
	return len(rs)
}

// Drag extends a selection from the last click (F-103): the text between
// becomes a visual selection that y copies.
func (m *Model) Drag(x, y int) bool {
	if m.dragFrom == nil {
		return false
	}
	p, ok := m.bufferPos(x, y)
	if !ok {
		return false
	}
	e := m.active()
	if p == *m.dragFrom && e.Mode() != textbuf.ModeVisual {
		return true
	}
	e.SelectFrom(*m.dragFrom)
	e.Buffer().SetCursor(p)
	return true
}

// Release ends a drag.
func (m *Model) Release(x, y int) bool {
	held := m.dragFrom != nil
	m.dragFrom = nil
	return held
}
