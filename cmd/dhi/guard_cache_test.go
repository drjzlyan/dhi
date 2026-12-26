package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/drjzlyan/dhi/internal/sandbox"
	"github.com/drjzlyan/dhi/internal/workspace"
)

type recordGuard struct {
	sandbox.Noop
	guard, reopen *[]string
}

func (r recordGuard) WithGuarded(guard, reopen []string) (sandbox.Sandbox, error) {
	*r.guard, *r.reopen = guard, reopen
	return r, nil
}

// Tool caches are pointed at .dhi/cache (F-113), so agents must be able to
// write there; the rest of .dhi/ stays read-only (F-205).
func TestGuardOpensTheToolCache(t *testing.T) {
	root, _ := filepath.EvalSymlinks(t.TempDir())
	ws := &workspace.Workspace{Root: root}
	var guard, reopen []string
	guardWorkspace(recordGuard{guard: &guard, reopen: &reopen}, ws, "")
	cache := filepath.Join(ws.Root, workspace.DirCache)
	if !slices.Contains(reopen, cache) || !slices.Contains(guard, filepath.Join(ws.Root, workspace.DHIDir)) {
		t.Fatalf("guard=%v reopen=%v", guard, reopen)
	}
	if _, err := os.Stat(cache); err != nil {
		t.Fatal("bubblewrap binds only folders that exist:", err)
	}
	if slices.Contains(reopen, filepath.Join(ws.Root, workspace.DirHooks)) {
		t.Fatal("agents could rewrite the push guard and their git identity")
	}
}
