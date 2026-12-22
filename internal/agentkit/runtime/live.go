package runtime

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/drjzlyan/dhi/internal/agentkit/budget"
	"github.com/drjzlyan/dhi/internal/agentkit/bus"
	"github.com/drjzlyan/dhi/internal/agentkit/clirun"
	"github.com/drjzlyan/dhi/internal/agentkit/live"
)

// F-189: one record per turn in flight, in memory only. The record rides
// the turn's context, so every spawn the turn makes (retries, verify
// rounds, reflection) reports into it without threading it through.

// liveTurn is the mutable record behind a live.Turn (guarded by workMu).
type liveTurn struct {
	live.Turn
	cancel  context.CancelFunc
	beats   []time.Time // recent event times, for the pulse
	settled float64     // cost of this turn's finished spawns
	spent   int
	meter   budget.Meter // the running spawn's streamed usage
}

type liveKey struct{}

func liveFrom(ctx context.Context) *liveTurn {
	lt, _ := ctx.Value(liveKey{}).(*liveTurn)
	return lt
}

// liveQueue records a turn that waits for its agent. The caller must
// liveEnd it on every path out.
func (r *Runtime) liveQueue(agentID string, trigger bus.Message) *liveTurn {
	task, _ := r.boundTask(trigger)
	lt := &liveTurn{Turn: live.Turn{
		Agent: agentID, Channel: trigger.Channel, Thread: bus.ThreadOf(trigger), Trigger: trigger.ID,
		Task: task.Slug, Ask: truncateRunes(strings.Join(strings.Fields(stripMention(trigger.Text, agentID)), " "), 200),
		Phase: live.PhaseQueued, Since: time.Now(),
	}}
	r.workMu.Lock()
	if r.live == nil {
		r.live = map[int64]*liveTurn{}
	}
	r.nextLive++
	lt.ID = r.nextLive
	r.live[lt.ID] = lt
	r.workMu.Unlock()
	return lt
}

func (r *Runtime) liveEnd(lt *liveTurn) {
	r.workMu.Lock()
	delete(r.live, lt.ID)
	r.workMu.Unlock()
}

// liveStart marks the turn running and returns a context that carries it
// and that StopTurn cancels. release frees the context.
func (r *Runtime) liveStart(ctx context.Context, lt *liveTurn, phase live.Phase) (context.Context, func()) {
	ctx, cancel := context.WithCancel(context.WithValue(ctx, liveKey{}, lt))
	r.workMu.Lock()
	lt.Phase, lt.Since, lt.cancel, lt.Stoppable = phase, time.Now(), cancel, true
	r.workMu.Unlock()
	return ctx, cancel
}

// livePhase moves a running turn on; a turn past its reply cannot be stopped.
func (r *Runtime) livePhase(lt *liveTurn, phase live.Phase) {
	r.workMu.Lock()
	lt.Phase, lt.Step = phase, ""
	lt.Stoppable = phase != live.PhaseLearning
	r.workMu.Unlock()
}

// liveEvent folds one CLI event into the turn's record.
func (r *Runtime) liveEvent(ctx context.Context, ev clirun.StreamEvent) {
	lt := liveFrom(ctx)
	if lt == nil {
		return
	}
	now := time.Now()
	step := ""
	if ev.Kind == clirun.EventProgress || ev.Kind == clirun.EventCommand || ev.Kind == clirun.EventError {
		step = truncateRunes(strings.Join(strings.Fields(ev.Detail), " "), 200)
		if r.cfg.Redact != nil {
			step = r.cfg.Redact(step)
		}
	}
	r.workMu.Lock()
	defer r.workMu.Unlock()
	keep := lt.beats[:0]
	for _, b := range lt.beats {
		if now.Sub(b) < live.PulseBuckets*live.PulseSpan {
			keep = append(keep, b)
		}
	}
	lt.beats = append(keep, now)
	if step != "" {
		lt.Step, lt.StepAt = step, now
		lt.Trail = append(lt.Trail, live.Step{At: now, Text: step})
		if n := len(lt.Trail) - live.TrailLen; n > 0 {
			lt.Trail = lt.Trail[n:]
		}
	}
	switch ev.Kind {
	case clirun.EventCommand:
		lt.Steps++
	case clirun.EventUsage:
		if ev.Spend.Tokens > 0 || ev.Spend.CostUSD > 0 {
			lt.meter.Add(ev.UsageID, ev.Spend.Tokens, ev.Spend.CostUSD)
			tok, usd := lt.meter.Total()
			lt.Tokens, lt.CostUSD = lt.spent+tok, lt.settled+usd
		}
	}
}

// liveSettle closes one spawn's cost: the CLI's own final figure replaces
// what it streamed, and the next spawn adds to it.
func (r *Runtime) liveSettle(ctx context.Context, tokens int, usd float64) {
	lt := liveFrom(ctx)
	if lt == nil {
		return
	}
	r.workMu.Lock()
	defer r.workMu.Unlock()
	tok, streamed := lt.meter.Total()
	lt.spent += max(tokens, tok)
	lt.settled += max(usd, streamed)
	lt.meter = budget.Meter{}
	lt.Tokens, lt.CostUSD = lt.spent, lt.settled
}

// Live snapshots every turn in flight, oldest first.
func (r *Runtime) Live() []live.Turn {
	if r == nil {
		return nil
	}
	now := time.Now()
	r.workMu.Lock()
	defer r.workMu.Unlock()
	out := make([]live.Turn, 0, len(r.live))
	for _, lt := range r.live {
		t := lt.Turn
		t.Trail = append([]live.Step(nil), lt.Trail...)
		for _, b := range lt.beats {
			if i := int(now.Sub(b) / live.PulseSpan); i >= 0 && i < live.PulseBuckets {
				t.Pulse[live.PulseBuckets-1-i]++
			}
		}
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// StopTurn stops exactly one turn, leaving others on its thread running.
// It reports false for a turn that ended, waits, or has already replied.
func (r *Runtime) StopTurn(id int64) bool {
	if r == nil {
		return false
	}
	r.workMu.Lock()
	lt, ok := r.live[id]
	if !ok || !lt.Stoppable || lt.cancel == nil {
		r.workMu.Unlock()
		return false
	}
	lt.Stoppable = false
	cancel := lt.cancel
	r.workMu.Unlock()
	cancel()
	return true
}
