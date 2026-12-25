package lessons

import (
	"fmt"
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
		"@bo, remember that I prefer tabs":                          "I prefer tabs",
		"@bo @tess remember that I prefer tabs":                     "I prefer tabs",
		"/ask @bo: from now on use pnpm":                            "from now on use pnpm",
		"hey @bo, please remember that I prefer tabs":               "I prefer tabs",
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

// F-213: two facts that read alike stay two facts, a repeat stays one, and
// what a person said does not fade.
func TestWhatThePersonSaidIsKept(t *testing.T) {
	s := Open(t.TempDir())
	now := time.Now()
	s.SetClock(func() time.Time { return now })
	say := func(src, text string) Lesson {
		now = now.Add(time.Minute)
		l, _, err := s.Add(Lesson{Scope: ScopeUser, Text: text, Source: src, Confidence: 1})
		if err != nil {
			t.Fatal(err)
		}
		return l
	}
	staging := "the staging database for this project listens on port 5432"
	say(SourceHuman, staging)
	say(SourceHuman, "the production database for this project listens on port 5433")
	say(SourceHuman, staging)
	for range 2 {
		if ls, _ := s.List(""); len(ls) != 2 {
			t.Fatalf("%d lessons, want two: %+v", len(ls), ls)
		}
		if _, err := s.ConsolidateWith("", Policy{StaleDays: 30, ActiveMax: 1}); err != nil {
			t.Fatal(err)
		}
		now = now.AddDate(3, 0, 0)
	}
	ls, _ := s.List("")
	for _, l := range ls {
		if l.Status != StatusActive {
			t.Errorf("what the person said faded: %+v", l)
		}
	}
	// An agent repeating it in other words adds nothing and changes nothing.
	if got := say(SourceAgent, staging+" now"); got.Text != staging {
		t.Errorf("an agent reworded the person: %q", got.Text)
	}
}

// The newest things a person said reach every turn, whatever it is about,
// besides the learned lessons that match.
func TestStandingWordsReachUnrelatedWork(t *testing.T) {
	s := Open(t.TempDir())
	now := time.Now()
	s.SetClock(func() time.Time { return now })
	for i := range maxStanding + 3 {
		now = now.Add(time.Minute)
		if _, _, err := s.Add(Lesson{Scope: ScopeUser, Text: fmt.Sprintf("preference number %d about topic%d", i, i), Source: SourceHuman, Confidence: 1}); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := s.Add(Lesson{Agent: "bo", Text: "run the invoice tests with -race", Source: SourceReflection, Confidence: 0.7}); err != nil {
		t.Fatal(err)
	}
	got, err := s.Retrieve("bo", "fix the invoice tests", 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != maxStanding+1 || !strings.Contains(got[0].Text, fmt.Sprint("number ", maxStanding+2)) || got[len(got)-1].Agent != "bo" {
		t.Errorf("got %d: %+v", len(got), got)
	}
	// An older one still comes back when the work is about it.
	got, _ = s.Retrieve("bo", "what about topic0", 1)
	if last := got[len(got)-1]; !strings.Contains(last.Text, "number 0 ") {
		t.Errorf("the matching old preference is lost: %+v", last)
	}
}
