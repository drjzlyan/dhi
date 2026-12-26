package dhitools

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/drjzlyan/dhi/internal/agentkit/bus"
	"github.com/drjzlyan/dhi/internal/mcp"
)

// toolSuggestTool serves tool_suggest (F-217): an agent that lacks a
// program or a company's integration asks for it; only the human installs.
func (d Deps) toolSuggestTool() []tool {
	if d.ToolSuggest == nil {
		return nil
	}
	type suggestArgs struct {
		Name   string `json:"name"`
		Reason string `json:"reason"`
	}
	return []tool{{
		info: mcp.ToolInfo{
			Name: "tool_suggest",
			Description: "Suggest installing a program (\"rg\", \"gopls\", \"uv\") or a company's official integration (\"Linear\", \"Sentry\", \"Stripe\") when this " +
				"work would clearly go better with it. Args: {\"name\":\"gopls\",\"reason\":\"finding callers instead of guessing from text\"}. " +
				"The human sees the exact command and decides; never install anything yourself. Suggest a thing once and carry on without it.",
			InputSchema: json.RawMessage(`{"type":"object","required":["name","reason"],"properties":{"name":{"type":"string"},"reason":{"type":"string"}},"additionalProperties":false}`),
		},
		parse: func(raw json.RawMessage) (any, error) {
			var a suggestArgs
			if err := args(raw, &a); err != nil {
				return nil, err
			}
			a.Name, a.Reason = strings.TrimSpace(a.Name), strings.TrimSpace(a.Reason)
			if a.Name == "" || a.Reason == "" {
				return nil, fmt.Errorf("name and reason are required")
			}
			return a, nil
		},
		exec: func(ctx context.Context, dec any) (string, error) {
			a := dec.(suggestArgs)
			what, err := d.ToolSuggest(ctx, a.Name, a.Reason)
			if err != nil {
				return "", err
			}
			if d.Bus != nil && d.Channel != "" {
				_, _ = d.Bus.Post(bus.Message{
					Channel: d.Channel, Thread: d.Thread, Author: d.Agent.ID,
					Text: fmt.Sprintf("@%s I suggest installing %s — %s. That would be: %s. Say yes or no in Settings → PROPOSALS.",
						bus.Human, a.Name, sentence(a.Reason), what),
				})
			}
			return "suggested " + a.Name + " (" + what + "); it is installed only if the human says yes. Carry on without it.", nil
		},
	}}
}
