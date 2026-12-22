// Package recall finds what an agent already knows about the work in
// front of it (F-192): its journal and archives, notes, past work and
// lessons, and the team's knowledge base, scored in one corpus. It is
// lexical (TF-IDF over words, ADR-0005: no model, nothing downloaded).
package recall

import (
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/drjzlyan/dhi/internal/agentkit/episode"
	"github.com/drjzlyan/dhi/internal/agentkit/knowledge"
	"github.com/drjzlyan/dhi/internal/agentkit/lessons"
	"github.com/drjzlyan/dhi/internal/agentkit/memory"
)

// Where a memory comes from.
const (
	Journal   = "journal"
	Notes     = "notes"
	Work      = "past work"
	Lesson    = "lesson"
	Knowledge = "knowledge base"
)

// Item is one thing the agent knows.
type Item struct {
	Source string
	Ref    string // the journal kind, the episode key, the KB title
	At     time.Time
	Text   string
	Score  float64 // 0..1 after a search
}

// Line is the item as a prompt or a dialog shows it.
func (i Item) Line(runes int) string {
	where := i.Source
	if i.Ref != "" {
		where += ", " + i.Ref
	}
	if !i.At.IsZero() {
		where = i.At.Format("2006-01-02") + " " + where
	}
	t := strings.Join(strings.Fields(i.Text), " ")
	if r := []rune(t); runes > 0 && len(r) > runes {
		t = string(r[:runes-1]) + "…"
	}
	return "[" + where + "] " + t
}

// Store searches the memory of a workspace's agents. Any part may be nil.
type Store struct {
	Memory    *memory.Store
	Episodes  *episode.Store
	Lessons   *lessons.Store
	Knowledge interface {
		Docs() []knowledge.Doc
		Files() []string
	}
	Now func() time.Time

	mu     sync.Mutex
	cached map[string]*corpus
	builds int
}

type corpus struct {
	key   string
	items []Item
	index *knowledge.Index
	warns []string
}

// Query narrows a search.
type Query struct {
	Text  string
	Limit int
	// Sources keeps only these; empty = all.
	Sources []string
	// Skip leaves an item out (already in the prompt).
	Skip func(Item) bool
}

const (
	// floor is the similarity below which a match is noise.
	floor = 0.08
	// maxJournal bounds how much history is indexed, newest kept.
	maxJournal = 5000
	halfLife   = 90 * 24 * time.Hour
)

// Search returns what agent knows about q, best first. warns name parts
// of its memory that could not be read.
func (s *Store) Search(agent string, q Query) (items []Item, warns []string, err error) {
	if strings.TrimSpace(q.Text) == "" || q.Limit <= 0 {
		return nil, nil, nil
	}
	c, err := s.corpus(agent)
	if err != nil {
		return nil, nil, err
	}
	now := time.Now()
	if s.Now != nil {
		now = s.Now()
	}
	want := map[string]bool{}
	for _, src := range q.Sources {
		want[src] = true
	}
	var hits []Item
	for i, sim := range c.index.Similarity(q.Text) {
		it := c.items[i]
		if sim < floor || len(want) > 0 && !want[it.Source] || q.Skip != nil && q.Skip(it) {
			continue
		}
		// Relevance decides; age only settles near-ties.
		recency := 0.5
		if !it.At.IsZero() {
			recency = 1 / (1 + float64(max(now.Sub(it.At), 0))/float64(halfLife))
		}
		it.Score = sim * (0.85 + 0.15*recency)
		hits = append(hits, it)
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].Score != hits[j].Score {
			return hits[i].Score > hits[j].Score
		}
		return hits[i].At.After(hits[j].At)
	})
	for _, h := range hits {
		if len(items) == q.Limit {
			break
		}
		dup := false
		for k := range items {
			if same(items[k].Text, h.Text) {
				if dup = true; h.At.After(items[k].At) { // the newest wording stands
					h.Score = items[k].Score
					items[k] = h
				}
				break
			}
		}
		if !dup {
			items = append(items, h)
		}
	}
	return items, c.warns, nil
}

// same reports two texts that say the same thing: nearly the same words.
func same(a, b string) bool {
	set := func(s string) map[string]bool {
		m := map[string]bool{}
		for _, w := range strings.Fields(strings.ToLower(s)) {
			m[strings.Trim(w, ".,;:!?`\"'()")] = true
		}
		return m
	}
	x, y := set(a), set(b)
	both := 0
	for w := range x {
		// A different number is a different fact ("port 8080", "port 9090").
		if y[w] {
			both++
		} else if strings.ContainsAny(w, "0123456789") {
			return false
		}
	}
	for w := range y {
		if !x[w] && strings.ContainsAny(w, "0123456789") {
			return false
		}
	}
	return both > 0 && float64(both)/float64(len(x)+len(y)-both) >= 0.8
}

// corpus is everything agent may read, indexed; rebuilt only when a file
// behind it changed.
func (s *Store) corpus(agent string) (*corpus, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	files, err := s.files(agent)
	if err != nil {
		return nil, err
	}
	var key strings.Builder
	for _, f := range files {
		if st, err := os.Stat(f); err == nil {
			fmt.Fprintf(&key, "%s %d %d\n", f, st.Size(), st.ModTime().UnixNano())
		}
	}
	if c := s.cached[agent]; c != nil && c.key == key.String() {
		return c, nil
	}
	c := s.build(agent)
	c.key = key.String()
	docs := make([]string, len(c.items))
	for i, it := range c.items {
		docs[i] = it.Ref + " " + it.Text
	}
	c.index = knowledge.NewIndex(docs)
	if s.cached == nil {
		s.cached = map[string]*corpus{}
	}
	s.cached[agent] = c
	s.builds++
	return c, nil
}

func (s *Store) files(agent string) ([]string, error) {
	var out []string
	if s.Memory != nil {
		fs, err := s.Memory.Files(agent)
		if err != nil {
			return nil, err
		}
		out = append(out, fs...)
	}
	if s.Episodes != nil {
		out = append(out, s.Episodes.Files(agent)...)
	}
	if s.Lessons != nil {
		out = append(out, s.Lessons.Files(agent)...)
	}
	if s.Knowledge != nil {
		out = append(out, s.Knowledge.Files()...)
	}
	return out, nil
}

// build reads everything; a part that cannot be read is named, and the
// rest still answers.
func (s *Store) build(agent string) *corpus {
	c := &corpus{}
	warn := func(part string, err error) { c.warns = append(c.warns, part+" unavailable: "+err.Error()) }
	if s.Memory != nil {
		es, err := s.Memory.History(agent, maxJournal)
		if err != nil {
			warn("journal", err)
		}
		for _, e := range es {
			c.items = append(c.items, Item{Source: Journal, Ref: e.Kind, At: e.At, Text: e.Text})
		}
		notes, err := s.Memory.ReadNotes(agent)
		if err != nil {
			warn("notes", err)
		}
		for _, p := range paragraphs(notes) {
			c.items = append(c.items, Item{Source: Notes, Ref: p.head, Text: p.text})
		}
	}
	if s.Episodes != nil {
		es, err := s.Episodes.List(agent)
		if err != nil {
			warn("past work", err)
		}
		for _, e := range es {
			text := e.Goal
			for _, t := range []string{e.Summary, e.LastSummary} {
				if strings.TrimSpace(t) != "" {
					text += " → " + t
				}
			}
			if strings.TrimSpace(text) != "" {
				c.items = append(c.items, Item{Source: Work, Ref: e.Key, At: e.Updated, Text: text})
			}
		}
	}
	if s.Lessons != nil {
		ls, err := s.Lessons.List(agent)
		if err != nil {
			warn("lessons", err)
		}
		for _, l := range ls {
			if l.Status == lessons.StatusActive || l.Status == lessons.StatusPinned {
				c.items = append(c.items, Item{Source: Lesson, Ref: strings.Join(l.Tags, " "), At: l.Updated, Text: l.Text})
			}
		}
	}
	if s.Knowledge != nil {
		for _, d := range s.Knowledge.Docs() {
			c.items = append(c.items, Item{Source: Knowledge, Ref: d.Title, At: d.At, Text: d.Body})
		}
	}
	return c
}

type paragraph struct{ head, text string }

// paragraphs splits notes at blank lines and list items, each carrying
// the heading above it.
func paragraphs(notes string) []paragraph {
	var out []paragraph
	head, cur := "", ""
	flush := func() {
		if strings.TrimSpace(cur) != "" {
			out = append(out, paragraph{head, strings.TrimSpace(cur)})
		}
		cur = ""
	}
	for _, l := range strings.Split(notes, "\n") {
		t := strings.TrimSpace(l)
		switch {
		case t == "":
			flush()
		case strings.HasPrefix(t, "#"):
			flush()
			head = strings.TrimSpace(strings.TrimLeft(t, "#"))
		case strings.HasPrefix(t, "- "), strings.HasPrefix(t, "* "):
			flush()
			cur = t[2:]
		default:
			cur += " " + t
		}
	}
	flush()
	return out
}
