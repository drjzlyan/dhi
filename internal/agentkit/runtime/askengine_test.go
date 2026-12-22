package runtime

import (
	"context"
	"strings"
	"testing"
)

func TestAskEngineNeedsNoRoster(t *testing.T) {
	h := newCLIHarness(t, cliSuccessStub, "schema = 7\nname = \"Scout\"\nengine = \"cli:claude\"\nmodel = \"sonnet\"\n")
	got, err := AskEngine(context.Background(), h.rt.cfg, "cli:claude", "hello")
	if err != nil || got != "Summary: build is green." {
		t.Fatalf("AskEngine = %q, %v", got, err)
	}
	if n := len(h.b.History("dm:dhi", 0)); n != 0 {
		t.Errorf("a one-shot call posted %d messages", n)
	}
	if _, err := AskEngine(context.Background(), h.rt.cfg, "cli:nope", "hello"); err == nil || !strings.Contains(err.Error(), "nope") {
		t.Errorf("unknown engine: %v", err)
	}
}
