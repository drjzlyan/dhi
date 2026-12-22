// Package live describes agent turns while they run (F-189): the runtime
// fills it, the Workspace's CREW section shows it. Nothing is stored.
package live

import "time"

// Phase is what an agent's turn is doing right now (F-189).
type Phase string

const (
	PhaseQueued     Phase = "queued"     // waiting for the agent's current turn
	PhaseWorking    Phase = "working"    // its CLI is running
	PhasePlanning   Phase = "planning"   // a read-only turn (/plan, /review, /ask)
	PhaseCompacting Phase = "compacting" // summarising the conversation
	PhaseLearning   Phase = "learning"   // the reply is posted; it is recording lessons
)

// PulseBuckets is how many PulseSpan-wide activity buckets a Turn has.
const (
	PulseBuckets = 8
	PulseSpan    = 15 * time.Second
)

// TrailLen caps a turn's Trail.
const TrailLen = 12

// Step is one thing a turn reported.
type Step struct {
	At   time.Time
	Text string
}

// Turn is one agent turn in flight.
type Turn struct {
	ID      int64
	Agent   string
	Channel string
	Thread  int64  // thread root (the trigger's own id at the top level)
	Trigger int64  // message that started it
	Task    string // bound card ("" = chat)
	Ask     string // the request, one line
	Phase   Phase
	Since   time.Time // when it started, or was queued
	Step    string    // the last thing the CLI reported
	StepAt  time.Time
	Steps   int    // tool calls so far
	Trail   []Step // the last TrailLen things it reported, oldest first
	// CostUSD and Tokens are what the CLI streamed for this turn so far.
	// Zero when the CLI only reports at the end.
	CostUSD float64
	Tokens  int
	Pulse   [PulseBuckets]float64 // events per bucket, oldest first
	// Stoppable is false once stopping would do nothing: queued turns have
	// no process yet and a learning one has already replied.
	Stoppable bool
}

// Watcher is the live view of the crew, injected into the surfaces.
type Watcher interface {
	Live() []Turn
	StopTurn(id int64) bool
}
