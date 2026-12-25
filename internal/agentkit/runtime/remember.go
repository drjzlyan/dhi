package runtime

import (
	"strings"

	"github.com/drjzlyan/dhi/internal/agentkit/bus"
	"github.com/drjzlyan/dhi/internal/agentkit/episode"
	"github.com/drjzlyan/dhi/internal/agentkit/lessons"
	"github.com/drjzlyan/dhi/internal/agentkit/memory"
)

// remember stores what a person asks to be remembered (F-213) before the
// turn runs, so this turn already follows it. It costs no model call.
func (r *Runtime) remember(agentID string, trigger bus.Message) {
	if r.cfg.Lessons == nil || !bus.Typed(trigger) {
		return
	}
	for _, s := range lessons.Remember(trigger.Text) {
		if r.cfg.Redact != nil {
			s = r.cfg.Redact(s)
		}
		l, added, err := r.cfg.Lessons.Add(lessons.Lesson{
			Scope: lessons.ScopeUser, Text: s, Confidence: 1, Source: lessons.SourceHuman,
		})
		switch {
		case err != nil:
			r.alert(trigger, agentID, "I could not store that: "+err.Error())
		case added:
			r.notice(trigger, agentID, "everyone will remember: "+l.Text+" (change it in Settings → BRAIN)")
		default:
			r.notice(trigger, agentID, "already remembered: "+l.Text)
		}
	}
}

// keepEpisode writes finished work into the agent's journal before its
// episode is deleted (F-213): recall searches the journal and its archives.
func (r *Runtime) keepEpisode(agentID, title string, ep episode.Episode) error {
	if r.cfg.Memory == nil {
		return nil
	}
	goal := ep.Goal
	if goal == "" {
		goal = title
	}
	line := "finished: " + truncateRunes(strings.TrimSpace(goal), 300)
	if ep.LastSummary != "" {
		line += " → " + ep.LastSummary
	}
	if ep.Verify != "" {
		line += " (DHI's check: " + ep.Verify + ")"
	}
	// Dated when it happened and kept out of the live journal: old work is
	// not news.
	return r.cfg.Memory.Archive(agentID, memory.Entry{At: ep.Updated, Kind: "work", Text: line})
}
