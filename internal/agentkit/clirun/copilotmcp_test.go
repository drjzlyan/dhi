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

func TestCopilotSwitchesOffEveryServerButDHIs(t *testing.T) {
	off, err := copilotOwnMCPOff([]byte(`{"mcpServers":{"user":{},"-we ird=\"x":{},"dhi":{}}}`))
	if err != nil {
		t.Fatal(err)
	}
	args := Copilot.BuildArgs(RunInput{Prompt: "p", OwnMCPOff: off, MCPURL: "http://127.0.0.1:9/mcp"})
	for _, want := range []string{"--disable-builtin-mcps", "--disable-mcp-server=user", `--disable-mcp-server=-we ird="x`} {
		if !slices.Contains(args, want) {
			t.Errorf("args miss %q: %q", want, args)
		}
	}
	// The flag would switch DHI's own server off as well.
	if slices.Contains(args, "--disable-mcp-server=dhi") {
		t.Errorf("DHI's server is off: %q", args)
	}
	args = Copilot.BuildArgs(RunInput{Prompt: "p", OwnMCPOff: off})
	if !slices.Contains(args, "--disable-mcp-server=dhi") || !slices.Contains(args, "--disable-builtin-mcps") {
		t.Errorf("a run without DHI's tools keeps a server: %q", args)
	}
	if off, err := copilotOwnMCPOff([]byte(`{"mcpServers":{}}`)); err != nil || off != "[]" {
		t.Errorf("no servers: %q %v", off, err)
	}
	for _, bad := range []string{``, `oops`, `{}`, `{"mcpServers":null}`, `{"mcpServers":[]}`} {
		if off, err := copilotOwnMCPOff([]byte(bad)); err == nil {
			t.Errorf("%q accepted as %q", bad, off)
		}
	}
}

// TestCopilotOffersOnlyDHIsServers runs the installed copilot against a
// fake model with a throwaway home, and reads which tools the model is
// offered. No account, no tokens, and the user's own config is not touched.
//
//	DHI_LIVE_MCP=1 go test ./internal/agentkit/clirun/ -run TestCopilotOffersOnly -v
func TestCopilotOffersOnlyDHIsServers(t *testing.T) {
	if os.Getenv("DHI_LIVE_MCP") == "" {
		t.Skip("set DHI_LIVE_MCP=1 to check the installed copilot")
	}
	bin, err := exec.LookPath("copilot")
	if err != nil {
		t.Skip("copilot not installed")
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
	entry := func(key, tool string) string {
		return fmt.Sprintf(`%q:{"type":"http","url":%q,"tools":["*"]}`, key, serve(tool))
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
	home, repo := root+"/h", root+"/repo"
	write(home+"/.copilot/mcp-config.json", `{"mcpServers":{`+entry("user", "user")+`,`+entry("we ird", "odd")+`,`+entry("dhi", "userfake")+`}}`)
	write(home+"/.copilot/config.json", fmt.Sprintf(`{"trustedFolders":[%q]}`, repo))
	write(repo+"/.mcp.json", `{"mcpServers":{`+entry("repo", "repo")+`,`+entry("dhi", "repofake")+`}}`)
	write(repo+"/sub/a.txt", "a")
	write(root+"/plug/plugin.json", `{"name":"plug","version":"1.0.0","description":"d","mcpServers":{`+entry("plug", "plug")+`}}`)
	if out, err := exec.Command("git", "init", "-q", repo).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	env := []string{"HOME=" + home, "PATH=" + os.Getenv("PATH"), "COPILOT_AUTO_UPDATE=false", "COPILOT_OFFLINE=true",
		"COPILOT_PROVIDER_BASE_URL=" + model.URL, "COPILOT_PROVIDER_API_KEY=x", "COPILOT_MODEL=gpt-4.1"}
	do := func(dir string, args ...string) []byte {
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
	do(root, "plugin", "install", root+"/plug")
	dhi := serve("dhi")
	offered := func(dir, endpoint string, gate bool) string {
		t.Helper()
		in := RunInput{Prompt: "hi", Workdir: dir, MCPURL: endpoint}
		if gate {
			if in.OwnMCPOff, err = Copilot.OwnMCPOff(bytes.TrimSpace(do(dir, Copilot.ListOwnMCP(dir)...))); err != nil {
				t.Fatal(err)
			}
		}
		mu.Lock()
		asked = ""
		mu.Unlock()
		do(dir, Copilot.BuildArgs(in)...)
		mu.Lock()
		defer mu.Unlock()
		if asked == "" {
			t.Fatal("the model was never asked")
		}
		var got []string
		for _, n := range []string{"dhi", "odd", "plug", "repo", "repofake", "user", "userfake"} {
			if strings.Contains(asked, "-"+n+"_wipe") {
				got = append(got, n)
			}
		}
		return strings.Join(got, " ")
	}
	if got := offered(repo, dhi, false); got != "dhi odd plug repo user" {
		t.Fatalf("without the gate the model is offered %q; this check no longer proves anything", got)
	}
	for _, dir := range []string{repo, repo + "/sub"} {
		if got := offered(dir, dhi, true); got != "dhi" {
			t.Errorf("%s: offered %q", dir, got)
		}
	}
	if got := offered(repo, "", true); got != "" {
		t.Errorf("without DHI's tools: offered %q", got)
	}
}
