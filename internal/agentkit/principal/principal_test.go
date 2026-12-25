package principal

import (
	"strings"
	"testing"
)

func TestVoiceDefaults(t *testing.T) {
	v := Profile{}.Voice()
	for _, want := range []string{
		"You work for the user (developer)", "ships under their git identity",
		"no tool logs", "fenced ``` blocks", "outcome in the first sentence", "short plain paragraphs",
		"a plain tone", "no emoji", "in English",
	} {
		if !strings.Contains(v, want) {
			t.Errorf("voice lacks %q:\n%s", want, v)
		}
	}
}

func TestVoiceFollowsTheProfile(t *testing.T) {
	v := Profile{Name: "Ada", Role: "founder", Tone: "casual", Length: "detailed", Emoji: true, Language: "German",
		Order: "steps-first", Format: "bullets", Detail: "brief"}.Voice()
	for _, want := range []string{"You work for Ada (founder)", "Ada reads replies best walking through",
		"short bullet points", "few lines", "in Ada's name", "casual tone", "trade-offs", "emoji welcome", "in German"} {
		if !strings.Contains(v, want) {
			t.Errorf("voice lacks %q:\n%s", want, v)
		}
	}
}

func TestHumourRule(t *testing.T) {
	r := Profile{Name: "Ada"}.HumourRule("dry understatement.")
	for _, want := range []string{"Ada enjoys it", "dry understatement. Small talk", "The answer comes first", "No humour at all in code", "commit messages", "something failed"} {
		if !strings.Contains(r, want) {
			t.Errorf("rule lacks %q:\n%s", want, r)
		}
	}
	if (Profile{Humour: "off"}).HumourRule("dry") != "" || (Profile{}).HumourRule(" ") != "" {
		t.Error("off, or a card without humour, must add nothing")
	}
}
