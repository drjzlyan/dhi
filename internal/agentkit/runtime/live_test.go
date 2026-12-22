package runtime

import (
	"context"
	"testing"
	"time"

	"github.com/drjzlyan/dhi/internal/agentkit/bus"
	"github.com/drjzlyan/dhi/internal/agentkit/live"
	"github.com/drjzlyan/dhi/internal/agentkit/manifest"
	"github.com/drjzlyan/dhi/internal/sandbox"
)

const liveStub = `#!/bin/sh
echo '{"type":"system","subtype":"init"}'
echo '{"type":"assistant","message":{"id":"m1","usage":{"input_tokens":100,"output_tokens":20},"content":[{"type":"tool_use","name":"Read","input":{"file_path":"api/login.go"}}]}}'
exec sleep 30
`

// liveHarness is the CLI harness with a second agent, ana.
func liveHarness(t *testing.T, stub string) *cliHarness {
	t.Helper()
	const doc = `schema = 7
name = "Scout"
engine = "cli:claude"
model = "sonnet"
`
	h := newCLIHarness(t, stub, doc)
	var ms []*manifest.Agent
	for _, id := range []string{"scout", "ana"} {
		m, err := manifest.Parse(id, []byte(`schema = 7
name = "`+id+`"
engine = "cli:claude"
model = "sonnet"
`))
		if err != nil {
			t.Fatal(err)
		}
		ms = append(ms, m)
	}
	cfg := h.rt.cfg
	cfg.Sandbox = sandbox.Noop{} // the recording fake is not safe for two agents at once
	rt, err := New(cfg, ms)
	if err != nil {
		t.Fatal(err)
	}
	h.rt = rt
	return h
}

func waitLive(t *testing.T, rt *Runtime, what string, ok func([]live.Turn) bool) []live.Turn {
	t.Helper()
	deadline := time.Now().Add(asyncTimeout)
	for time.Now().Before(deadline) {
		if ts := rt.Live(); ok(ts) {
			return ts
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s: %+v", what, rt.Live())
	return nil
}

func TestStopTurnLeavesTheOtherAgentOnTheThreadRunning(t *testing.T) {
	h := liveHarness(t, liveStub)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := map[string]chan struct{}{}
	for _, id := range []string{"scout", "ana"} {
		ch := make(chan struct{})
		done[id] = ch
		go func() { defer close(ch); _ = h.rt.Turn(ctx, id, h.trigger()) }()
	}
	ts := waitLive(t, h.rt, "two turns with a step", func(ts []live.Turn) bool {
		return len(ts) == 2 && ts[0].Steps == 1 && ts[1].Steps == 1
	})
	for _, x := range ts {
		if x.Task != "fix-login" || x.Channel != "#foo" || x.Thread != 5 || x.Phase != live.PhaseWorking || !x.Stoppable {
			t.Errorf("turn = %+v", x)
		}
		if x.Step == "" || x.Pulse[live.PulseBuckets-1] == 0 {
			t.Errorf("no step or pulse recorded: %+v", x)
		}
	}
	victim, other := ts[0], ts[1]
	if !h.rt.StopTurn(victim.ID) {
		t.Fatal("StopTurn refused a running turn")
	}
	<-done[victim.Agent]
	left := h.rt.Live()
	if len(left) != 1 || left[0].ID != other.ID || left[0].Phase != live.PhaseWorking {
		t.Fatalf("after stopping %s: %+v", victim.Agent, left)
	}
	if h.rt.StopTurn(victim.ID) {
		t.Error("a finished turn was reported as stopped")
	}
	cancel()
	<-done[other.Agent]
	if n := len(h.rt.Live()); n != 0 {
		t.Errorf("%d turns left after both ended", n)
	}
}

func TestQueuedTurnIsListedAndNotStoppable(t *testing.T) {
	h := liveHarness(t, liveStub)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	first := make(chan struct{})
	go func() { defer close(first); _ = h.rt.Turn(ctx, "scout", h.trigger()) }()
	waitLive(t, h.rt, "the first turn", func(ts []live.Turn) bool { return len(ts) == 1 && ts[0].Phase == live.PhaseWorking })
	second := make(chan struct{})
	go func() {
		defer close(second)
		_ = h.rt.Turn(ctx, "scout", bus.Message{ID: 9, Channel: "dm:scout", Author: "you", Text: "@scout  and\nthen this"})
	}()
	ts := waitLive(t, h.rt, "a queued turn", func(ts []live.Turn) bool { return len(ts) == 2 })
	q := ts[1]
	if q.Phase != live.PhaseQueued || q.Stoppable || q.Ask != "and then this" || q.Thread != 9 {
		t.Errorf("queued = %+v", q)
	}
	if h.rt.StopTurn(q.ID) {
		t.Error("a queued turn has no process to stop")
	}
	cancel()
	<-first
	<-second
}

func TestLiveCostSettlesOnTheCLIsOwnFigure(t *testing.T) {
	r := &Runtime{}
	lt := r.liveQueue("ana", bus.Message{Channel: "#a"})
	ctx, done := r.liveStart(context.Background(), lt, live.PhaseWorking)
	defer done()
	r.liveSettle(ctx, 1000, 0.10)
	r.liveSettle(ctx, 500, 0.05) // a retry adds to the turn
	got := r.Live()[0]
	if got.Tokens != 1500 || got.CostUSD < 0.149 || got.CostUSD > 0.151 {
		t.Errorf("tokens %d cost %v", got.Tokens, got.CostUSD)
	}
	r.livePhase(lt, live.PhaseLearning)
	if r.StopTurn(lt.ID) {
		t.Error("a turn that has replied was stopped")
	}
}

func TestLiveOnANilRuntime(t *testing.T) {
	var r *Runtime
	if r.Live() != nil || r.StopTurn(1) {
		t.Error("nil runtime reported a turn")
	}
}
