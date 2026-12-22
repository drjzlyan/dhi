package runtime

import (
	"fmt"
	"strings"

	"github.com/drjzlyan/dhi/internal/agentkit/knowledge"
	"github.com/drjzlyan/dhi/internal/agentkit/recall"
	"github.com/drjzlyan/dhi/internal/agentkit/untrusted"
)

// recallStore searches what the runtime's stores hold (F-192).
func recallStore(cfg Config) *recall.Store {
	s := &recall.Store{Memory: cfg.Memory, Episodes: cfg.Episodes, Lessons: cfg.Lessons}
	if kb, ok := cfg.Knowledge.(interface {
		Docs() []knowledge.Doc
		Files() []string
	}); ok && kb != nil {
		s.Knowledge = kb
	}
	return s
}

// Recall is what agentID knows about query, best first (Settings → BRAIN
// shows it; the memory_recall tool serves it).
func (r *Runtime) Recall(agentID, query string, limit int) ([]recall.Item, []string, error) {
	return r.mem.Search(agentID, recall.Query{Text: query, Limit: limit})
}

// recallTool is the memory_recall seam for one agent.
func (r *Runtime) recallTool(agentID string) func(query string, limit int) (string, error) {
	return func(query string, limit int) (string, error) {
		items, warns, err := r.Recall(agentID, query, limit)
		if err != nil {
			return "", err
		}
		var b strings.Builder
		for _, w := range warns {
			b.WriteString("(" + w + ")\n")
		}
		if len(items) == 0 {
			b.WriteString("nothing in your memory matches those words; try the names and terms it would have been written with")
			return b.String(), nil
		}
		var hits strings.Builder
		for _, it := range items {
			hits.WriteString("- " + it.Line(600) + "\n")
		}
		fmt.Fprintf(&b, "%d found, best first. Where two disagree, trust the newer one.\n%s", len(items), untrusted.Wrap("memory", hits.String()))
		return b.String(), nil
	}
}
