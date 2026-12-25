package editor

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/drjzlyan/dhi/internal/agentkit/bus"
)

func writeChatSkill(t *testing.T, h *chatHarness, slug, front string) {
	t.Helper()
	dir := filepath.Join(h.ws.Root, ".dhi", "skills", slug)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	doc := "---\nname: " + slug + "\ndescription: runs " + slug + "\n" + front + "---\nsteps\n"
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestChatSlashSkillCompletionAndRefusal(t *testing.T) {
	h := newChatEditor(t, "ok")
	writeChatSkill(t, h, "deploy", "user-invocable: true\n")
	writeChatSkill(t, h, "plan", "user-invocable: true\n")
	writeChatSkill(t, h, "quiet", "")
	h.openFocused()
	typeKeys(h.m, "/dep")
	h.m.HandleKey("tab")
	if v := h.m.chat.input.Value; v != "/deploy " {
		t.Fatalf("value = %q", v)
	}
	h.m.chat.input.SetValue("/pl")
	h.m.HandleKey("tab")
	if !strings.Contains(h.m.chat.note, "built-in /plan wins") {
		t.Fatalf("note = %q", h.m.chat.note)
	}
	for in, want := range map[string]string{
		"/nope":  "unknown command /nope",
		"/quiet": "does not declare user-invocable",
	} {
		h.m.chat.input.SetValue(in)
		h.m.HandleKey("enter")
		if !strings.Contains(h.m.chat.note, want) || h.m.chat.input.Value != in {
			t.Errorf("%s: note %q input %q", in, h.m.chat.note, h.m.chat.input.Value)
		}
	}
	for _, e := range h.m.chat.bus.All(h.m.chat.channelName()) {
		if strings.HasPrefix(e.Text, "/nope") || strings.HasPrefix(e.Text, "/quiet") {
			t.Fatalf("a refused slash must not be posted: %+v", e)
		}
	}
}

func TestChatExportWritesUnderDhiExports(t *testing.T) {
	h := newChatEditor(t, "ok")
	if _, err := h.m.chat.bus.Post(bus.Message{Channel: h.m.chat.channelName(), Author: bus.Human, Text: "keep this"}); err != nil {
		t.Fatal(err)
	}
	h.openFocused()
	h.m.chat.input.SetValue("/export")
	h.m.HandleKey("enter")
	if !strings.Contains(h.m.chat.note, filepath.Join(".dhi", "exports")) {
		t.Fatalf("note = %q", h.m.chat.note)
	}
	m, _ := filepath.Glob(filepath.Join(h.ws.Root, ".dhi", "exports", "*.md"))
	if len(m) != 1 {
		t.Fatalf("exports = %v", m)
	}
}

// /ask, /plan and /review start a read-only turn here too (F-204); they went
// out as text and started a normal turn that could write.
func TestChatModeCommandsAreReadOnly(t *testing.T) {
	h := newChatEditor(t, "ok")
	if h.m.chat.readOnly == nil {
		t.Fatal("the sidebar is not wired to the runtime's read-only turn")
	}
	calls := make(chan [3]string, 1)
	h.m.chat.readOnly = func(_ context.Context, agent string, _ bus.Message, mode, req string) error {
		calls <- [3]string{agent, mode, req}
		return nil
	}
	h.openFocused()
	send := func(s string) string {
		h.m.chat.input.SetValue(s)
		h.m.HandleKey("enter")
		return h.m.chat.note
	}
	h.m.chat.SelectChannel("#general")
	for in, want := range map[string]string{
		"/ask why": "direct message", "/plan x": "direct message", "/review x": "direct message",
		"/model opus": "Workspace chat", "/fork": "Workspace chat", "/new": "Workspace chat", "/compact": "Workspace chat",
	} {
		if note := send(in); !strings.Contains(note, want) || h.m.chat.input.Value != in {
			t.Errorf("%s: note %q input %q", in, note, h.m.chat.input.Value)
		}
	}
	if n := len(h.m.chat.bus.All("#general")); n != 0 {
		t.Fatalf("%d refused commands were posted", n)
	}
	if !h.m.chat.SelectChannel("dm:scout") {
		t.Fatal("no DM")
	}
	if note := send("/ask"); !strings.Contains(note, "needs text") {
		t.Errorf("note = %q", note)
	}
	if note := send("/ask why"); !strings.Contains(note, "read-only") || h.m.chat.input.Value != "" {
		t.Errorf("note = %q input %q", note, h.m.chat.input.Value)
	}
	if got := <-calls; got != [3]string{"scout", "ask", "why"} {
		t.Fatalf("call = %v", got)
	}
	if h.rt.ActiveCount() != 0 {
		t.Fatal("a normal turn started as well")
	}
}
