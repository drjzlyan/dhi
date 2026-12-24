package runtime

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/drjzlyan/dhi/internal/agentkit/bus"
	"github.com/drjzlyan/dhi/internal/sandbox"
)

// ownMCPTimeout bounds the listing: about 25 ms on codex, 0.8 s on opencode.
const ownMCPTimeout = 20 * time.Second

// ownMCPOff asks the CLI which MCP servers it would load by itself and
// renders the override that switches them off (F-197). It runs before every
// spawn, in the run's own folder, environment and sandbox, so it sees what
// the run would. "" for a CLI that needs none.
func (r *Runtime) ownMCPOff(ctx context.Context, e *entry, trigger bus.Message, workdir string) (string, error) {
	if e.cli.ListOwnMCP == nil {
		return "", nil
	}
	argv := append([]string{e.cliPath}, e.cli.ListOwnMCP(workdir)...)
	wrapped, err := r.spawnSandbox(e).Wrap(argv)
	if errors.Is(err, sandbox.ErrHelperMissing) {
		wrapped, err = r.waitForHelper(ctx, e, trigger, argv, nil)
	}
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, ownMCPTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, wrapped[0], wrapped[1:]...)
	cmd.Dir = workdir
	cmd.Env = r.cliEnv(e.cli, e.m.ID, "")
	for _, kv := range e.cli.ListOwnMCPEnv {
		cmd.Env = setEnv(cmd.Env, kv)
	}
	cmd.WaitDelay = time.Second
	stderr := &tailBuffer{max: 400}
	cmd.Stderr = stderr
	out, err := cmd.Output()
	if err != nil {
		if ctx.Err() != nil {
			err = ctx.Err()
		}
		return "", fmt.Errorf("listing them: %w %s", err, stderr.lastLine())
	}
	return e.cli.OwnMCPOff(bytes.TrimSpace(out))
}

// prepareRun makes the folder a CLI with PrepareRun wants for one run. It
// sits in DHI's cache folder, not in the workspace: cursor-agent leaves a
// path over 83 characters for /tmp/.cursor, which the sandbox denies. The
// run's sandbox gets it as an extra root. drop removes it.
func (r *Runtime) prepareRun(e *entry, workdir, endpoint string) (dir string, env []string, drop func(), err error) {
	drop = func() {}
	if e.cli.PrepareRun == nil {
		return "", nil, drop, nil
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", nil, drop, err
	}
	base := filepath.Join(cache, "dhi", "run")
	if err := os.MkdirAll(base, 0o700); err != nil {
		return "", nil, drop, err
	}
	if dir, err = os.MkdirTemp(base, ""); err != nil {
		return "", nil, drop, err
	}
	drop = func() { _ = os.RemoveAll(dir) }
	if env, err = e.cli.PrepareRun(dir, workdir, endpoint); err != nil {
		drop()
		return "", nil, func() {}, err
	}
	return dir, env, drop, nil
}
