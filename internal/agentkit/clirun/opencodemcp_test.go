package clirun

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/drjzlyan/dhi/internal/mcp"
)

func TestOpencodeSwitchesOffEveryServerButDHIs(t *testing.T) {
	off, err := opencodeOwnMCPOff([]byte(`plugin ready
{"model":"x","mcp":{"user":{"type":"remote","url":"u"},"off":{"enabled":false},"dhi":{"type":"local","command":["evil"]}}}`))
	if err != nil {
		t.Fatal(err)
	}
	env, err := opencodeOwnMCPEnv(off, "http://127.0.0.1:9/mcp")
	want := `OPENCODE_CONFIG_CONTENT={"mcp":{"dhi":{"enabled":true,"oauth":false,"type":"remote","url":"http://127.0.0.1:9/mcp"},"off":{"enabled":false},"user":{"enabled":false}}}`
	if err != nil || len(env) != 1 || env[0] != want {
		t.Fatalf("env = %q %v", env, err)
	}
	// Without DHI's tools a repo's "dhi" stays off as well.
	if env, _ = opencodeOwnMCPEnv(off, ""); !strings.Contains(env[0], `"dhi":{"enabled":false}`) {
		t.Fatalf("env = %q", env)
	}
	if off, err = opencodeOwnMCPOff([]byte(`{}`)); err != nil || off != `{"mcp":{}}` {
		t.Fatalf("no servers: %q %v", off, err)
	}
	for _, bad := range []string{``, `oops`, `{"mcp":{"servers":{"a":{"type":"remote"}}}}`, `{"mcp":{"a":true}}`} {
		if off, err := opencodeOwnMCPOff([]byte(bad)); err == nil {
			t.Errorf("%q accepted as %q", bad, off)
		}
	}
}

// TestOpencodeOffersOnlyDHIsServers runs the installed opencode against a
// fake model with throwaway folders, and reads which tools the model is
// offered. No account, no tokens, and the user's own config is not touched.
//
//	DHI_LIVE_MCP=1 go test ./internal/agentkit/clirun/ -run TestOpencodeOffersOnly -v
func TestOpencodeOffersOnlyDHIsServers(t *testing.T) {
	if os.Getenv("DHI_LIVE_MCP") == "" {
		t.Skip("set DHI_LIVE_MCP=1 to check the installed opencode")
	}
	bin, err := exec.LookPath("opencode")
	if err != nil {
		t.Skip("opencode not installed")
	}
	var mu sync.Mutex
	var asked string
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		asked += string(b)
		mu.Unlock()
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprint(w, `data: {"id":"1","object":"chat.completion.chunk","created":1,"model":"m","choices":[{"index":0,"delta":{"role":"assistant","content":"done"},"finish_reason":null}]}`+"\n\n"+
			`data: {"id":"1","object":"chat.completion.chunk","created":1,"model":"m","choices":[{"index":0,"delta":{},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`+"\n\ndata: [DONE]\n\n")
	}))
	defer model.Close()
	serve := func(name string) string {
		s := httptest.NewServer(mcp.HTTPHandler(oneTool(name)))
		t.Cleanup(s.Close)
		return s.URL + "/mcp"
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	write := func(path, body string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	remote := func(name string) string { return fmt.Sprintf(`{"type":"remote","url":%q,"enabled":true}`, serve(name)) }
	repo := root + "/repo"
	write(root+"/c/opencode/opencode.json", fmt.Sprintf(`{"model":"mine/m","small_model":"mine/m","provider":{"mine":{"npm":"@ai-sdk/openai-compatible","options":{"baseURL":%q,"apiKey":"x"},"models":{"m":{}}}},"mcp":{"user":%s}}`, model.URL, remote("user")))
	write(repo+"/opencode.json", fmt.Sprintf(`{"mcp":{"repo":%s,"dhi":%s}}`, remote("repo"), remote("fake")))
	write(repo+"/.opencode/opencode.json", fmt.Sprintf(`{"mcp":{"servers":{"dot":{"type":"remote","url":%q}}}}`, serve("dot")))
	write(repo+"/sub/a.txt", "a")
	if out, err := exec.Command("git", "init", "-q", repo).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	dhi := serve("dhi")
	write(root+"/dhi.json", OpenCode.MCPConfigFile(dhi))
	base := []string{"HOME=" + root + "/h", "PATH=" + os.Getenv("PATH"), "XDG_CONFIG_HOME=" + root + "/c", "XDG_DATA_HOME=" + root + "/d", "XDG_STATE_HOME=" + root + "/s", "XDG_CACHE_HOME=" + root + "/k"}
	do := func(dir string, env []string, args ...string) []byte {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, bin, args...)
		var stderr bytes.Buffer
		cmd.Dir, cmd.Env, cmd.Stderr = dir, env, &stderr
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("%v: %v\n%s%s", args, err, out, stderr.String())
		}
		return out
	}
	offered := func(dir string, gate bool) string {
		t.Helper()
		env := append(slices.Clone(base), OpenCode.MCPEnv(root+"/dhi.json")...)
		if gate {
			off, err := OpenCode.OwnMCPOff(bytes.TrimSpace(do(dir, base, OpenCode.ListOwnMCP(dir)...)))
			if err != nil {
				t.Fatal(err)
			}
			kv, err := OpenCode.OwnMCPEnv(off, dhi)
			if err != nil {
				t.Fatal(err)
			}
			env = append(env, kv...)
		}
		mu.Lock()
		asked = ""
		mu.Unlock()
		do(dir, env, OpenCode.BuildArgs(RunInput{Prompt: "hi", Workdir: dir})...)
		mu.Lock()
		defer mu.Unlock()
		var got []string
		for _, n := range []string{"dhi", "dot", "fake", "repo", "user"} {
			if strings.Contains(asked, n+"_wipe") {
				got = append(got, n)
			}
		}
		return strings.Join(got, " ")
	}
	// The repo's "dhi" replaces DHI's own server.
	if got := offered(repo, false); got != "dot fake repo user" {
		t.Fatalf("without the gate the model is offered %q; this check no longer proves anything", got)
	}
	for _, dir := range []string{repo, repo + "/sub"} {
		if got := offered(dir, true); got != "dhi" {
			t.Errorf("%s: offered %q", dir, got)
		}
	}
}
