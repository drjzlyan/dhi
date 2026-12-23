package runtime

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"time"

	"github.com/drjzlyan/dhi/internal/agentkit/bus"
	"github.com/drjzlyan/dhi/internal/agentkit/clirun"
	"github.com/drjzlyan/dhi/internal/sandbox"
)

// ownMCPTimeout bounds the listing, which takes about 25 ms.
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
		wrapped, err = r.waitForHelper(ctx, e, trigger, argv)
	}
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, ownMCPTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, wrapped[0], wrapped[1:]...)
	cmd.Dir = workdir
	cmd.Env = r.cliEnv(e.cli, e.m.ID, "")
	for _, kv := range clirun.NoNetworkEnv {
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
