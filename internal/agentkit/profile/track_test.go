package profile

import (
	"testing"
	"time"

	"github.com/drjzlyan/dhi/internal/tasks"
)

// The record follows who ran, not who the card is assigned to now.
func TestTrackOf(t *testing.T) {
	at := func(d int) time.Time { return time.Date(2026, 12, d, 9, 0, 0, 0, time.UTC) }
	run := func(who string, d int, st tasks.RunStatus) tasks.Run {
		return tasks.Run{Agent: who, Finished: at(d), Status: st, Error: "exit 2"}
	}
	notMine := func(d int, why string) tasks.Run {
		return tasks.Run{Agent: "ada", Finished: at(d), Status: tasks.RunError, Error: why}
	}
	cards := []tasks.Task{
		{Slug: "a", Title: "A", Status: tasks.Done, Assignee: "bo", Runs: []tasks.Run{run("ada", 1, tasks.RunError), run("ada", 2, tasks.RunOK), run("bo", 9, tasks.RunOK)}},
		{Slug: "b", Title: "B", Status: tasks.Done, Runs: []tasks.Run{run("ada", 5, tasks.RunOK)}},
		{Slug: "c", Title: "C", Status: tasks.Active, Runs: []tasks.Run{run("ada", 4, tasks.RunError),
			run("ada", 6, tasks.RunTimeout), notMine(7, "Not logged in · Please run /login"), notMine(8, "429 rate limit"), notMine(8, "context canceled")}},
		{Slug: "d", Title: "D", Status: tasks.Done, Assignee: "ada"},
	}
	got := TrackOf(cards, "ada")
	if got.Line() != "3 cards worked on, 2 done" || len(got.Recent) != 2 || got.Recent[0].Slug != "b" ||
		got.StumbleCard != "C" || !got.Stumble.Finished.Equal(at(4)) {
		t.Fatalf("track %+v", got)
	}
	if l := TrackOf(cards, "zed").Line(); l != "" {
		t.Fatalf("a newcomer has a record: %q", l)
	}
}
