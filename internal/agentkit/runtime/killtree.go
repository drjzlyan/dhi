package runtime

import (
	"os"
	"os/exec"
	"strconv"
	"strings"
)

// killTree kills p and everything it started (F-198). A CLI puts each
// command in its own process group, so killing the CLI alone leaves a dev
// server holding its port. Children are found by parent id before the
// kill; afterwards they belong to init. A command whose own shell already
// exited belongs to init too; leftovers finds those.
func killTree(p *os.Process) error {
	below := descendants(p.Pid)
	err := p.Kill()
	for _, pid := range below {
		if c, ferr := os.FindProcess(pid); ferr == nil {
			_ = c.Kill() // already gone is fine
		}
	}
	return err
}

// descendants lists the processes below pid; none when ps cannot say.
func descendants(pid int) []int {
	out, err := exec.Command("ps", "-axo", "pid=,ppid=").Output()
	if err != nil {
		return nil
	}
	kids := map[int][]int{}
	for _, line := range strings.Split(string(out), "\n") {
		f := strings.Fields(line)
		if len(f) != 2 {
			continue
		}
		c, err1 := strconv.Atoi(f[0])
		parent, err2 := strconv.Atoi(f[1])
		if err1 == nil && err2 == nil {
			kids[parent] = append(kids[parent], c)
		}
	}
	var all []int
	for next := kids[pid]; len(next) > 0; {
		c := next[0]
		next = append(next[1:], kids[c]...)
		all = append(all, c)
	}
	return all
}
