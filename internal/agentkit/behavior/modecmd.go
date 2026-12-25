package behavior

import "strings"

// ParseMode reads "/plan <request>", "/review <what>" or "/ask <question>"
// typed as a whole message. A bare command is still the command: it is
// answered with its usage rather than posted as text.
func ParseMode(text string) (mode, request string, ok bool) {
	head, tail, _ := strings.Cut(strings.TrimSpace(text), " ")
	switch strings.ToLower(head) {
	case "/plan":
		mode = ModePlan
	case "/review":
		mode = ModeReview
	case "/ask":
		mode = ModeAsk
	default:
		return "", "", false
	}
	return mode, strings.TrimSpace(tail), true
}
