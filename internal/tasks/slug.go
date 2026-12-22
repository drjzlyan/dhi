package tasks

import (
	"strconv"
	"strings"
)

// maxSlug keeps a derived id short: it names a branch and a folder.
const maxSlug = 40

// SlugFrom derives a card id from a title: lowercase words joined by
// dashes, cut at a word. A title with nothing to use gives "task".
func SlugFrom(title string) string {
	words := strings.FieldsFunc(strings.ToLower(title), func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < '0' || r > '9')
	})
	out := ""
	for _, w := range words {
		if out == "" {
			out = w[:min(len(w), maxSlug)]
			continue
		}
		if len(out)+1+len(w) > maxSlug {
			break
		}
		out += "-" + w
	}
	if out == "" {
		return "task"
	}
	return out
}

// FreeSlug is SlugFrom(title), numbered when a card already has that id.
func (s *Store) FreeSlug(title string) string {
	base := SlugFrom(title)
	slug := base
	for n := 2; ; n++ {
		if _, taken := s.Get(slug); !taken {
			return slug
		}
		slug = base + "-" + strconv.Itoa(n)
	}
}
