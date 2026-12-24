package setup

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/drjzlyan/dhi/internal/workspace"
)

func TestStateRoundTripAndMissing(t *testing.T) {
	p := filepath.Join(t.TempDir(), "sub", StateFile)
	if s, err := LoadState(p); err != nil || s.Finished || s.Has("x") {
		t.Fatalf("missing = %+v err=%v", s, err)
	}
	s := State{Finished: true}
	s.Mark("identity", time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC))
	if err := SaveState(p, s); err != nil {
		t.Fatal(err)
	}
	back, err := LoadState(p)
	if err != nil || !back.Finished || back.Steps["identity"] != "2026-01-02T03:04:05Z" {
		t.Fatalf("back = %+v err=%v", back, err)
	}
	os.WriteFile(p, []byte("{nope"), 0o644)
	if _, err := LoadState(p); err == nil {
		t.Fatal("corrupt state must error, not reset silently")
	}
}

func mkGit(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestDiscoverMembers(t *testing.T) {
	root := t.TempDir()
	mkGit(t, filepath.Join(root, "web"))
	mkGit(t, filepath.Join(root, "API Server"))
	os.MkdirAll(filepath.Join(root, "docs"), 0o755)
	mkGit(t, filepath.Join(root, ".hidden"))
	got := DiscoverMembers(root)
	want := []MemberSpec{{"api-server", "API Server"}, {"web", "web"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("children = %+v want %+v", got, want)
	}

	repo := t.TempDir()
	mkGit(t, repo)
	one := DiscoverMembers(repo)
	if len(one) != 1 || one[0].Path != "." || workspace.ValidateName(one[0].Name) != nil {
		t.Fatalf("repo root = %+v", one)
	}

	bare := t.TempDir()
	if m := DiscoverMembers(bare); len(m) != 1 || m[0].Path != "." {
		t.Fatalf("no repos = %+v", m)
	}
}

func TestInitWorkspaceLoadsAndIgnoresRuntimeState(t *testing.T) {
	root := t.TempDir()
	mkGit(t, filepath.Join(root, "web"))
	members, err := InitWorkspace(root, nil)
	if err != nil || len(members) != 1 {
		t.Fatalf("init = %+v err=%v", members, err)
	}
	ws, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := ws.Member("web"); !ok {
		t.Fatal("web member missing")
	}
	ign, err := os.ReadFile(filepath.Join(root, ".dhi", ".gitignore"))
	if err != nil {
		t.Fatal(err)
	}
	for _, must := range []string{"channels/", "tasks/", "agents/*/runs/", "setup.json", "config.toml"} {
		if !strings.Contains(string(ign), must) {
			t.Errorf(".dhi/.gitignore lacks %q", must)
		}
	}
	for _, tracked := range []string{"workspace.toml\n", "conventions.toml\n"} {
		if strings.Contains(string(ign), "\n"+tracked) {
			t.Errorf("contract file %q must not be ignored", tracked)
		}
	}
	if _, err := InitWorkspace(root, nil); err == nil {
		t.Fatal("second init must refuse")
	}
}

func TestScopedKeepsWorkspaceStepsToTheirWorkspace(t *testing.T) {
	at := time.Now()
	var user, other State
	user.Finished = true
	user.Mark("identity", at)
	user.Mark("project", at) // answered in another workspace
	user.MarkSkipped("team", at)
	user.Mark("tutorial:tour", at)
	other.Mark("integrations", at)

	got := Scoped(user, State{})
	if !got.Finished || !got.Has("identity") || !got.Has("tutorial:tour") {
		t.Fatalf("your steps lost: %+v", got)
	}
	if got.Settled("project") || got.Settled("team") {
		t.Fatalf("another workspace's answers leaked: %+v", got)
	}
	if got := Scoped(user, other); !got.Has("integrations") || got.Has("project") {
		t.Fatalf("this workspace's steps must come from its own state: %+v", got)
	}
}

// Saving a run's progress keeps the user file's other entries: it used to
// drop its workspace steps and store this workspace's instead.
func TestForUserKeepsWhatTheRunDoesNotOwn(t *testing.T) {
	old := State{Steps: map[string]string{"team": "t0", "you": "t0"}, Skipped: map[string]string{"workspace": "t0", "identity": "t0"}}
	got := ForUser(old, State{Finished: true, Steps: map[string]string{"you": "t1", "identity": "t1", "project": "t1"}})
	want := State{Finished: true, Steps: map[string]string{"team": "t0", "you": "t1", "identity": "t1"}, Skipped: map[string]string{"workspace": "t0"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
}

// Finishing or resetting setup used to erase the identity F-112 keeps here.
func TestSavingProgressKeepsTheWorkspaceIdentity(t *testing.T) {
	p := filepath.Join(t.TempDir(), StateFile)
	ada := &Identity{Name: "Ada", Email: "ada@x.io"}
	if err := SaveState(p, State{LocalIdentity: ada}); err != nil {
		t.Fatal(err)
	}
	here, _ := LoadState(p)
	if err := SaveWorkspaceState(p, Scoped(State{Finished: true}, here)); err != nil {
		t.Fatal(err)
	}
	if got, err := LoadState(p); err != nil || !got.Finished || got.LocalIdentity == nil || *got.LocalIdentity != *ada {
		t.Fatalf("got %+v %v", got, err)
	}
	if err := os.WriteFile(p, []byte("oops"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := SaveWorkspaceState(p, State{}); err == nil {
		t.Error("a file that cannot be read was overwritten")
	}
}
