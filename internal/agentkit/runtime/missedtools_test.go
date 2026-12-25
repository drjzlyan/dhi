package runtime

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/drjzlyan/dhi/internal/agentkit/bus"
	"github.com/drjzlyan/dhi/internal/tasks"
	"github.com/drjzlyan/dhi/internal/testutil/stubcli"
)

const (
	okLine  = `echo '{"type":"result","subtype":"success","is_error":false,"result":"done","usage":{"input_tokens":1,"output_tokens":1}}'` + "\n"
	badLine = `echo '{"type":"result","subtype":"success","is_error":true,"result":"Not logged in"}'; exit 1` + "\n"
)

func notes(h *harness, channel string) (n int) {
	for _, m := range h.bus.History(channel, 0) {
		if m.Kind == bus.KindAlert && strings.Contains(m.Text, "did not load DHI's tools") { // the chat hides notices
			n++
		}
	}
	return n
}

// F-206: a run that never asked for DHI's tools says so, once; one that
// asked, or that failed with its own error, does not.
func TestRunWithoutDHIsToolsIsNamed(t *testing.T) {
	for name, c := range map[string]struct {
		script string
		want   int
	}{
		"never asked": {"#!/bin/sh\n" + okLine, 1},
		"asked":       {"#!/bin/sh\n" + stubcli.ListTools + okLine, 0},
		"failed":      {"#!/bin/sh\n" + badLine, 0},
	} {
		h := newHarnessScript(t, baseDoc(), c.script)
		trig := mustPost(t, h, bus.Message{Channel: "#general", Author: bus.Human, Text: "@scout go"})
		_ = h.rt.Turn(context.Background(), "scout", trig)
		if got := notes(h, "#general"); got != c.want {
			t.Errorf("%s: %d notes, want %d: %v", name, got, c.want, h.bus.History("#general", 0))
		}
	}
}

// A turn with two rounds, neither with DHI's tools, says it once.
func TestMissedToolsIsSaidOncePerTurn(t *testing.T) {
	h, fr, _, trig := loopHarness(t, "--- FAIL: TestSplit", "")
	if err := h.rt.Turn(context.Background(), "scout", trig); err != nil {
		t.Fatal(err)
	}
	if got := notes(h, "#general"); len(fr.calls) != 2 || got != 1 {
		t.Fatalf("%d rounds, %d alerts, want 2 and 1", len(fr.calls), got)
	}
}

// The count is per run: a first run that had the tools must not hide a
// second one on the same endpoint that did not.
func TestMissedToolsCountsEachRun(t *testing.T) {
	h := newHarness(t, baseDoc())
	e := h.rt.agents["scout"]
	s := h.rt.serveTools(e, bus.Message{Channel: "#general"})
	if s == nil {
		t.Fatal("no endpoint")
	}
	defer s.stop()
	ask := func(method string) {
		t.Helper()
		resp, err := http.Post(s.endpoint, "application/json", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"`+method+`","params":{"name":"list","arguments":{}}}`))
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
	}
	ok := tasks.Run{Status: tasks.RunOK}
	ask("tools/list")
	if s.missed(e, ok) {
		t.Error("a run that listed the tools counts as missed")
	}
	if !s.missed(e, ok) {
		t.Error("the second run asked for nothing and was not noticed")
	}
	ask("initialize") // connected, but never got the tools
	if !s.missed(e, ok) {
		t.Error("a handshake alone is not having the tools")
	}
	ask("tools/call")
	if s.missed(e, ok) {
		t.Error("a run that called a tool counts as missed")
	}
	if s.missed(e, tasks.Run{Status: tasks.RunError}) {
		t.Error("a failed run has its own error")
	}
	cur, _ := h.rt.cfg.CLIs.Get("cursor-agent")
	if s.missed(&entry{m: e.m, cli: cur}, ok) {
		t.Error("cursor-agent was not checked; it must stay silent")
	}
	if (*serveSession)(nil).missed(e, ok) {
		t.Error("no endpoint, nothing to miss")
	}
}
