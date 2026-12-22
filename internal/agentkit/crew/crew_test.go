package crew

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/drjzlyan/dhi/internal/agentkit/runtime"
)

func TestDiagnose(t *testing.T) {
	if Diagnose(nil).Any() || Diagnose(nil).Line() != "" {
		t.Fatal("no error must be no problem")
	}
	p := Diagnose(fmt.Errorf("runtime: atlas: %w", &runtime.NoEngineError{Agent: "atlas"}))
	if p.Fix != "cli" || !strings.Contains(p.Line(), "atlas") || !strings.Contains(p.Line(), "Coding agent") {
		t.Fatalf("missing engine: %+v %q", p, p.Line())
	}
	p = Diagnose(errors.New("runtime: sage: codex not found"))
	if p.Fix != "" || p.Why != "sage: codex not found" || !strings.Contains(p.Line(), "Settings → AGENTS") {
		t.Fatalf("other error: %+v %q", p, p.Line())
	}
}
