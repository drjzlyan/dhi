package lessons

import (
	"regexp"
	"strings"
)

// maxRemember keeps a remembered sentence inside a lesson's 400.
const maxRemember = 390

// rememberRe spots a sentence that asks to be kept (F-213). "Remember to"
// and "note that" are about the task at hand, so they are not.
var rememberRe = regexp.MustCompile(`(?i)^(?:(remember(?: that\b|:)|make a note(?: that\b|:))[ ,:]*|(?:from now on|going forward|for next time)\b|in(?: the)? future,)`)

// fillerRe is what people say before it.
var fillerRe = regexp.MustCompile(`(?i)^(?:(?:and|also|oh|ok|okay|so|please|btw|by the way)[ ,]+)+`)

// addressRe is a command and the names a message opens with.
var addressRe = regexp.MustCompile(`(?i)^(?:/[a-z][\w-]*\s+)?(?:(?:hey|hi|hello)[ ,]+)?(?:@[\w.-]*\w[ ,:]+)*`)

// sentenceEnd splits at a line, or at . ! ? before a space.
var sentenceEnd = regexp.MustCompile(`[.!?]+(?:\s+|$)|\n+`)

// Remember returns the sentences of a person's message that ask to be
// remembered, in their words. No model is asked, so nothing is made up.
func Remember(text string) []string {
	var out []string
	fenced := false
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			fenced = !fenced
			continue
		}
		if fenced || strings.HasPrefix(strings.TrimSpace(line), ">") {
			continue // pasted or quoted: not their own words
		}
		for line != "" {
			end, next := len(line), len(line)
			if m := sentenceEnd.FindStringIndex(line); m != nil {
				end, next = m[0], m[1]
			}
			s := fillerRe.ReplaceAllString(addressRe.ReplaceAllString(strings.TrimSpace(line[:end]), ""), "")
			question := strings.Contains(line[end:next], "?")
			line = line[next:]
			at := rememberRe.FindStringSubmatchIndex(s)
			if at == nil || question {
				continue
			}
			if at[2] >= 0 {
				s = s[at[1]:] // "remember that X" keeps X; "from now on X" stays whole
			}
			if s = strings.TrimSpace(s); len(strings.Fields(s)) < 2 || len([]rune(s)) > maxRemember {
				continue
			}
			out = append(out, s)
		}
	}
	return out
}
