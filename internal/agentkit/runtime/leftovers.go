package runtime

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/drjzlyan/dhi/internal/agentkit/bus"
)

// A command an agent starts in the background can outlive its run: once its
// shell exits it belongs to init, and no later run may stop it, because each
// run is a sandbox of its own. Everything a run starts inherits its mark, so
// DHI can still find it (F-199). On Linux bubblewrap ends the whole run at
// once and nothing is left.

// leftoverSettle lets a CLI's own helpers finish before they count.
var leftoverSettle = 2 * time.Second

type leftover struct {
	pid  int
	name string
	args []string // the first few; the environment follows them
}

func runMark(runID string) string {
	return fmt.Sprintf("DHI_RUN_ID=%s-%d-%d", runID, os.Getpid(), time.Now().UnixNano())
}

// leftovers lists the live processes that carry mark. macOS hides the
// environment of its own programs (/bin/sleep), so those are missed.
func leftovers(mark string) []leftover {
	if runtime.GOOS != "darwin" {
		return nil
	}
	envs, err := exec.Command("ps", "-Eww", "-axo", "pid=,command=").Output()
	if err != nil {
		return nil
	}
	has := regexp.MustCompile(`(?:^|\s)` + regexp.QuoteMeta(mark) + `(?:\s|$)`)
	var out []leftover
	for _, line := range strings.Split(string(envs), "\n") {
		if !has.MatchString(line) {
			continue
		}
		f := strings.Fields(line)
		if pid, err := strconv.Atoi(f[0]); err == nil && len(f) > 1 {
			out = append(out, leftover{pid, filepath.Base(f[1]), f[2:min(len(f), 4)]})
		}
	}
	return out
}

func stopLeftovers(ls []leftover) {
	for _, l := range ls {
		if p, err := os.FindProcess(l.pid); err == nil {
			_ = p.Kill() // already gone is fine
		}
	}
}

// reportLeftovers runs after a CLI ended by itself. What it left running may
// be wanted (a dev server), so the thread names it and how to stop it. A
// quiet run has no thread to ask: DHI stops it. helper is the CLI's own
// background process (CLI.Helper), which is always stopped.
func (r *Runtime) reportLeftovers(trigger bus.Message, agentID, mark, helper string, quiet bool) {
	if runtime.GOOS != "darwin" {
		return
	}
	r.bg.Add(1)
	go func() {
		defer r.bg.Done()
		first := leftovers(mark)
		if len(first) == 0 {
			return
		}
		for _, l := range first {
			if helper != "" && slices.Contains(l.args, helper) {
				stopLeftovers([]leftover{l})
			}
		}
		time.Sleep(leftoverSettle)
		ls := leftovers(mark)
		if len(ls) == 0 {
			return
		}
		if quiet {
			stopLeftovers(ls)
			return
		}
		var names, pids []string
		for _, l := range ls {
			names = append(names, l.name)
			pids = append(pids, strconv.Itoa(l.pid))
		}
		r.notice(trigger, agentID, "still running after this run: "+strings.Join(names, ", ")+
			". To stop: kill "+strings.Join(pids, " "))
	}()
}
