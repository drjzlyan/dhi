package assign

import (
	"sort"
	"strings"

	"github.com/drjzlyan/dhi/internal/agentkit/install"
	"github.com/drjzlyan/dhi/internal/agentkit/library"
	"github.com/drjzlyan/dhi/internal/agentkit/manifest"
)

// Project is what a suggestion is matched against (F-191).
type Project struct {
	Stack []string // "Go", "React" (brief.Detect)
	Deps  []string // dependency names, as the manifest files spell them
	Tasks []string // titles of open tasks
}

// Suggestion is one skill or plugin this project could use, and why.
type Suggestion struct {
	Item   Item
	Plugin *install.PluginEntry // nil: a skill that is already here
	Agents []string             // who would use it
	Reason string
	score  int
}

// Key names a suggestion in the dismissed list.
func (s Suggestion) Key() string {
	if s.Plugin != nil {
		return "plugin:" + s.Plugin.Name
	}
	return "skill:" + s.Item.Name
}

// stackWords are the words a catalog uses for a stack entry, beyond its
// own name.
var stackWords = map[string][]string{
	"React": {"react", "frontend"}, "Next.js": {"nextjs", "frontend"}, "Vue": {"vue", "frontend"},
	"Svelte": {"svelte", "frontend"}, "Angular": {"angular", "frontend"}, "Go": {"golang"},
	"Node.js": {"nodejs"}, "Java/JVM": {"java", "jvm"}, ".NET": {"dotnet"}, "Tailwind": {"tailwind", "tailwindcss"},
}

// commonWords are dependency path parts that name no product.
var commonWords = map[string]bool{"github": true, "gitlab": true, "com": true, "org": true, "net": true, "golang": true, "www": true,
	"client": true, "core": true, "types": true, "node": true, "sdk": true, "api": true, "common": true, "utils": true, "plugin": true,
	"test": true, "testing": true, "data": true, "box": true, "react": true, "typescript": true, "io": true, "dev": true, "go": true, "js": true}

// At most this many of each: a short list gets read.
const maxHere, maxPlugins = 2, 4

// Suggest answers "what could this project use that nobody has?":
// skills already here that fit an agent, then catalog plugins that match
// the project's dependencies, open tasks or stack. Deterministic, with a
// reason for each; skip holds dismissed keys.
func Suggest(p Project, roster []*manifest.Agent, lib *library.Store, catalog []install.PluginEntry, installed func(plugin string) bool, pol Policy, skip map[string]bool) []Suggestion {
	var here, more []Suggestion
	if lib != nil {
		for _, e := range lib.Skills() {
			it := Item{Kind: KindSkill, Name: e.Slug, Description: e.Description}
			s := Suggestion{Item: it}
			if skip[s.Key()] || contains(pol.Skills, e.Slug) || len(Holders(roster, it)) > 0 {
				continue
			}
			picks := Recommend(it, roster, lib, nil)
			if len(picks) == 0 {
				continue
			}
			s.score, s.Reason = picks[0].Score, picks[0].AgentID+": "+picks[0].Reason
			for _, k := range picks {
				s.Agents = append(s.Agents, k.AgentID)
			}
			here = append(here, s)
		}
	}
	deps := map[string]string{} // word → the dependency it came from
	for _, d := range p.Deps {
		for _, w := range words(d) {
			if len(w) > 2 && !commonWords[w] && deps[w] == "" {
				deps[w] = d
			}
		}
	}
	for i := range catalog {
		e := catalog[i]
		s := Suggestion{Item: Item{Kind: KindSkill, Name: e.Name, Description: e.Description, Category: e.Category}, Plugin: &e}
		// A language server plugin does nothing here: DHI runs its own.
		if skip[s.Key()] || strings.HasSuffix(e.Name, "-lsp") || (installed != nil && installed(e.Name)) {
			continue
		}
		name := words(e.Name)
		if len(name) == 0 {
			continue
		}
		var why []string
		// The product's name leads a plugin's name ("stripe", "sentry-cli").
		if d := deps[name[0]]; d != "" {
			s.score += 5
			why = append(why, "you depend on "+d)
		}
		for _, t := range p.Tasks {
			if len(name[0]) > 3 && !commonWords[name[0]] && contains(words(t), name[0]) {
				s.score += 4
				why = append(why, "a task mentions it: "+t)
				break
			}
		}
	stack:
		for _, st := range p.Stack {
			ws := stackWords[st]
			if ws == nil {
				ws = words(st)
			}
			for _, w := range ws {
				if contains(name, w) { // in the name: it is about that stack
					s.score += 3
					why = append(why, "your stack has "+st)
					break stack
				}
			}
		}
		if s.score < 3 {
			continue
		}
		for _, k := range Recommend(s.Item, roster, lib, nil) {
			s.Agents = append(s.Agents, k.AgentID)
		}
		if len(s.Agents) > 0 {
			s.score++
		}
		s.Reason = strings.Join(why, "; ")
		more = append(more, s)
	}
	for _, l := range [][]Suggestion{here, more} {
		sort.SliceStable(l, func(i, j int) bool {
			if l[i].score != l[j].score {
				return l[i].score > l[j].score
			}
			return l[i].Item.Name < l[j].Item.Name
		})
	}
	// One plugin per product: sentry-cli must not push stripe out.
	seen, kept := map[string]bool{}, more[:0]
	for _, m := range more {
		if w := words(m.Item.Name)[0]; !seen[w] {
			seen[w] = true
			kept = append(kept, m)
		}
	}
	return append(here[:min(len(here), maxHere):min(len(here), maxHere)], kept[:min(len(kept), maxPlugins)]...)
}
