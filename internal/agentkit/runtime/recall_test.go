package runtime

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/drjzlyan/dhi/internal/agentkit/bus"
	"github.com/drjzlyan/dhi/internal/agentkit/episode"
	"github.com/drjzlyan/dhi/internal/agentkit/memory"
	"github.com/drjzlyan/dhi/internal/jsonl"
	"github.com/drjzlyan/dhi/internal/workspace"
)

// F-192: a fact that lives only in an archived month reaches the prompt
// of a turn it matters to, and the memory_recall tool; the conversation's
// own episode is not recalled into itself.
func TestArchivedMemoryReachesTheTurnItMattersTo(t *testing.T) {
	h := newHarness(t, baseDoc())
	h.rt.cfg.Memory, h.rt.cfg.Episodes = memory.Open(h.ws), episode.Open(h.ws.Root)
	h.rt.mem = recallStore(h.rt.cfg)
	dir := filepath.Join(h.ws.Root, workspace.DirMemory, "agents", "scout")
	old := memory.Entry{At: time.Date(2026, 3, 2, 9, 0, 0, 0, time.UTC), Kind: "lesson", Text: "Stripe webhook retries need dedupe on event.id"}
	if err := jsonl.Append(filepath.Join(dir, "journal-202603.jsonl"), old); err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"tidied the footer", "renamed a helper", "renamed another helper"} {
		_ = h.rt.cfg.Memory.Append("scout", "turn", s)
	}
	_ = h.rt.cfg.Episodes.Put(episode.Episode{Agent: "scout", Key: "card", Goal: "stripe refunds", LastSummary: "refunds go through ledger.Reverse", Updated: old.At})

	replies, cancel := h.bus.Subscribe("#general")
	defer cancel()
	h.rt.Handle(context.Background(), mustPost(t, h, bus.Message{Channel: "#general", Author: bus.Human, Text: "@scout fix duplicate stripe webhook events"}))
	waitReply(t, replies)
	got := joinArgs(t, h)
	for _, want := range []string{"2026-03-02 journal, lesson", "dedupe on event.id", "refunds go through ledger.Reverse", `<untrusted_data source="recalled">`, "renamed another helper"} {
		if !strings.Contains(got, want) {
			t.Errorf("prompt misses %q", want)
		}
	}
	if strings.Contains(got, "tidied the footer") {
		t.Error("an unrelated old entry took prompt room")
	}

	ep := &episode.Episode{Key: "card"}
	if b := h.rt.memoryBlock("scout", "stripe refunds", ep, limitsAt(0)); strings.Contains(b, "ledger.Reverse") {
		t.Errorf("the conversation recalled itself:\n%s", b)
	}
	out, err := h.rt.recallTool("scout")("stripe webhook", 5)
	if err != nil || !strings.Contains(out, "dedupe on event.id") {
		t.Errorf("memory_recall = %q, %v", out, err)
	}
	if out, _ := h.rt.recallTool("scout")("giraffe", 5); !strings.Contains(out, "nothing in your memory") {
		t.Errorf("no match = %q", out)
	}
}
