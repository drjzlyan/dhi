package sandbox

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSpotReadsWritesAndLists(t *testing.T) {
	s := Spot{Root: t.TempDir(), Rel: "a/b/c.txt"}
	if err := s.WriteFile([]byte("longer text"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := s.WriteFile([]byte("short"), 0o644); err != nil {
		t.Fatal(err)
	}
	if b, err := s.ReadFile(100); err != nil || string(b) != "short" {
		t.Fatalf("read %q %v", b, err)
	}
	if _, err := s.ReadFile(3); err == nil {
		t.Error("the cap was ignored")
	}
	for _, rel := range []string{".", "a", "a/b"} {
		if es, err := (Spot{s.Root, rel}).ReadDir(); err != nil || len(es) != 1 {
			t.Errorf("list %s: %v %v", rel, es, err)
		}
	}
}

func TestSpotRefusesLinks(t *testing.T) {
	root, out := t.TempDir(), t.TempDir()
	_ = os.WriteFile(filepath.Join(out, "key"), []byte("KEY"), 0o600)
	_ = os.Symlink(out, filepath.Join(root, "dir"))
	_ = os.Symlink(filepath.Join(out, "key"), filepath.Join(root, "file"))
	_ = os.Symlink(filepath.Join(out, "new"), filepath.Join(root, "dangling"))
	for _, rel := range []string{"dir/key", "file", "dangling", "dir/new"} {
		s := Spot{root, rel}
		if b, err := s.ReadFile(100); err == nil {
			t.Errorf("read %s: %q", rel, b)
		}
		if err := s.WriteFile([]byte("x"), 0o644); err == nil {
			t.Errorf("wrote %s", rel)
		}
	}
	if _, err := (Spot{root, "dir"}).ReadDir(); err == nil {
		t.Error("listed a linked folder")
	}
	es, _ := os.ReadDir(out)
	if b, _ := os.ReadFile(filepath.Join(out, "key")); len(es) != 1 || string(b) != "KEY" {
		t.Error("the folder outside changed")
	}
}

// An agent that keeps swapping a folder for a link gets nothing out, and
// nothing in.
func TestSpotHoldsAgainstASwappingAgent(t *testing.T) {
	root, out := t.TempDir(), t.TempDir()
	key := filepath.Join(out, "f")
	_ = os.WriteFile(key, []byte("KEY"), 0o600)
	d, keep := filepath.Join(root, "d"), filepath.Join(root, "keep")
	_ = os.Mkdir(d, 0o755)
	_ = os.WriteFile(filepath.Join(d, "f"), []byte("fine"), 0o644)
	stop, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		for {
			select {
			case <-stop:
				_ = os.Remove(d)
				_ = os.Rename(keep, d)
				return
			default:
			}
			_ = os.Rename(d, keep)
			_ = os.Symlink(out, d)
			_ = os.Remove(d)
			_ = os.Rename(keep, d)
		}
	}()
	s := Spot{root, "d/f"}
	ok := 0
	for end := time.Now().Add(400 * time.Millisecond); time.Now().Before(end); {
		if b, err := s.ReadFile(100); err == nil {
			ok++
			if strings.Contains(string(b), "KEY") {
				t.Fatal("read the file outside")
			}
		}
		_ = s.WriteFile([]byte("fine"), 0o644)
	}
	close(stop)
	<-done
	if b, _ := os.ReadFile(key); string(b) != "KEY" {
		t.Fatalf("the file outside became %q", b)
	}
	if ok == 0 {
		t.Error("no read ever worked: the test proves nothing")
	}
}
