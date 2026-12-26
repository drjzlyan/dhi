package workspace

import (
	"path/filepath"
	"strings"
)

// privatePaths hold what one agent remembers, did and was told: its memory,
// open work, run logs and chats, and what you exported of them. Agents reach
// what is theirs through DHI's tools, never as files (ADR-0056, ADR-0058). "*" stands for one path element. Every entry is a
// path git ignores: hiding a tracked file would look like a deletion.
var privatePaths = []string{
	DirMemory + "/agents",
	DHIDir + "/episodes",
	DirAgents + "/*/runs",
	DirChannels, // meta.json holds the text of edited messages
	DHIDir + "/exports",
	DHIDir + "/traces",
}

// PrivatePaths are the paths no agent process may read, under root.
func PrivatePaths(root string) []string {
	out := make([]string, 0, len(privatePaths))
	for _, p := range privatePaths {
		out = append(out, filepath.Join(root, filepath.FromSlash(p)))
	}
	return out
}

// Private reports whether abs is, or lies in, one of the private paths. The
// case of a name does not matter: on a Mac .DHI is the same folder.
func (w *Workspace) Private(abs string) bool {
	roots := []string{w.Root}
	if r, err := filepath.EvalSymlinks(w.Root); err == nil && r != w.Root {
		roots = append(roots, r)
	}
	abs = filepath.Clean(abs)
	for _, root := range roots {
		for _, p := range PrivatePaths(root) {
			if underPattern(abs, p) {
				return true
			}
		}
	}
	return false
}

func underPattern(abs, pattern string) bool {
	sep := string(filepath.Separator)
	have, want := strings.Split(abs, sep), strings.Split(pattern, sep)
	if len(have) < len(want) {
		return false
	}
	for i, w := range want {
		if w != "*" && !strings.EqualFold(w, have[i]) {
			return false
		}
	}
	return true
}
