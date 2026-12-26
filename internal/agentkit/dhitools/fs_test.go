package dhitools

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/drjzlyan/dhi/internal/conventions"
	"github.com/drjzlyan/dhi/internal/mcp"
	"github.com/drjzlyan/dhi/internal/search"
	"github.com/drjzlyan/dhi/internal/workspace"
)

// callDenied runs a mutating tool and answers the parked approval with a
// denial, returning the tool's agent-visible outcome.
func callDenied(h mcp.Handler, t *testing.T, name, argsJSON string, f *fixture) (string, bool) {
	t.Helper()
	type result struct {
		out   string
		isErr bool
	}
	done := make(chan result, 1)
	go func() {
		out, isErr, _ := h.CallTool(context.Background(), name, json.RawMessage(argsJSON))
		done <- result{out, isErr}
	}()
	deadline := 50
	for len(f.approvals.List()) == 0 && deadline > 0 {
		deadline--
		sleepTick()
	}
	if aps := f.approvals.List(); len(aps) > 0 {
		f.approvals.Resolve(aps[0].ID, false)
	}
	r := <-done
	return r.out, r.isErr
}

// memberDir returns the absolute path of a fixture member root.
func memberDir(t *testing.T, ws *workspace.Workspace, name string) string {
	t.Helper()
	m, ok := ws.Member(name)
	if !ok {
		t.Fatalf("fixture has no member %q", name)
	}
	return m.Path
}

func writeFile(t *testing.T, dir, rel, content string) {
	t.Helper()
	abs := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(abs, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestFSToolsServed confirms the filesystem tools join the served
// surface (one source of truth for runtime + doctor).
func TestFSToolsServed(t *testing.T) {
	for _, s := range []string{"read", "list", "glob"} {
		if !Serves(s) {
			t.Fatalf("%s is not a served slug", s)
		}
	}
}

func TestFSReadReturnsMemberFile(t *testing.T) {
	f, m := newFixture(t, "read")
	writeFile(t, memberDir(t, f.ws, "api"), "main.go", "package main\n")
	h := Deps{Agent: m, WS: f.ws, Approvals: f.approvals}.Handler()

	out, isErr := call(h, t, "read", `{"path":"api/main.go"}`)
	if isErr {
		t.Fatalf("read refused: %s", out)
	}
	if out != "package main\n" {
		t.Fatalf("read = %q", out)
	}
}

func TestFSReadRefusalsNameTheFix(t *testing.T) {
	f, m := newFixture(t, "read")
	writeFile(t, memberDir(t, f.ws, "api"), "main.go", "x\n")
	h := Deps{Agent: m, WS: f.ws, Approvals: f.approvals}.Handler()

	cases := []struct{ name, args, want string }{
		{"escape", `{"path":"api/../secret"}`, "escape"},
		{"unknown member", `{"path":"nope/main.go"}`, "unknown member"},
		{"missing file", `{"path":"api/missing.go"}`, "missing.go"},
		{"empty path", `{"path":""}`, "path"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out, isErr := call(h, t, "read", tc.args)
			if !isErr {
				t.Fatalf("expected refusal, got %q", out)
			}
			if !strings.Contains(out, tc.want) {
				t.Fatalf("refusal %q does not name %q", out, tc.want)
			}
		})
	}
}

func TestFSListListsMemberEntries(t *testing.T) {
	f, m := newFixture(t, "list")
	api := memberDir(t, f.ws, "api")
	writeFile(t, api, "main.go", "x\n")
	writeFile(t, api, "pkg/util.go", "y\n")
	h := Deps{Agent: m, WS: f.ws, Approvals: f.approvals}.Handler()

	out, isErr := call(h, t, "list", `{"path":"api"}`)
	if isErr {
		t.Fatalf("list refused: %s", out)
	}
	// Directories carry a trailing slash; entries are stable-sorted.
	if out != "main.go\npkg/\n" {
		t.Fatalf("list = %q", out)
	}

	sub, isErr := call(h, t, "list", `{"path":"api/pkg"}`)
	if isErr || sub != "util.go\n" {
		t.Fatalf("list api/pkg = %q err=%v", sub, isErr)
	}
}

func TestFSGlobMatchesWithinMembers(t *testing.T) {
	f, m := newFixture(t, "glob")
	api := memberDir(t, f.ws, "api")
	writeFile(t, api, "main.go", "x\n")
	writeFile(t, api, "pkg/util.go", "y\n")
	writeFile(t, api, "README.md", "z\n")
	h := Deps{Agent: m, WS: f.ws, Approvals: f.approvals}.Handler()

	out, isErr := call(h, t, "glob", `{"pattern":"*.go"}`)
	if isErr {
		t.Fatalf("glob refused: %s", out)
	}
	if out != "api/main.go\n" {
		t.Fatalf("glob *.go = %q", out)
	}

	sub, isErr := call(h, t, "glob", `{"pattern":"pkg/*.go"}`)
	if isErr || sub != "api/pkg/util.go\n" {
		t.Fatalf("glob pkg/*.go = %q err=%v", sub, isErr)
	}
}

func TestFSGlobRefusesEscapePattern(t *testing.T) {
	f, m := newFixture(t, "glob")
	h := Deps{Agent: m, WS: f.ws, Approvals: f.approvals}.Handler()
	out, isErr := call(h, t, "glob", `{"pattern":"../*.go"}`)
	if !isErr || !strings.Contains(out, "..") {
		t.Fatalf("escape pattern must refuse: %q", out)
	}
}

// TestFSAllowlistGates confirms an agent without the fs tools sees none.
func TestFSAllowlistGates(t *testing.T) {
	f, m := newFixture(t, "task_list")
	h := Deps{Agent: m, WS: f.ws, Tasks: f.tasks, Approvals: f.approvals}.Handler()
	for _, name := range toolNames(h) {
		switch name {
		case "read", "list", "glob":
			t.Fatalf("%s served despite absent allowlist", name)
		}
	}
}

func TestFSWriteCreatesFile(t *testing.T) {
	f, m := newFixture(t, "write")
	h := Deps{Agent: m, WS: f.ws, Approvals: f.approvals}.Handler()
	resolve := callAsync(h, "write", `{"path":"api/new.go","content":"package api\n"}`, f)
	if out, isErr := resolve(t); isErr {
		t.Fatalf("write refused: %s", out)
	}
	got, err := os.ReadFile(filepath.Join(memberDir(t, f.ws, "api"), "new.go"))
	if err != nil || string(got) != "package api\n" {
		t.Fatalf("file = %q err = %v", got, err)
	}
}

func TestFSWriteOverwritesFile(t *testing.T) {
	f, m := newFixture(t, "write")
	writeFile(t, memberDir(t, f.ws, "api"), "a.go", "old\n")
	h := Deps{Agent: m, WS: f.ws, Approvals: f.approvals}.Handler()
	resolve := callAsync(h, "write", `{"path":"api/a.go","content":"new\n"}`, f)
	if out, isErr := resolve(t); isErr {
		t.Fatalf("write refused: %s", out)
	}
	got, _ := os.ReadFile(filepath.Join(memberDir(t, f.ws, "api"), "a.go"))
	if string(got) != "new\n" {
		t.Fatalf("file = %q", got)
	}
}

func TestFSWriteDeniedLeavesNoFile(t *testing.T) {
	f, m := newFixture(t, "write")
	h := Deps{Agent: m, WS: f.ws, Approvals: f.approvals}.Handler()
	out, isErr := callDenied(h, t, "write", `{"path":"api/denied.go","content":"x\n"}`, f)
	if !isErr {
		t.Fatalf("denied write must refuse, got %q", out)
	}
	if _, err := os.Stat(filepath.Join(memberDir(t, f.ws, "api"), "denied.go")); !os.IsNotExist(err) {
		t.Fatalf("denied write created a file: %v", err)
	}
}

func TestFSWriteRefusesEscapeBeforeApproval(t *testing.T) {
	f, m := newFixture(t, "write")
	h := Deps{Agent: m, WS: f.ws, Approvals: f.approvals}.Handler()
	// A malformed path is a schema refusal: no approval is parked.
	out, isErr := call(h, t, "write", `{"path":"api/../x","content":"y"}`)
	if !isErr || !strings.Contains(out, "escape") {
		t.Fatalf("escape = %q isErr=%v", out, isErr)
	}
	if len(f.approvals.List()) != 0 {
		t.Fatal("malformed path parked an approval")
	}
}

func TestFSWriteRefusesDirectory(t *testing.T) {
	f, m := newFixture(t, "write")
	h := Deps{Agent: m, WS: f.ws, Approvals: f.approvals}.Handler()
	resolve := callAsync(h, "write", `{"path":"api","content":"y"}`, f)
	if out, isErr := resolve(t); !isErr || !strings.Contains(out, "directory") {
		t.Fatalf("dir write = %q isErr=%v", out, isErr)
	}
}

func TestFSPatchReplacesUnique(t *testing.T) {
	f, m := newFixture(t, "patch")
	writeFile(t, memberDir(t, f.ws, "api"), "a.go", "foo bar baz\n")
	h := Deps{Agent: m, WS: f.ws, Approvals: f.approvals}.Handler()
	resolve := callAsync(h, "patch", `{"path":"api/a.go","old":"bar","new":"qux"}`, f)
	if out, isErr := resolve(t); isErr {
		t.Fatalf("patch refused: %s", out)
	}
	got, _ := os.ReadFile(filepath.Join(memberDir(t, f.ws, "api"), "a.go"))
	if string(got) != "foo qux baz\n" {
		t.Fatalf("file = %q", got)
	}
}

func TestFSPatchRefusesNotFound(t *testing.T) {
	f, m := newFixture(t, "patch")
	writeFile(t, memberDir(t, f.ws, "api"), "a.go", "alpha\n")
	h := Deps{Agent: m, WS: f.ws, Approvals: f.approvals}.Handler()
	resolve := callAsync(h, "patch", `{"path":"api/a.go","old":"missing","new":"x"}`, f)
	if out, isErr := resolve(t); !isErr || !strings.Contains(out, "not found") {
		t.Fatalf("patch = %q isErr=%v, want not-found refusal", out, isErr)
	}
}

func TestFSPatchRefusesAmbiguousUnlessReplaceAll(t *testing.T) {
	f, m := newFixture(t, "patch")
	writeFile(t, memberDir(t, f.ws, "api"), "a.go", "x x x\n")
	h := Deps{Agent: m, WS: f.ws, Approvals: f.approvals}.Handler()

	resolve := callAsync(h, "patch", `{"path":"api/a.go","old":"x","new":"y"}`, f)
	if out, isErr := resolve(t); !isErr || !strings.Contains(out, "3") {
		t.Fatalf("ambiguous = %q isErr=%v, want a count-naming refusal", out, isErr)
	}

	resolve2 := callAsync(h, "patch", `{"path":"api/a.go","old":"x","new":"y","replace_all":true}`, f)
	if out, isErr := resolve2(t); isErr {
		t.Fatalf("replace_all refused: %s", out)
	}
	got, _ := os.ReadFile(filepath.Join(memberDir(t, f.ws, "api"), "a.go"))
	if string(got) != "y y y\n" {
		t.Fatalf("file = %q", got)
	}
}

func TestFSWritePatchServed(t *testing.T) {
	for _, s := range []string{"write", "patch"} {
		if !Serves(s) {
			t.Fatalf("%s is not a served slug", s)
		}
	}
}

// ---- conventions: copyright header on new files (F-042) ----

func TestWriteAddsTheCopyrightHeaderToNewFilesOnly(t *testing.T) {
	f, m := newFixture(t, "write")
	api := memberDir(t, f.ws, "api")
	conv := conventions.Defaults()
	conv.Copyright = conventions.Copyright{Enabled: true, Holder: "Acme Inc", License: "MIT", Year: "2026"}
	h := Deps{Agent: m, WS: f.ws, Approvals: f.approvals, Conventions: conventions.Static(conv)}.Handler()

	resolve := callAsync(h, "write", `{"path":"api/new.go","content":"package api\n"}`, f)
	if out, isErr := resolve(t); isErr {
		t.Fatalf("write refused: %s", out)
	}
	got, _ := os.ReadFile(filepath.Join(api, "new.go"))
	want := "// Copyright (c) 2026 Acme Inc\n// SPDX-License-Identifier: MIT\n\npackage api\n"
	if string(got) != want {
		t.Fatalf("new file =\n%q\nwant\n%q", got, want)
	}

	// An existing file is overwritten exactly as the agent gave it.
	resolve = callAsync(h, "write", `{"path":"api/new.go","content":"package api // v2\n"}`, f)
	if out, isErr := resolve(t); isErr {
		t.Fatalf("overwrite refused: %s", out)
	}
	got, _ = os.ReadFile(filepath.Join(api, "new.go"))
	if string(got) != "package api // v2\n" {
		t.Fatalf("overwrite gained a header: %q", got)
	}

	// Unknown languages and a disabled setting add nothing.
	resolve = callAsync(h, "write", `{"path":"api/notes.md","content":"hi\n"}`, f)
	resolve(t)
	if got, _ := os.ReadFile(filepath.Join(api, "notes.md")); string(got) != "hi\n" {
		t.Fatalf("markdown got a header: %q", got)
	}
	off := conventions.Defaults()
	h2 := Deps{Agent: m, WS: f.ws, Approvals: f.approvals, Conventions: conventions.Static(off)}.Handler()
	resolve = callAsync(h2, "write", `{"path":"api/other.go","content":"package api\n"}`, f)
	resolve(t)
	if got, _ := os.ReadFile(filepath.Join(api, "other.go")); string(got) != "package api\n" {
		t.Fatalf("disabled setting still added a header: %q", got)
	}
}

// These tools run in DHI, outside the sandbox: a link must not lead them out
// of the workspace, and an agent's memory is not a file to read (F-214).
func TestFSToolsStayInTheWorkspace(t *testing.T) {
	f, m := newFixture(t, "read", "list", "glob", "write", "patch",
		"editor_open", "editor_reveal", "editor_propose_edit", "editor_apply_edit", "lsp_hover")
	dir := memberDir(t, f.ws, "api")
	outside := t.TempDir()
	writeFile(t, outside, "id_rsa", "KEY")
	writeFile(t, dir, "real.txt", "fine")
	private := filepath.Join(f.ws.Root, ".dhi", "memory", "agents", "bo")
	if err := os.MkdirAll(private, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, private, "notes.md", "BOSECRET")
	for name, to := range map[string]string{
		"key": filepath.Join(outside, "id_rsa"), "out": outside, "new": filepath.Join(outside, "new"),
		"ctl": filepath.Join(f.ws.Root, ".dhi", "workspace.toml"), "mem": private, "inside": filepath.Join(dir, "real.txt"),
	} {
		if err := os.Symlink(to, filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	h := Deps{Agent: m, WS: f.ws, Approvals: f.approvals, Editor: &fakeEditor{}}.Handler()
	for _, c := range [][2]string{
		{"read", `{"path":"api/key"}`}, {"read", `{"path":"api/out/id_rsa"}`}, {"list", `{"path":"api/out"}`},
		{"read", `{"path":"api/mem/notes.md"}`}, {"read", `{"path":".dhi/memory/agents/bo/notes.md"}`},
		{"list", `{"path":".dhi/memory/agents"}`},
		{"read", `{"path":"api/ctl"}`}, {"write", `{"path":"api/ctl","content":"x"}`}, // the card would name api/ctl
		{"write", `{"path":"api/new","content":"x"}`}, {"write", `{"path":"api/key","content":"x"}`},
		{"patch", `{"path":"api/key","old":"KEY","new":"x"}`},
		{"editor_open", `{"paths":["api/real.txt","api/key"]}`}, {"editor_reveal", `{"path":"api/key"}`},
		{"editor_propose_edit", `{"path":"api/key","old":"KEY","new":"x"}`},
		{"editor_apply_edit", `{"path":"api/key","old":"KEY","new":"x"}`},
		{"lsp_hover", `{"path":"api/key","line":0,"col":0}`},
	} {
		if out, isErr := call(h, t, c[0], c[1]); !isErr {
			t.Errorf("%s %s went through: %s", c[0], c[1], out)
		}
	}
	if out, isErr := call(h, t, "read", `{"path":".dhi/workspace.toml"}`); isErr {
		t.Errorf("a shared DHI file asked for by name: %s", out)
	}
	if out, isErr := call(h, t, "read", `{"path":"api/inside"}`); isErr || out != "fine" {
		t.Errorf("a link inside the workspace must work: %q", out)
	}
	if out, _ := call(h, t, "glob", `{"pattern":"*/*"}`); strings.Contains(out, "id_rsa") || strings.Contains(out, "notes.md") {
		t.Errorf("glob listed %s", out)
	}
	if _, err := os.Stat(filepath.Join(outside, "new")); err == nil {
		t.Error("a file was made outside the workspace")
	}
}

// The human's yes is for the file they saw, not for a link put there since.
func TestWriteAfterASwapIsRefused(t *testing.T) {
	f, m := newFixture(t, "write", "patch")
	dir, outside := memberDir(t, f.ws, "api"), t.TempDir()
	writeFile(t, outside, "a.txt", "KEY")
	h := Deps{Agent: m, WS: f.ws, Approvals: f.approvals}.Handler()
	for i, c := range [][2]string{
		{"write", `{"path":"api/sub%/a.txt","content":"x"}`}, {"patch", `{"path":"api/sub%/a.txt","old":"KEY","new":"x"}`},
	} {
		sub := filepath.Join(dir, "sub"+string(rune('0'+i)))
		if err := os.Mkdir(sub, 0o755); err != nil {
			t.Fatal(err)
		}
		writeFile(t, sub, "a.txt", "KEY")
		type result struct {
			out   string
			isErr bool
		}
		done := make(chan result, 1)
		go func() {
			out, isErr, _ := h.CallTool(context.Background(), c[0], json.RawMessage(strings.ReplaceAll(c[1], "%", string(rune('0'+i)))))
			done <- result{out, isErr}
		}()
		for n := 0; len(f.approvals.List()) == 0 && n < 100; n++ {
			sleepTick()
		}
		if err := os.Rename(sub, sub+"-old"); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(outside, sub); err != nil {
			t.Fatal(err)
		}
		f.approvals.Resolve(f.approvals.List()[0].ID, true)
		if r := <-done; !r.isErr {
			t.Errorf("%s went through after the swap: %s", c[0], r.out)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(outside, "a.txt")); string(b) != "KEY" {
		t.Error("the file outside was changed")
	}
}

type fixedHits []search.Hit

func (h fixedHits) Search(context.Context, string, []string) (<-chan search.Hit, error) {
	ch := make(chan search.Hit, len(h))
	for _, x := range h {
		ch <- x
	}
	close(ch)
	return ch, nil
}

func TestSearchLeavesOutAgentMemory(t *testing.T) {
	f, m := newFixture(t, "workspace_search")
	dhi := filepath.Join(f.ws.Root, ".dhi")
	h := Deps{Agent: m, WS: f.ws, Approvals: f.approvals, Search: fixedHits{
		{Path: filepath.Join(dhi, "memory", "agents", "bo", "notes.md"), Line: 1, Text: "BOSECRET"},
		{Path: filepath.Join(dhi, "project.toml"), Line: 2, Text: "shared"},
	}}.Handler()
	out, isErr := call(h, t, "workspace_search", `{"query":"x"}`)
	if isErr || strings.Contains(out, "BOSECRET") || !strings.Contains(out, "shared") {
		t.Fatalf("search answered %q", out)
	}
}
