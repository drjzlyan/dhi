//go:build unix

package runtime

import (
	"context"
	"errors"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/drjzlyan/dhi/internal/agentkit/bus"
)

// F-198: stopping a CLI stops the server it left in another process group.
func TestKillTreeReachesOtherProcessGroups(t *testing.T) {
	// set -m gives the background job its own group, as CLIs do.
	cmd := exec.Command("bash", "-c", "set -m; sleep 60 & echo $!; wait")
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Skip("bash not available")
	}
	buf := make([]byte, 32)
	n, _ := out.Read(buf)
	pid, err := strconv.Atoi(strings.TrimSpace(string(buf[:n])))
	if err != nil {
		t.Fatal(err)
	}
	if err := killTree(cmd.Process); err != nil {
		t.Fatal(err)
	}
	_ = cmd.Wait()
	for i := 0; i < 100; i++ {
		if errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	_ = syscall.Kill(pid, syscall.SIGKILL)
	t.Fatal("the background command outlived its CLI")
}

// F-198: the stop key reaches a turn queued behind a busy agent. It used to
// say "nothing is running here" beside "1 queued ^x stop".
func TestStopReachesAQueuedTurn(t *testing.T) {
	h := episodeHarness(t)
	trig := mustPost(t, h, bus.Message{Channel: "#general", Author: bus.Human, Text: "@scout hi"})
	e := h.rt.agents["scout"]
	e.turnMu.Lock() // scout is busy in another channel
	done := make(chan error, 1)
	go func() { done <- h.rt.Turn(context.Background(), "scout", trig) }()
	for i := 0; ; i++ {
		if _, q := h.rt.Busy("#general"); q == 1 {
			break
		}
		if i > 500 {
			t.Fatal("the turn never queued")
		}
		time.Sleep(5 * time.Millisecond)
	}
	if n := h.rt.CancelChannel("#general"); n != 1 {
		t.Fatalf("stopped %d turns, want 1", n)
	}
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("err = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the queued turn did not stop")
	}
	if r, q := h.rt.Busy("#general"); r != 0 || q != 0 {
		t.Fatalf("still busy: %d running, %d queued", r, q)
	}
	e.turnMu.Unlock()
}

func TestStripMentionIgnoresCase(t *testing.T) {
	if got := stripMention("@Forge fix it", "forge"); got != "fix it" {
		t.Fatalf("got %q", got)
	}
}

// An @word that is no agent's name and not lowercase (an annotation, a
// file) does not take the post away from the default agent.
func TestTargetsWithMentionLookalikes(t *testing.T) {
	h := episodeHarness(t)
	for text, want := range map[string]int{
		"hello": 1, "why does @Override fail?": 1, "see @README.md": 1, "@Scout hi": 1, "@nobody hi": 0,
	} {
		if got := h.rt.targets(bus.Message{Channel: "#general", Author: bus.Human, Text: text}); len(got) != want {
			t.Errorf("%q reaches %v", text, got)
		}
	}
}
