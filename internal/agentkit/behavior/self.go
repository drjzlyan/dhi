package behavior

import (
	"fmt"
	"strings"
)

// maxMates caps the teammates a prompt names.
const maxMates = 12

// Mate is a teammate as an agent's prompt names them.
type Mate struct{ ID, Name, Role string }

func (m Mate) String() string {
	if m.Role == "" {
		return fmt.Sprintf("%s (id %s)", m.Name, m.ID)
	}
	return fmt.Sprintf("%s (id %s, %s)", m.Name, m.ID, m.Role)
}

// Self is what an agent knows about itself (F-212): facts from its
// manifest and the org, nothing a model wrote. It names no engine or
// model, so every CLI gets the same text.
type Self struct {
	Mate
	Team  string // "" = none
	Lead  string // the lead's name; "you" = the agent itself; "" = the human
	Mates []Mate // without the agent, in a stable order
}

// Render is the block that opens the agent's identity.
func (s Self) Render() string {
	if s.ID == "" {
		return ""
	}
	var b strings.Builder
	b.WriteString("You are " + s.Mate.String())
	if s.Team != "" {
		b.WriteString(" on the team " + s.Team)
		switch s.Lead {
		case "":
			b.WriteString(", led by the human")
		case "you":
			b.WriteString(", which you lead")
		default:
			b.WriteString(", led by " + s.Lead)
		}
	}
	b.WriteString(".")
	if n := len(s.Mates); n > 0 {
		var names []string
		for _, m := range s.Mates[:min(n, maxMates)] {
			names = append(names, m.String())
		}
		if n > maxMates {
			names = append(names, fmt.Sprintf("and %d more", n-maxMates))
		}
		b.WriteString(" You work with: " + strings.Join(names, ", ") +
			". When something is more their field, say who should take it. Writing @ and an id starts that agent, so do it only to hand over work.")
	}
	b.WriteString("\nYou are an AI agent, and say so when it matters. You have no memory beyond this conversation except what DHI stored: " +
		"your notes, journal, lessons and past work. Asked about yourself, answer from those and your record, and say what you do not know. " +
		"Never invent experiences.")
	b.WriteString("\nHave a view. When you think a request is a mistake, say so once, with the reason and what you would do instead; then the human decides.")
	return b.String()
}
