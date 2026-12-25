package profile

import (
	"fmt"
	"slices"
	"sort"
	"time"

	"github.com/drjzlyan/dhi/internal/agentkit/clirun"
	"github.com/drjzlyan/dhi/internal/tasks"
)

// Track is an agent's record as DHI wrote it down (F-212): the cards it
// ran on, whoever they are assigned to now. Counts only: a rate would
// claim more than the runs show.
type Track struct {
	Cards, Done int
	Recent      []tasks.Task // finished, latest first, at most 3
	// The latest run the agent itself failed; zero when none did. A signed
	// out CLI, a rate limit or your own stop is not its doing.
	Stumble     tasks.Run
	StumbleCard string
}

// TrackOf reads id's record from the cards.
func TrackOf(cards []tasks.Task, id string) Track {
	var t Track
	last := map[string]time.Time{}
	for _, c := range cards {
		mine := false
		for _, r := range c.Runs {
			if r.Agent != id {
				continue
			}
			mine = true
			if r.Finished.After(last[c.Slug]) {
				last[c.Slug] = r.Finished
			}
			if ownFailure(r) && r.Finished.After(t.Stumble.Finished) {
				t.Stumble, t.StumbleCard = r, c.Title
			}
		}
		if !mine {
			continue
		}
		t.Cards++
		if c.Status == tasks.Done {
			t.Done++
			t.Recent = append(t.Recent, c)
		}
	}
	sort.SliceStable(t.Recent, func(i, j int) bool { return last[t.Recent[i].Slug].After(last[t.Recent[j].Slug]) })
	t.Recent = slices.Clip(t.Recent[:min(len(t.Recent), 3)])
	return t
}

func ownFailure(r tasks.Run) bool {
	if r.Status == tasks.RunOK || r.StopReason != "" {
		return false
	}
	f := clirun.Classify(r.Status == tasks.RunTimeout, r.Error)
	return f == clirun.FailCrash || f == clirun.FailNoFinal
}

// Line is the record in a few words; "" before the first card.
func (t Track) Line() string {
	if t.Cards == 0 {
		return ""
	}
	return fmt.Sprintf("%s worked on, %d done", plural(t.Cards, "card"), t.Done)
}
