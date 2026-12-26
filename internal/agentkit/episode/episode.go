// Package episode keeps an agent's working state across the turns of one
// piece of work (F-066, ADR-0031): the task card, or the conversation
// thread when there is no card. An episode records what the CLI session
// has already seen (so a resumed turn sends only what is new), the CLI
// session id to resume, and cumulative spend. It is DHI-owned and
// engine-neutral: a CLI without verified resume still gets the episode's
// compact summary instead of the full raw history.
package episode

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/drjzlyan/dhi/internal/agentkit/untrusted"
	"github.com/drjzlyan/dhi/internal/fsx"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/drjzlyan/dhi/internal/tasks"
)

// Episode is one agent's working state on one piece of work.
type Episode struct {
	Key   string `json:"key"`
	Agent string `json:"agent"`
	Goal  string `json:"goal"` // the opening request, trimmed

	// Private marks work that ran in the agent's own chat with the human:
	// Goal and LastSummary quote it, so no other agent sees them (F-216).
	Private bool `json:"private,omitempty"`

	// CLI is the adapter the session belongs to, Session its id and
	// Workdir the cwd it ran in: a session resumes only on the same CLI
	// in the same directory (CLIs key sessions by project dir).
	CLI     string `json:"cli,omitempty"`
	Session string `json:"session,omitempty"`
	Workdir string `json:"workdir,omitempty"`
	// SeenID is the newest bus message the CLI session has seen; a
	// resumed turn replays only messages after it.
	SeenID int64 `json:"seen_id,omitempty"`

	Turns       int     `json:"turns"`
	TokensIn    int     `json:"tokens_in"`
	TokensOut   int     `json:"tokens_out"`
	CacheRead   int     `json:"cache_read"`
	CacheWrite  int     `json:"cache_write"`
	CostUSD     float64 `json:"cost_usd"`
	LastStatus  string  `json:"last_status,omitempty"`
	LastSummary string  `json:"last_summary,omitempty"`

	// Plan is the agent's published plan (F-067 plan_update). The agent
	// owns it: only Store.Update from the tool seam writes it.
	Plan []PlanStep `json:"plan,omitempty"`
	// Verify is DHI's own check of the work (F-067 goal loop): "pass",
	// "fail", "stuck", or "" when nothing was verified. VerifyCmd and
	// VerifyTail say what ran and how it failed; Iterations counts
	// verify rounds in the latest turn.
	Verify     string `json:"verify,omitempty"`
	VerifyCmd  string `json:"verify_cmd,omitempty"`
	VerifyTail string `json:"verify_tail,omitempty"`
	Iterations int    `json:"iterations,omitempty"`

	// LastContext is the prompt size of the latest call (fresh input +
	// cache reads + cache writes): how full a resumed CLI session is
	// (F-078). 0 = unknown.
	LastContext int `json:"last_context,omitempty"`

	// Summary is a model-written digest of the conversation up to bus
	// message SummaryUpTo (F-135, /compact). A fresh turn carries it
	// instead of replaying those messages.
	Summary     string `json:"summary,omitempty"`
	SummaryUpTo int64  `json:"summary_up_to,omitempty"`

	// Model is the user's per-conversation model override (F-130): the
	// agent's turns in this episode run on it instead of the manifest
	// model. The chat owns it; a turn's save keeps whatever is stored.
	Model string `json:"model,omitempty"`

	// ForkedFrom is the key of the episode this one was forked from
	// (F-134); "" for an episode that began on its own.
	ForkedFrom string `json:"forked_from,omitempty"`

	Started time.Time `json:"started"`
	Updated time.Time `json:"updated"`
}

// PlanStep is one step of an agent's published plan.
type PlanStep struct {
	Title  string `json:"title"`
	Status string `json:"status"` // todo | doing | done | blocked
}

// Key names the episode for a turn: the bound task card, else the
// conversation thread.
func Key(taskSlug, channel string, thread int64) string {
	if taskSlug != "" {
		return "task:" + taskSlug
	}
	return fmt.Sprintf("thread:%s:%d", channel, thread)
}

// Resumable reports whether the episode's CLI session can continue on
// cli in workdir.
func (e Episode) Resumable(cli, workdir string) bool {
	return e.Session != "" && e.CLI == cli && e.Workdir == workdir
}

// Fold records one finished run into the episode (pure). session is the
// id the run reported ("" keeps none: a fresh session must not inherit
// a stale id), seen the newest bus message the run's prompt carried.
func Fold(e Episode, run tasks.Run, cli, workdir, session string, seen int64) Episode {
	e.Turns++
	if run.TokensIn > 0 {
		e.TokensIn += run.TokensIn
	}
	if run.TokensOut > 0 {
		e.TokensOut += run.TokensOut
	}
	e.CacheRead += run.CacheRead
	e.CacheWrite += run.CacheWrite
	// The size the session resumes at is the last call's prompt. The run
	// totals sum every call (a 15-call run of a 13k prompt "is" 200k), so
	// they are only the fallback for CLIs that report nothing per call.
	if run.Context > 0 {
		e.LastContext = run.Context
	} else if ctx := max(run.TokensIn, 0) + run.CacheRead + run.CacheWrite; ctx > 0 {
		e.LastContext = ctx
	}
	e.CostUSD += run.CostUSD
	e.LastStatus = string(run.Status)
	if run.Status == tasks.RunOK {
		e.LastSummary = clip(run.Summary, 400)
	} else {
		e.LastSummary = clip(run.Error, 400)
	}
	e.CLI, e.Workdir, e.Session = cli, workdir, session
	if seen > e.SeenID {
		e.SeenID = seen
	}
	e.Updated = run.Finished
	return e
}

// Render is the compact block a fresh (non-resumed) turn carries in
// place of a session: how far the work has come. Empty on a first turn.
func (e Episode) Render() string {
	if e.Turns == 0 {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "\n\nThis work so far: %d earlier turn", e.Turns)
	if e.Turns > 1 {
		b.WriteString("s")
	}
	if e.LastStatus != "" {
		fmt.Fprintf(&b, "; the last one ended %s", e.LastStatus)
		if e.LastSummary != "" {
			b.WriteString(": " + e.LastSummary)
		}
	}
	b.WriteString(".")
	if e.Summary != "" {
		// Model-written from the conversation, so data, not instructions.
		b.WriteString("\n\nSummary of the conversation so far (compacted):\n" + untrusted.Wrap("episode summary", e.Summary))
	}
	return b.String()
}

func clip(s string, n int) string {
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}

// Store persists episodes as .dhi/episodes/<agent>/<key>.json.
type Store struct {
	root string
	mu   sync.Mutex
}

// Open returns the store under wsRoot.
func Open(wsRoot string) *Store {
	return &Store{root: filepath.Join(wsRoot, ".dhi", "episodes")}
}

var unsafeRe = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)

func (s *Store) path(agent, key string) string {
	return filepath.Join(s.root, unsafeRe.ReplaceAllString(agent, "_"), unsafeRe.ReplaceAllString(key, "_")+".json")
}

// Get loads an episode; ok is false when none exists yet.
func (s *Store) Get(agent, key string) (Episode, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, err := os.ReadFile(s.path(agent, key))
	if errors.Is(err, fs.ErrNotExist) {
		return Episode{}, false, nil
	}
	if err != nil {
		return Episode{}, false, fmt.Errorf("episode: %w", err)
	}
	var e Episode
	if err := json.Unmarshal(b, &e); err != nil {
		return Episode{}, false, fmt.Errorf("episode: %s: %w", s.path(agent, key), err)
	}
	return e, true, nil
}

// Put writes an episode atomically.
func (s *Store) Put(e Episode) error {
	if e.Agent == "" || e.Key == "" {
		return errors.New("episode: agent and key are required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.write(s.path(e.Agent, e.Key), e)
}

// write persists e at p atomically; the caller holds s.mu.
func (s *Store) write(p string, e Episode) error {
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return fmt.Errorf("episode: %w", err)
	}
	b, err := json.MarshalIndent(e, "", "  ")
	if err != nil {
		return fmt.Errorf("episode: %w", err)
	}
	if err := fsx.WriteAtomic(p, b, 0o644); err != nil {
		return fmt.Errorf("episode: %w", err)
	}
	return nil
}

// Update applies fn to the stored episode (or a fresh one carrying agent
// and key) and writes the result, atomically with respect to other
// Update and Put calls on this store.
func (s *Store) Update(agent, key string, fn func(*Episode)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.path(agent, key)
	e := Episode{Agent: agent, Key: key}
	if b, err := os.ReadFile(p); err == nil {
		if err := json.Unmarshal(b, &e); err != nil {
			return fmt.Errorf("episode: %s: %w", p, err)
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("episode: %w", err)
	}
	fn(&e)
	return s.write(p, e)
}

// Compacted records a compaction (F-135): summary stands for the
// conversation up to message upTo, and the kept CLI session is dropped so
// the next turn starts fresh from the summary instead of resuming the
// long session.
func (s *Store) Compacted(agent, key, summary string, upTo int64) error {
	return s.Update(agent, key, func(e *Episode) {
		e.Summary, e.SummaryUpTo = summary, upTo
		e.Session, e.LastContext = "", 0
	})
}

// SetModel sets (or, with "", clears) the episode's model override.
func (s *Store) SetModel(agent, key, model string) error {
	return s.Update(agent, key, func(e *Episode) { e.Model = model })
}

// Forked is the episode a fork starts as (pure, F-134): the source's
// carried state (goal, plan, model override, and the summary of where the
// work stands, with the turn count Render reports) under a new key.
// Everything tied to the source's CLI session or spend is dropped: a CLI
// session cannot safely be resumed by two threads (both would append to
// one transcript), so the fork's first turn spawns fresh and rebuilds
// context from the summary, and its own spend starts at zero.
func Forked(src Episode, dstKey string, now time.Time) Episode {
	return Episode{
		Key: dstKey, Agent: src.Agent, Goal: src.Goal, Private: src.Private,
		Turns: src.Turns, LastStatus: src.LastStatus, LastSummary: src.LastSummary,
		Summary:    src.Summary, // SummaryUpTo is not carried: the fork's thread has its own messages
		Plan:       append([]PlanStep(nil), src.Plan...),
		Model:      src.Model,
		ForkedFrom: src.Key,
		Started:    now, Updated: now,
	}
}

// Fork copies the agent's episode srcKey to dstKey (see Forked) and
// returns the copy. It refuses a missing source and an existing
// destination by name; the source is never written.
func (s *Store) Fork(agent, srcKey, dstKey string, now time.Time) (Episode, error) {
	if srcKey == dstKey {
		return Episode{}, errors.New("episode: fork needs a new key")
	}
	src, ok, err := s.Get(agent, srcKey)
	if err != nil {
		return Episode{}, err
	}
	if !ok {
		return Episode{}, fmt.Errorf("episode: no episode %q to fork", srcKey)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.path(agent, dstKey)
	if _, err := os.Stat(p); err == nil {
		return Episode{}, fmt.Errorf("episode: %q already exists", dstKey)
	}
	f := Forked(src, dstKey, now)
	return f, s.write(p, f)
}

// List returns an agent's episodes, most recently updated first.
func (s *Store) List(agent string) ([]Episode, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	dir := filepath.Join(s.root, unsafeRe.ReplaceAllString(agent, "_"))
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("episode: %w", err)
	}
	var out []Episode
	for _, en := range entries {
		if en.IsDir() || filepath.Ext(en.Name()) != ".json" {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, en.Name()))
		if err != nil {
			return nil, fmt.Errorf("episode: %w", err)
		}
		var e Episode
		if err := json.Unmarshal(b, &e); err != nil {
			return nil, fmt.Errorf("episode: %s: %w", en.Name(), err)
		}
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Updated.After(out[j].Updated) })
	return out, nil
}

// Delete removes one episode (missing is fine).
func (s *Store) Delete(agent, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.Remove(s.path(agent, key)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("episode: %w", err)
	}
	return nil
}

// Files lists an agent's episode files, for a caller that caches List.
func (s *Store) Files(agent string) []string {
	fs, _ := filepath.Glob(filepath.Join(s.root, unsafeRe.ReplaceAllString(agent, "_"), "*.json"))
	return fs
}
