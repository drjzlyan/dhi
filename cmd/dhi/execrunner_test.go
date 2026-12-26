package main

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/drjzlyan/dhi/internal/sandbox"
)

func TestExecRunnerGrowsByGrants(t *testing.T) {
	sb, err := sandbox.NewSeatbelt("/usr/bin/sandbox-exec", []string{"/w"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	r := execRunner{timeout: time.Minute, sandbox: sb}
	g := r.WithGrants([]string{"/granted/out"}, []string{"/opt/tool"}).(execRunner)
	p := g.sandbox.(*sandbox.Seatbelt).Profile()
	for _, want := range []string{`(subpath "/granted/out")`, `(subpath "/opt/tool")`} {
		if !strings.Contains(p, want) {
			t.Errorf("profile lacks %s", want)
		}
	}
	if strings.Contains(r.sandbox.(*sandbox.Seatbelt).Profile(), "/granted/out") {
		t.Fatal("the shared runner must not change")
	}
}

// A passing test command that leaves a daemon running (Gradle does) passed.
func TestExecRunnerIgnoresWhatACommandLeavesRunning(t *testing.T) {
	r := execRunner{timeout: time.Minute, sandbox: openNetwork{}}
	if out, err := r.RunEnv(context.Background(), t.TempDir(), []string{"/bin/sh", "-c", "sleep 3 & echo ok"}, true, nil); err != nil || out != "ok\n" {
		t.Fatalf("%q %v", out, err)
	}
	if _, err := r.RunEnv(context.Background(), t.TempDir(), []string{"/bin/sh", "-c", "sleep 3 & exit 2"}, true, nil); err == nil {
		t.Fatal("a failure was lost")
	}
}

type openNetwork struct{ sandbox.Sandbox }

func (openNetwork) Name() string                                        { return "test" }
func (openNetwork) WrapNetwork(argv []string, _ bool) ([]string, error) { return argv, nil }
