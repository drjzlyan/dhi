// Package setup holds the non-UI logic of the first-run wizard (F-043):
// persisted progress and workspace initialisation. Since ADR-0041 setup
// never auto-runs; the start page's checklist offers each step.
// It imports no tui package; the wizard surface injects it.
package setup

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/drjzlyan/dhi/internal/settings"
	"github.com/drjzlyan/dhi/internal/workspace"
)

// StateFile is the progress file name (user scope under the config dir,
// workspace scope under .dhi/).
const StateFile = "setup.json"

// State records what the wizard has done. Finished is set when a run
// reaches its last step; Steps maps a step id to when it was applied.
type State struct {
	Finished bool              `json:"finished"`
	Steps    map[string]string `json:"steps,omitempty"`
	// Skipped maps a step the user skipped to when (F-085): catch-up runs
	// never offer it again.
	Skipped map[string]string `json:"skipped,omitempty"`
	// LocalIdentity is the git identity the user chose to keep to this
	// workspace's repos (F-112): written to each member's .git/config,
	// and to members added later by a repair.
	LocalIdentity *Identity `json:"local_identity,omitempty"`
}

// Identity is a git author kept in setup state.
type Identity struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

// MarkSkipped records that the user skipped a step.
func (s *State) MarkSkipped(id string, at time.Time) {
	if s.Skipped == nil {
		s.Skipped = map[string]string{}
	}
	s.Skipped[id] = at.UTC().Format(time.RFC3339)
}

// Settled reports whether a step was applied or skipped before.
func (s State) Settled(id string) bool {
	_, skipped := s.Skipped[id]
	return s.Has(id) || skipped
}

// Mark records a step as applied.
func (s *State) Mark(id string, at time.Time) {
	if s.Steps == nil {
		s.Steps = map[string]string{}
	}
	s.Steps[id] = at.UTC().Format(time.RFC3339)
}

// Has reports whether a step was applied before.
func (s State) Has(id string) bool { _, ok := s.Steps[id]; return ok }

// WorkspaceSteps are the steps whose answer belongs to one workspace:
// applying or skipping them elsewhere says nothing about this one.
var WorkspaceSteps = map[string]bool{"workspace": true, "project": true, "team": true, "integrations": true, "initiative": true}

// Scoped is the progress that holds in a workspace: your steps from the
// user state, the workspace's steps from its own state only. Finished
// holds when either finished, so a finished user is never re-onboarded.
func Scoped(user, ws State) State {
	out := State{Finished: user.Finished || ws.Finished}
	pick := func(src map[string]string, workspace bool, mark func(string, string)) {
		for id, at := range src {
			if WorkspaceSteps[id] == workspace {
				mark(id, at)
			}
		}
	}
	add := func(dst *map[string]string) func(string, string) {
		return func(id, at string) {
			if *dst == nil {
				*dst = map[string]string{}
			}
			(*dst)[id] = at
		}
	}
	pick(user.Steps, false, add(&out.Steps))
	pick(user.Skipped, false, add(&out.Skipped))
	pick(ws.Steps, true, add(&out.Steps))
	pick(ws.Skipped, true, add(&out.Skipped))
	return out
}

// ForUser is st as the user file keeps it: your steps from st, and the
// workspace steps old had. Those count for nothing in that file (see
// Scoped), so a run in one workspace neither adds nor drops them.
func ForUser(old, st State) State {
	keep := func(old, now map[string]string) map[string]string {
		out := map[string]string{}
		for id, at := range now {
			if !WorkspaceSteps[id] {
				out[id] = at
			}
		}
		for id, at := range old {
			if WorkspaceSteps[id] {
				out[id] = at
			}
		}
		return out
	}
	st.Steps, st.Skipped = keep(old.Steps, st.Steps), keep(old.Skipped, st.Skipped)
	return st
}

// SaveWorkspaceState writes a run's progress to the workspace file at path.
// The wizard does not carry the git identity kept there (Scoped leaves it
// out), so the one on file stays. A file it cannot read is not overwritten.
func SaveWorkspaceState(path string, st State) error {
	old, err := LoadState(path)
	if err != nil {
		return err
	}
	if st.LocalIdentity == nil {
		st.LocalIdentity = old.LocalIdentity
	}
	return SaveState(path, st)
}

// LoadState reads a state file; a missing file is the zero State.
func LoadState(path string) (State, error) {
	var s State
	if path == "" {
		return s, nil
	}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return s, nil
	}
	if err != nil {
		return s, fmt.Errorf("setup: read %s: %w", path, err)
	}
	if err := json.Unmarshal(data, &s); err != nil {
		return State{}, fmt.Errorf("setup: parse %s: %w", path, err)
	}
	return s, nil
}

// SaveState writes the state atomically enough for a single-user file.
func SaveState(path string, s State) error {
	if path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("setup: %w", err)
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o644); err != nil {
		return fmt.Errorf("setup: write: %w", err)
	}
	return os.Rename(tmp, path)
}

// UserStatePath is <config dir>/dhi/setup.json, next to config.toml.
func UserStatePath() (string, error) {
	cfg, err := settings.DefaultUserPath()
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(cfg), StateFile), nil
}

// WorkspaceStatePath is <root>/.dhi/setup.json (gitignored).
func WorkspaceStatePath(root string) string {
	return filepath.Join(root, workspace.DHIDir, StateFile)
}

// MemberSpec is a proposed workspace member.
type MemberSpec struct {
	Name string
	Path string // relative to the workspace root; "." = the root itself
}

// DiscoverMembers proposes members for a new workspace at root: the root
// itself when it is a git repo, else each child directory that is one,
// else the root as a single member. Names are sanitised and de-duplicated.
func DiscoverMembers(root string) []MemberSpec {
	root = filepath.Clean(root)
	single := func() []MemberSpec {
		name := workspace.SanitizeName(filepath.Base(root))
		if name == "" {
			name = "workspace"
		}
		return []MemberSpec{{Name: name, Path: "."}}
	}
	if isGit(root) {
		return single()
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return single()
	}
	var out []MemberSpec
	seen := map[string]bool{}
	for _, e := range entries {
		if !e.IsDir() || e.Name()[0] == '.' {
			continue
		}
		if !isGit(filepath.Join(root, e.Name())) {
			continue
		}
		name := workspace.SanitizeName(e.Name())
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, MemberSpec{Name: name, Path: e.Name()})
	}
	if len(out) == 0 {
		return single()
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func isGit(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, ".git"))
	return err == nil
}

// RuntimeEntries are the per-user runtime paths under .dhi/ that stay
// out of version control, while the contract (workspace.toml,
// conventions.toml, standards.toml, project.toml, agents/) stays tracked.
// New runtime state is added here so existing workspaces get it through
// the gitignore repair (F-085).
var RuntimeEntries = []string{
	"channels/", "knowledge/", "memory/", "reviews/", "sessions/", "tasks/",
	"agents/.archived/", "agents/*/runs/",
	"config.toml", "marketplace.json", "unread.json", "welcome.seen", "setup.json", "org.toml",
	"evals/", "episodes/", "traces/", "exports/", "proposals/", "spend.jsonl", "grants.json", "tools/usage.toml", "tmp/", "hooks/",
	"mcp-home/", "cache/", "checkpoints/",
}

// GitignoreHeader opens .dhi/.gitignore.
const GitignoreHeader = `# DHI per-user runtime state (written by dhi setup). The contract files —
# workspace.toml, conventions.toml, standards.toml, project.toml, agents/*.toml — stay tracked.
`

// GitignoreBody is written to .dhi/.gitignore for new workspaces.
var GitignoreBody = GitignoreHeader + strings.Join(RuntimeEntries, "\n") + "\n"

// InitWorkspace creates a workspace at root with the given members (or
// the discovered ones when none are given) and the .dhi/.gitignore. It
// refuses to overwrite an existing workspace.
func InitWorkspace(root string, members []MemberSpec) ([]MemberSpec, error) {
	if len(members) == 0 {
		members = DiscoverMembers(root)
	}
	m := map[string]string{}
	for _, mem := range members {
		m[mem.Name] = mem.Path
	}
	if err := workspace.CreateWith(root, m); err != nil {
		return nil, err
	}
	ign := filepath.Join(root, workspace.DHIDir, ".gitignore")
	if _, err := os.Stat(ign); os.IsNotExist(err) {
		if err := os.WriteFile(ign, []byte(GitignoreBody), 0o644); err != nil {
			return nil, fmt.Errorf("setup: write .dhi/.gitignore: %w", err)
		}
	}
	if _, err := workspace.Load(root); err != nil {
		return nil, fmt.Errorf("setup: created workspace does not load: %w", err)
	}
	return members, nil
}
