package tasks

import (
	"testing"
	"time"
)

func TestRecordRunAppendsAndPersists(t *testing.T) {
	s, ws := setupStore(t)
	if err := s.Create("fix-login", "Fix login race", "alice", "frontend"); err != nil {
		t.Fatalf("Create: %v", err)
	}
	now := time.Now().UTC()
	r := Run{
		ID: "run-1", Agent: "alice",
		Runtime: "cli:claude", Model: "opus",
		Started: now.Add(-5 * time.Minute), Finished: now,
		Status: RunOK, Exit: 0,
		Summary:  "Fixed the race via a mutex.",
		TokensIn: 100, TokensOut: 40, CostUSD: 0.01, HasCost: true,
	}
	if err := s.RecordRun("fix-login", r); err != nil {
		t.Fatalf("RecordRun: %v", err)
	}
	task, _ := s.Get("fix-login")
	if len(task.Runs) != 1 {
		t.Fatalf("Runs = %d, want 1", len(task.Runs))
	}
	if task.Runs[0].ID != "run-1" || task.Runs[0].Summary != "Fixed the race via a mutex." {
		t.Errorf("Run[0] = %+v", task.Runs[0])
	}
	if task.Runs[0].Runtime != "cli:claude" || task.Runs[0].HasCost != true {
		t.Errorf("Run[0] schema = %+v (cli: prefix + cost marker lost?)", task.Runs[0])
	}

	// second run appends; the card reloads with both (history contract)
	if err := s.RecordRun("fix-login", Run{
		ID: "run-2", Agent: "alice",
		Started: now.Add(-1 * time.Minute), Finished: now,
		Status: RunError, Error: "network", TokensIn: -1, TokensOut: -1,
	}); err != nil {
		t.Fatalf("RecordRun (2): %v", err)
	}
	reloaded, err := Open(ws)
	if err != nil {
		t.Fatal(err)
	}
	task, _ = reloaded.Get("fix-login")
	if len(task.Runs) != 2 || task.Runs[1].Status != RunError || task.Runs[1].TokensIn != -1 {
		t.Errorf("reloaded Runs = %+v", task.Runs)
	}
}

func TestRecordRunValidation(t *testing.T) {
	s, _ := setupStore(t)
	if err := s.Create("k", "K", "alice", ""); err != nil {
		t.Fatalf("Create: %v", err)
	}
	now := time.Now().UTC()
	base := Run{ID: "r", Agent: "alice", Started: now, Finished: now, Status: RunOK}
	for name, mut := range map[string]func(*Run){
		"missing id":       func(r *Run) { r.ID = "" },
		"missing agent":    func(r *Run) { r.Agent = "" },
		"missing started":  func(r *Run) { r.Started = time.Time{} },
		"missing finished": func(r *Run) { r.Finished = time.Time{} },
		"bad status":       func(r *Run) { r.Status = "maybe" },
		"bad tokens":       func(r *Run) { r.TokensIn = -2 },
	} {
		r := base
		mut(&r)
		if err := s.RecordRun("k", r); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
}

func TestFindByThread(t *testing.T) {
	s, _ := setupStore(t)
	if err := s.Create("a", "A", "alice", ""); err != nil {
		t.Fatal(err)
	}
	if err := s.BindThread("a", "#alice", 7); err != nil {
		t.Fatal(err)
	}
	if err := s.Create("b", "B", "bob", ""); err != nil {
		t.Fatal(err)
	}

	task, ok := s.FindByThread("#alice", 7)
	if !ok || task.Slug != "a" {
		t.Errorf("FindByThread = %+v ok=%v, want a", task, ok)
	}
	if _, ok := s.FindByThread("#alice", 8); ok {
		t.Error("wrong thread matched")
	}
	if _, ok := s.FindByThread("", 7); ok {
		t.Error("empty channel matched")
	}
}

// F-198: a second conversation on a card must not take it from the first.
func TestJoinThreadKeepsTheOthers(t *testing.T) {
	s, ws := setupStore(t)
	if err := s.Create("a", "A", "alice", ""); err != nil {
		t.Fatal(err)
	}
	for _, r := range []ThreadRef{{"#api", 8}, {"#general", 18}, {"#api", 8}} {
		if err := s.JoinThread("a", r.Channel, r.ID); err != nil {
			t.Fatal(err)
		}
	}
	s2, err := Open(ws)
	if err != nil {
		t.Fatal(err)
	}
	for name, st := range map[string]*Store{"live": s, "reopened": s2} {
		for _, r := range []ThreadRef{{"#api", 8}, {"#general", 18}} {
			if tk, ok := st.FindByThread(r.Channel, r.ID); !ok || tk.Slug != "a" {
				t.Errorf("%s: %v lost its card", name, r)
			}
		}
		if tk, _ := st.Get("a"); len(tk.Threads()) != 2 || tk.ThreadChannel != "#api" {
			t.Errorf("%s: threads = %v", name, tk.Threads())
		}
	}
	// Saving the thread form unchanged drops nothing.
	if err := s.BindThread("a", "#api", 8); err != nil {
		t.Fatal(err)
	}
	if tk, _ := s.Get("a"); len(tk.Threads()) != 2 {
		t.Errorf("an unchanged thread dropped the others: %v", tk.Threads())
	}
	// A hand-off moves the card: the old conversations let go.
	if err := s.BindThread("a", "dm:bob", 3); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.FindByThread("#general", 18); ok {
		t.Error("a handed-off card kept its old thread")
	}
}
