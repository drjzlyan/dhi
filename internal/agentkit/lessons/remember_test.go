package lessons

import (
	"strings"
	"testing"
	"time"
)

func TestRemember(t *testing.T) {
	for in, want := range map[string]string{
		"remember that I prefer tabs":                               "I prefer tabs",
		"Please remember: staging is db2.example.com on port 5433.": "staging is db2.example.com on port 5433",
		"Fix the login bug. From now on, use pnpm here. Thanks!":    "From now on, use pnpm here",
		"also, going forward never deploy on Fridays":               "going forward never deploy on Fridays",
		"make a note that v2.1 is the oldest we support":            "v2.1 is the oldest we support",
		"In future, squash the commits.":                            "In future, squash the commits",
		"in the future we might rewrite this":                       "",
		"note that the test is flaky":                               "",
		"do you remember that bug?":                                 "",
		"remember that bug we had?":                                 "",
		"remember to run the tests":                                 "",
		"remember when it broke":                                    "",
		"I remember that it worked":                                 "",
		"remember that":                                             "",
		"in future.go the loop is wrong":                            "",
		"```\nremember that x is y\n```":                            "",
		"> remember that x is y":                                    "",
		"remember that " + strings.Repeat("long ", 200):             "",
	} {
		if got := strings.Join(Remember(in), "|"); got != want {
			t.Errorf("Remember(%q) = %q, want %q", in, got, want)
		}
	}
}

// A person's newest words replace the older ones; an agent's do not.
func TestWhatThePersonSaidLastStands(t *testing.T) {
	s := Open(t.TempDir())
	say := func(src, text string) Lesson {
		l, _, err := s.Add(Lesson{Scope: ScopeUser, Text: text, Source: src, Confidence: 0.9})
		if err != nil {
			t.Fatal(err)
		}
		return l
	}
	say(SourceHuman, "the staging database for this project listens on port 5432")
	if got := say(SourceHuman, "the staging database for this project listens on port 5433"); !strings.HasSuffix(got.Text, "5433") {
		t.Fatalf("kept the old wording: %q", got.Text)
	}
	if got := say(SourceAgent, "the staging database for this project listens on port 5434"); !strings.HasSuffix(got.Text, "5433") {
		t.Fatalf("an agent overwrote the person: %q", got.Text)
	}
	if ls, _ := s.List(""); len(ls) != 1 {
		t.Fatalf("%d lessons, want one", len(ls))
	}
	now := time.Now().AddDate(3, 0, 0)
	s.SetClock(func() time.Time { return now })
	if _, err := s.ConsolidateWith("", Policy{StaleDays: 30, ActiveMax: 5}); err != nil {
		t.Fatal(err)
	}
	if ls, _ := s.List(""); ls[0].Status != StatusActive {
		t.Fatal("what the person said faded")
	}
}
