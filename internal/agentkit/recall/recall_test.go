package recall

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/drjzlyan/dhi/internal/agentkit/episode"
	"github.com/drjzlyan/dhi/internal/agentkit/lessons"
	"github.com/drjzlyan/dhi/internal/agentkit/memory"
	"github.com/drjzlyan/dhi/internal/jsonl"
	"github.com/drjzlyan/dhi/internal/workspace"
)

var now = time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)

func newStore(t *testing.T) (*Store, string) {
	t.Helper()
	root := t.TempDir()
	ws := &workspace.Workspace{Root: root}
	return &Store{Memory: memory.Open(ws), Episodes: episode.Open(root), Lessons: lessons.Open(root), Now: func() time.Time { return now }}, root
}

// write puts an entry straight into a journal file, at a time of our choosing.
func write(t *testing.T, root, agent, file string, at time.Time, text string) {
	t.Helper()
	p := filepath.Join(root, workspace.DirMemory, "agents", agent, file)
	if err := jsonl.Append(p, memory.Entry{At: at, Kind: "lesson", Text: text}); err != nil {
		t.Fatal(err)
	}
}

// facts an agent once wrote down, and how someone would ask for them
// later: other words around the shared terms, never the same sentence.
var facts = []struct{ text, ask string }{
	{"Stripe webhook retries arrive out of order; dedupe on event.id before touching the ledger", "Handle duplicate Stripe webhook events in the billing service"},
	{"Postgres migrations must run with lock_timeout=2s, a long lock took prod down in March", "Add a column to the orders table with a Postgres migration"},
	{"The iOS app caches feature flags for 10 minutes, so a flag flip is not instant", "Why does turning off a feature flag not reach iOS users right away?"},
	{"Invoice PDFs are rendered by the legacy Java service on port 8099, not by the API", "Fix the wrong currency symbol on invoice PDF files"},
	{"CI cache key includes the Go version; bump cacheVersion in ci.yml when it goes stale", "CI fails with stale Go cache after the toolchain upgrade"},
	{"Search relevance tests need the Elasticsearch fixture index loaded with make seed-search", "Search relevance tests are failing on my machine"},
	{"Marketing wants the phrase workspace, never project, in customer facing copy", "Write the customer facing copy for the new onboarding screen"},
	{"Rate limiter counts by API key, and internal jobs share one key, so batch jobs throttle each other", "Nightly batch jobs hit the rate limiter"},
	{"Timezone bug: reports use the account timezone, exports use UTC on purpose", "Exports show a different day than reports for accounts in Tokyo"},
	{"SSO login for Okta needs the relay state preserved or users land on a blank page", "Okta users see a blank page after SSO login"},
	{"Do not upgrade grpc past 1.62, the keepalive change breaks the mobile gateway", "Upgrade grpc and the other Go dependencies"},
	{"Checkout totals are computed in minor units as int64; floats caused a rounding refund", "Checkout totals are off by one cent for some refunds"},
}

func seedFacts(t *testing.T, root string) {
	t.Helper()
	verbs := []string{"Reviewed", "Refactored", "Documented", "Renamed", "Tidied", "Discussed"}
	things := []string{"settings page layout", "logging helper", "user avatar upload", "admin table sorting", "email footer", "test helpers", "error messages", "dark theme colours"}
	at := now.AddDate(0, 0, -300)
	n := 0
	for i := 0; i < 300; i++ {
		at = at.Add(24 * time.Hour)
		text := fmt.Sprintf("%s the %s in change %d", verbs[i%len(verbs)], things[i%len(things)], i)
		if i%25 == 3 && n < len(facts) {
			text = facts[n].text
			n++
		}
		file := "journal.jsonl"
		if i < 240 {
			file = "journal-" + at.Format("200601") + ".jsonl"
		}
		write(t, root, "bo", file, at, text)
	}
}

// The reason this package exists: the entry a request needs is found,
// where showing the newest entries never does.
func TestRecallBeatsNewest(t *testing.T) {
	s, root := newStore(t)
	seedFacts(t, root)
	recalled, newest, first := 0, 0, 0
	recent, err := s.Memory.Journal("bo", 5)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range facts {
		got, _, err := s.Search("bo", Query{Text: f.ask, Limit: 5})
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for i, it := range got {
			if it.Text == f.text {
				found = true
				if i == 0 {
					first++
				}
			}
		}
		if found {
			recalled++
		} else {
			t.Logf("missed: %q\n  got %v", f.ask, got)
		}
		for _, e := range recent {
			if e.Text == f.text {
				newest++
			}
		}
	}
	t.Logf("recall@5 %d/%d (first hit %d), newest five entries %d/%d", recalled, len(facts), first, newest, len(facts))
	if recalled < 11 || first < 10 || newest > 1 {
		t.Errorf("recall@5 = %d/%d, first = %d, newest = %d", recalled, len(facts), first, newest)
	}
}

func TestRecallKeepsAgentsApart(t *testing.T) {
	s, root := newStore(t)
	write(t, root, "eve", "journal.jsonl", now, "zebra deploy password is in the vault")
	write(t, root, "bo", "journal.jsonl", now, "nothing about animals")
	_ = s.Memory.WriteNotes("eve", "zebra notes")
	_ = s.Episodes.Put(episode.Episode{Agent: "eve", Key: "k", Goal: "zebra work"})
	if _, _, err := s.Lessons.Add(lessons.Lesson{Agent: "eve", Scope: lessons.ScopePrivate, Text: "zebra lesson", Confidence: 0.9}); err != nil {
		t.Fatal(err)
	}
	if got, _, err := s.Search("bo", Query{Text: "zebra", Limit: 10}); err != nil || len(got) != 0 {
		t.Fatalf("bo sees eve's memory: %v %v", got, err)
	}
	got, _, err := s.Search("eve", Query{Text: "zebra", Limit: 10})
	if err != nil || len(got) != 4 {
		t.Fatalf("eve recalls %d of 4 (%v): %v", len(got), err, got)
	}
	if _, _, err := s.Search("../eve", Query{Text: "zebra", Limit: 1}); err == nil {
		t.Error("a path as an agent id was accepted")
	}
}

func TestRecallNewestWordingWins(t *testing.T) {
	s, root := newStore(t)
	write(t, root, "bo", "journal.jsonl", now.AddDate(0, -5, 0), "deploy the api with make ship from the main branch")
	write(t, root, "bo", "journal.jsonl", now.AddDate(0, 0, -1), "Deploy the API with make ship from the main branch!")
	write(t, root, "bo", "journal.jsonl", now.AddDate(0, -4, 0), "the api listens on port 8080")
	write(t, root, "bo", "journal.jsonl", now.AddDate(0, 0, -2), "the api listens on port 9090")
	got, _, _ := s.Search("bo", Query{Text: "how do we deploy the api", Limit: 5})
	n := 0
	for _, it := range got {
		if strings.Contains(strings.ToLower(it.Text), "make ship") {
			n++
			if !strings.HasSuffix(it.Text, "!") {
				t.Errorf("kept the old wording: %v", it)
			}
		}
	}
	if n != 1 {
		t.Errorf("the same fact came back %d times: %v", n, got)
	}
	// A different number is a different fact: both, the newer first.
	got, _, _ = s.Search("bo", Query{Text: "which port does the api listen on", Limit: 5})
	if len(got) < 2 || !strings.Contains(got[0].Text, "9090") || !strings.Contains(got[1].Text, "8080") {
		t.Errorf("ports = %v", got)
	}
}

func TestRecallDegradesByName(t *testing.T) {
	s, root := newStore(t)
	if got, warns, err := s.Search("bo", Query{Text: "anything", Limit: 5}); err != nil || len(got)+len(warns) != 0 {
		t.Fatalf("empty memory: %v %v %v", got, warns, err)
	}
	write(t, root, "bo", "journal.jsonl", now, "zebra one")
	f, _ := os.OpenFile(filepath.Join(root, workspace.DirMemory, "agents", "bo", "journal.jsonl"), os.O_APPEND|os.O_WRONLY, 0o644)
	_, _ = f.WriteString("{broken\n")
	_ = f.Close()
	_ = s.Episodes.Put(episode.Episode{Agent: "bo", Key: "k", Goal: "x"})
	_ = os.WriteFile(s.Episodes.Files("bo")[0], []byte("{"), 0o644)
	got, warns, err := s.Search("bo", Query{Text: "zebra", Limit: 5})
	if err != nil || len(got) != 1 || len(warns) != 1 || !strings.Contains(warns[0], "past work unavailable") {
		t.Fatalf("got %v, warns %v, err %v", got, warns, err)
	}
	if got, _, _ := s.Search("bo", Query{Text: "completely unrelated giraffe", Limit: 5}); len(got) != 0 {
		t.Errorf("noise recalled: %v", got)
	}
}

func TestRecallReadsAgainOnlyAfterAChange(t *testing.T) {
	s, root := newStore(t)
	seedFacts(t, root)
	for i := 0; i < 3; i++ {
		_, _, _ = s.Search("bo", Query{Text: "stripe", Limit: 5})
	}
	if s.builds != 1 {
		t.Errorf("indexed %d times for an unchanged memory", s.builds)
	}
	if err := s.Memory.Append("bo", "lesson", "quokka habitat"); err != nil {
		t.Fatal(err)
	}
	if got, _, _ := s.Search("bo", Query{Text: "quokka", Limit: 5}); len(got) != 1 || s.builds != 2 {
		t.Errorf("after an append: %v (built %d times)", got, s.builds)
	}
}

func TestParagraphsKeepTheirHeading(t *testing.T) {
	got := paragraphs("intro line\nstill intro\n\n## Deploys\n- use make ship\n- never on Friday\n  or holidays\n\nlast")
	if fmt.Sprint(got) != "[{ intro line still intro} {Deploys use make ship} {Deploys never on Friday or holidays} {Deploys last}]" {
		t.Errorf("paragraphs = %v", got)
	}
}
