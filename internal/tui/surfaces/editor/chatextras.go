package editor

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/drjzlyan/dhi/internal/agentkit/behavior"
	"github.com/drjzlyan/dhi/internal/agentkit/bus"
	"github.com/drjzlyan/dhi/internal/agentkit/skills"
	"github.com/drjzlyan/dhi/internal/tui/kit"
)

// G-X3 in the editor chat: user-invocable skills as /<name>, and /export.
// The parsing and the built-in set are shared with the workspace composer
// (internal/agentkit/skills); the runtime activates the skill on the turn.

func (c *chatModel) skillList() []skills.Skill {
	if c.rt == nil {
		return nil
	}
	return c.rt.UserSkills()
}

// slashComplete completes the leading "/word" on tab (true = handled).
func (c *chatModel) slashComplete() bool {
	v := c.input.Value
	if !strings.HasPrefix(v, "/") || strings.ContainsAny(v, " \n") {
		return false
	}
	list := c.skillList()
	cands := skills.Complete(v[1:], list)
	switch len(cands) {
	case 0:
		c.note = "no command starts with " + v
	case 1:
		c.input.SetValue("/" + cands[0] + " ")
		c.note = ""
	default:
		c.input.SetValue("/" + skills.CommonPrefix(cands))
		c.note = "/" + strings.Join(cands, "  /")
	}
	if n := skills.ShadowNote(list); n != "" {
		c.note = strings.TrimSpace(c.note + "  · " + n)
	}
	return true
}

// slashCommand handles /export and refuses a "/word" that is neither a
// built-in nor a user-invocable skill, by name (ADR-0011), rather than
// sending it to the agent as prose. true = handled; the text stays.
func (c *chatModel) slashCommand(text string) bool {
	name, args, ok := skills.Head(text)
	if !ok || !strings.HasPrefix(strings.TrimSpace(text), "/") {
		return false
	}
	if name == "export" {
		c.export(args)
		return true
	}
	if mode, request, ok := behavior.ParseMode(text); ok {
		c.modeCommand(mode, request)
		return true
	}
	switch name {
	case "model", "fork", "new", "compact": // the Workspace chat has them
		c.note = "/" + name + " works in the Workspace chat (" + kit.AltLabel("alt+2") + ")"
		return true
	}
	if skills.Builtin(name) {
		return false
	}
	list := c.skillList()
	if _, _, found := skills.Invocation(text, list); found {
		return false
	}
	for _, k := range list {
		if k.Slug == name {
			c.note = "/" + name + " is a skill that does not declare user-invocable: true in its SKILL.md"
			return true
		}
	}
	c.note = "unknown command /" + name + " (tab lists commands)"
	return true
}

// modeCommand starts the read-only turn of /plan, /review and /ask, as the
// Workspace chat does (F-144). They used to go to the agent as text, which
// started a normal turn that could write (F-204).
func (c *chatModel) modeCommand(mode, request string) {
	ch := c.channelName()
	switch {
	case !bus.IsDM(ch):
		c.note = "/" + mode + " needs a DM: ctrl+u, then ]"
		return
	case request == "":
		c.note = "/" + mode + " needs text: /" + mode + " <what you want>"
		return
	case c.readOnly == nil:
		c.note = "/" + mode + " needs the crew running"
		return
	}
	if c.expand != nil { // @file, @selection, @problems, as in a normal message
		request, _ = c.expand(request, c.agents)
	}
	posted, err := c.bus.Post(bus.Message{Channel: ch, Author: bus.Human, Text: "/" + mode + " " + request})
	if err != nil {
		c.note = "not sent: " + err.Error()
		return
	}
	agent, run := bus.ChannelLabel(ch), c.readOnly
	// The runtime posts the outcome (or why not) into the channel.
	go func() { _ = run(context.Background(), agent, posted, mode, request) }()
	c.input = kit.Input{}
	c.note = "asked " + agent + ", read-only"
	if mode == behavior.ModePlan {
		c.note = "asked " + agent + " for a plan to approve"
	}
	c.markChannelRead()
}

// export writes this conversation to .dhi/exports/ and says where.
func (c *chatModel) export(format string) {
	if c.rt == nil {
		c.note = "/export needs the crew running"
		return
	}
	path, err := c.rt.ExportConversation(c.channelName(), 0, format)
	if err != nil {
		c.note = "export failed: " + err.Error()
		return
	}
	c.note = "exported to " + filepath.ToSlash(path) + " (secrets redacted)"
}

// fillSkill puts "/<name> " in the composer and focuses it (palette).
func (m *Model) fillSkill(name string) {
	if !m.FocusChat() {
		return
	}
	m.chat.input.SetValue("/" + name + " ")
}
