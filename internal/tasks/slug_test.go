package tasks

import "testing"

func TestSlugFrom(t *testing.T) {
	for in, want := range map[string]string{
		"Fix login race!":           "fix-login-race",
		"  API: v2 / rate-limits  ": "api-v2-rate-limits",
		"修正":                        "task",
		"":                          "task",
		"Retry every failed charge with exponential backoff": "retry-every-failed-charge-with",
	} {
		got := SlugFrom(in)
		if got != want || !slugRe.MatchString(got) || len(got) > maxSlug {
			t.Errorf("SlugFrom(%q) = %q, want %q", in, got, want)
		}
	}
	if got := SlugFrom("Pneumonoultramicroscopicsilicovolcanoconiosis"); len(got) != maxSlug {
		t.Errorf("one long word = %q", got)
	}
}
