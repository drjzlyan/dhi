//go:build darwin

package runtime

import (
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/drjzlyan/dhi/internal/agentkit/bus"
)

// startDetached leaves a process behind whose shell has exited. It is a
// built binary: macOS hides the environment of its own programs.
func startDetached(t *testing.T, mark string, args ...string) {
	t.Helper()
	bin := t.TempDir() + "/devserver"
	src := t.TempDir() + "/main.go"
	if err := os.WriteFile(src, []byte("package main\nimport \"time\"\nfunc main() { time.Sleep(time.Minute) }\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("go", "build", "-o", bin, src).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	cmd := exec.Command("bash", "-c", "set -m; "+bin+" "+strings.Join(args, " ")+" >/dev/null 2>&1 &")
	cmd.Env = append(cmd.Environ(), mark)
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { stopLeftovers(leftovers(mark)) })
}

func TestLeftoversFindsAndStopsADetachedProcess(t *testing.T) {
	mark := runMark("run-a")
	startDetached(t, mark)
	ls := leftovers(mark)
	if len(ls) != 1 || ls[0].name != "devserver" {
		t.Fatalf("found %+v", ls)
	}
	if other := leftovers(runMark("run-a")); len(other) != 0 {
		t.Fatalf("another run's process was claimed: %+v", other)
	}
	stopLeftovers(ls)
	for i := 0; i < 100; i++ {
		if len(leftovers(mark)) == 0 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("still running")
}

// The CLI ended by itself: a server it left may be wanted, so the thread
// says what runs and how to stop it.
func TestLeftoversAreNamedInTheThread(t *testing.T) {
	h := episodeHarness(t)
	trig := mustPost(t, h, bus.Message{Channel: "#general", Author: bus.Human, Text: "@scout hi"})
	defer func(d time.Duration) { leftoverSettle = d }(leftoverSettle)
	leftoverSettle = 10 * time.Millisecond
	mark := runMark("run-b")
	startDetached(t, mark)
	h.rt.reportLeftovers(trig, "scout", mark, "", false)
	h.rt.WaitBackground()
	var said string
	for _, m := range h.bus.All("#general") {
		if strings.Contains(m.Text, "still running") {
			said = m.Text
		}
	}
	if !strings.Contains(said, "devserver") || !strings.Contains(said, "kill ") {
		t.Fatalf("notice = %q", said)
	}
	h.rt.reportLeftovers(trig, "scout", mark, "", true)
	h.rt.WaitBackground()
	time.Sleep(100 * time.Millisecond)
	if ls := leftovers(mark); len(ls) != 0 {
		t.Fatalf("a quiet run left %+v", ls)
	}
}

// F-202: a CLI's own helper is stopped, not reported; what the agent
// started next to it still is.
func TestTheCLIsOwnHelperIsStopped(t *testing.T) {
	h := episodeHarness(t)
	trig := mustPost(t, h, bus.Message{Channel: "#general", Author: bus.Human, Text: "@scout hi"})
	defer func(d time.Duration) { leftoverSettle = d }(leftoverSettle)
	leftoverSettle = 300 * time.Millisecond
	mark := runMark("run-c")
	startDetached(t, mark)
	startDetached(t, mark, "worker-server")
	if n := len(leftovers(mark)); n != 2 {
		t.Fatalf("%d processes started, want 2", n)
	}
	h.rt.reportLeftovers(trig, "scout", mark, "worker-server", false)
	h.rt.WaitBackground()
	if ls := leftovers(mark); len(ls) != 1 || slices.Contains(ls[0].args, "worker-server") {
		t.Fatalf("left = %+v", ls)
	}
}
