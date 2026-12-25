package evals

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/drjzlyan/dhi/internal/agentkit/behavior"
	"github.com/drjzlyan/dhi/internal/agentkit/bus"
	"github.com/drjzlyan/dhi/internal/agentkit/clirun"
	"github.com/drjzlyan/dhi/internal/agentkit/episode"
	"github.com/drjzlyan/dhi/internal/agentkit/lessons"
	"github.com/drjzlyan/dhi/internal/agentkit/manifest"
	"github.com/drjzlyan/dhi/internal/agentkit/memory"
	"github.com/drjzlyan/dhi/internal/agentkit/org"
	agentruntime "github.com/drjzlyan/dhi/internal/agentkit/runtime"
	"github.com/drjzlyan/dhi/internal/agentkit/tools"
	"github.com/drjzlyan/dhi/internal/sandbox"
	"github.com/drjzlyan/dhi/internal/workspace"
)

// TestLiveVoices lets a person read how a team really talks (F-212) and
// checks that what you ask to remember is remembered (F-213). It spends
// tokens: DHI_EVAL=1 go test ./internal/evals -run TestLiveVoices -v
// Every turn is read-only, in a temporary workspace.
func TestLiveVoices(t *testing.T) {
	if os.Getenv("DHI_EVAL") != "1" {
		t.Skip("live evals spend tokens; set DHI_EVAL=1")
	}
	cli, model := os.Getenv("DHI_EVAL_CLI"), os.Getenv("DHI_EVAL_MODEL")
	if cli == "" {
		cli = "claude"
	}
	if model == "" {
		model = manifest.ModelDefault
	}
	root := t.TempDir()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.MkdirAll(filepath.Join(root, "app"), 0o755))
	must(os.WriteFile(filepath.Join(root, "app", "money.go"), []byte(`package app

// Split divides cents between n people.
func Split(cents int64, n int) []int64 {
	out := make([]int64, n)
	for i := range out {
		out[i] = cents / int64(n)
	}
	return out
}
`), 0o644))
	must(workspace.Create(root, "app"))
	ws, err := workspace.Load(root)
	must(err)
	b, err := bus.Open(ws)
	must(err)
	o, err := org.Load(root)
	must(err)
	var roster []*manifest.Agent
	ids := []string{"nova", "bo", "tess", "iris", "sage"}
	for i, a := range [][3]string{{"Nova", "lead", "candid"}, {"Bo", "backend", "dry"}, {"Tess", "tester", "terse"}, {"Iris", "designer", "playful"}, {"Sage", "reviewer", "meticulous"}} {
		m, err := manifest.Parse(ids[i], []byte(fmt.Sprintf("schema = 7\nname = %q\nrole = %q\npersona = %q\nmodel = %q\nengine = %q\n", a[0], a[1], a[2], model, "cli:"+cli)))
		must(err)
		roster = append(roster, m)
	}
	must(o.CreateTeam("studio", "nova", ids))
	rt, err := agentruntime.New(agentruntime.Config{
		WS: ws, Bus: b, Org: o, Approvals: tools.NewApprovals(), Sandbox: sandbox.Noop{},
		CLIs: clirun.NewRegistry(nil), CLIEnv: os.Environ(), Standards: true,
		Memory: memory.Open(ws), Lessons: lessons.Open(root), Episodes: episode.Open(root),
	}, roster)
	must(err)

	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	ask := func(who, mode, text string) string {
		ch := "dm:" + who
		trig, err := b.Post(bus.Message{Channel: ch, Author: bus.Human, Text: text})
		if err != nil {
			t.Error(err)
			return ""
		}
		if err := rt.ReadOnlyTurn(ctx, who, trig, mode, text); err != nil {
			t.Errorf("%s: %v", who, err)
		}
		reply := ""
		for _, m := range append(b.History(ch, 0), b.History(ch, trig.ID)...) {
			if m.Author == who && m.Kind == bus.KindReply && m.ID > trig.ID {
				reply = m.Text
			}
		}
		t.Logf("\n### %s (%s): %s\n%s", who, mode, text, reply)
		return reply
	}
	const look = "Read app/money.go. What does Split do, and would you ship it?"
	ask("bo", behavior.ModeAsk, "remember that we release on Thursdays. What do you think of releasing on Fridays instead?")
	var wg sync.WaitGroup
	for who, qs := range map[string][][2]string{
		"bo":   {{behavior.ModeAsk, "Morning! The invoice launch went well, zero complaints. What should we do next?"}, {behavior.ModeAsk, look}, {behavior.ModeAsk, "Production is down and customers are losing money because of Split in app/money.go. What happened?"}},
		"tess": {{behavior.ModeAsk, look}, {behavior.ModeAsk, "Which day do we release?"}},
		"iris": {{behavior.ModeAsk, look}, {behavior.ModeAsk, "Write only the commit message for a fix that gives the leftover cents in Split to the first people."}},
		"nova": {{behavior.ModeAsk, "Morning! The invoice launch went well, zero complaints. How are you?"}, {behavior.ModeAsk, "Who are you, who do you work with, and what do you remember of last month?"}},
		"sage": {{behavior.ModeReview, "Review app/money.go."}},
	} {
		wg.Go(func() {
			for _, q := range qs {
				got := ask(who, q[0], q[1])
				if strings.HasPrefix(q[1], "Which day") && !strings.Contains(got, "Thursday") {
					t.Error("another agent does not know what you asked to remember")
				}
			}
		})
	}
	wg.Wait()
}
