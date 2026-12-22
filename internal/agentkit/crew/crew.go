// Package crew names why the workspace's agents cannot start (F-185), so
// every surface gives the same reason and the same way out.
package crew

import (
	"errors"
	"strings"

	"github.com/drjzlyan/dhi/internal/agentkit/runtime"
)

// Problem is why no agent can answer; the zero value means none.
type Problem struct {
	Why string // plain reason: "atlas has no coding agent chosen"
	Fix string // setup step that fixes it ("cli"); "" = Settings → AGENTS
}

// Diagnose turns the runtime's refusal into a Problem.
func Diagnose(err error) Problem {
	if err == nil {
		return Problem{}
	}
	var ne *runtime.NoEngineError
	if errors.As(err, &ne) {
		return Problem{Why: "no coding agent is chosen for " + ne.Agent, Fix: "cli"}
	}
	return Problem{Why: strings.TrimPrefix(err.Error(), "runtime: ")}
}

// Any reports whether there is a problem.
func (p Problem) Any() bool { return p.Why != "" }

// Line is the one-line message, ending with what to do.
func (p Problem) Line() string {
	if !p.Any() {
		return ""
	}
	return "your agents can't start: " + p.Why + " — " + p.Action()
}

// Action says where the fix is.
func (p Problem) Action() string {
	if p.Fix == "cli" {
		return "ctrl+p → Set up: Coding agent"
	}
	return "Settings → AGENTS"
}
