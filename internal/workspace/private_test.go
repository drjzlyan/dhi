package workspace

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPrivate(t *testing.T) {
	real := t.TempDir()
	root := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(real, root); err != nil {
		t.Fatal(err)
	}
	real, _ = filepath.EvalSymlinks(real)
	w := &Workspace{Root: root}
	for rel, want := range map[string]bool{
		".dhi/memory/agents":                 true,
		".dhi/memory/agents/bo/notes.md":     true,
		".dhi/episodes/bo/x.json":            true,
		".dhi/agents/bo/runs/1.jsonl":        true,
		".DHI/Memory/Agents/BO/notes.md":     true, // the same file on a Mac
		".dhi/channels/dm/bo.jsonl":          true,
		".dhi/channels/meta.json":            true,
		".dhi/exports/bo-t1.md":              true,
		".dhi/traces/fix.jsonl":              true,
		".dhi/memory/user-lessons.json":      false,
		".dhi/agents/bo.toml":                false,
		".dhi/agents/bo/runs-notes":          false,
		".dhi/episodes-old/x":                false,
		".dhi/sessions/s/memory/agents/x.md": false,
	} {
		for _, base := range []string{root, real} {
			if got := w.Private(filepath.Join(base, rel)); got != want {
				t.Errorf("Private(%s/%s) = %v", base, rel, got)
			}
		}
	}
}
