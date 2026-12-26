package sandbox

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Bubblewrap wraps command execution in Linux's bwrap (bubblewrap).
// The process starts from fully unshared namespaces, re-binds the
// minimal system tree read-only, and binds DHI-managed trees: rw roots
// writable, ro roots read-only. Network stays shared (policy-engine
// territory, ADR-0006); everything else is namespaced away.
type Bubblewrap struct {
	bin          string
	rw           []string
	ro           []string
	allowNetwork bool
	guard        []string // read-only binds over rw subtrees (Guarded)
	reopen       []string // writable binds inside a guard
	hide         []string // empty read-only mounts over private paths (Hider)
	pin          func() []string
	missing      bool // bwrap was not installed at launch: look it up per spawn
}

// bwrapSystemDirs are re-bound read-only so linked binaries, loaders,
// and /etc lookups keep working inside the namespace.
var bwrapSystemDirs = []string{"/usr", "/bin", "/sbin", "/lib", "/lib64", "/etc"}

// NewBubblewrap builds the adapter around a bwrap binary path. rw roots
// bind writable; ro roots bind read-only. Roots must be absolute.
func NewBubblewrap(bin string, rw, ro []string) (*Bubblewrap, error) {
	return NewBubblewrapNetwork(bin, rw, ro, true)
}

// NewBubblewrapNetwork builds a bubblewrap adapter that either shares
// the network namespace (allow) or unshares it (deny) — F-030 P2.
func NewBubblewrapNetwork(bin string, rw, ro []string, allowNetwork bool) (*Bubblewrap, error) {
	if bin == "" {
		return nil, fmt.Errorf("sandbox: bubblewrap: empty binary path")
	}
	if len(rw) == 0 {
		return nil, fmt.Errorf("sandbox: bubblewrap: no rw roots")
	}
	for _, r := range append(append([]string(nil), rw...), ro...) {
		if len(r) == 0 || r[0] != '/' {
			return nil, fmt.Errorf("sandbox: bubblewrap: root %q is not absolute", r)
		}
	}
	return &Bubblewrap{bin: bin, rw: rw, ro: ro, allowNetwork: allowNetwork}, nil
}

// WithExtraReadOnly implements ReadOnlyExtender: extra read-only binds.
func (b *Bubblewrap) WithExtraReadOnly(ro []string) (Sandbox, error) {
	if len(ro) == 0 {
		return b, nil
	}
	cp := *b
	cp.ro = mergeRoots(b.ro, ro)
	return &cp, nil
}

// WithExtraRoots implements RootExtender: a new Bubblewrap binding the
// extra rw roots on top of the existing set.
func (b *Bubblewrap) WithExtraRoots(rw []string) (Sandbox, error) {
	if len(rw) == 0 {
		return b, nil
	}
	seen := map[string]bool{}
	for _, r := range b.rw {
		seen[r] = true
	}
	merged := append([]string(nil), b.rw...)
	for _, r := range rw {
		if r == "" || seen[r] {
			continue
		}
		seen[r] = true
		merged = append(merged, r)
	}
	nb, err := NewBubblewrapNetwork(b.bin, merged, b.ro, b.allowNetwork)
	if err != nil {
		return nil, err
	}
	nb.guard, nb.reopen, nb.hide, nb.pin, nb.missing = b.guard, b.reopen, b.hide, b.pin, b.missing
	return nb, nil
}

// WithGuarded implements Guarder: guard subtrees are bound read-only on
// top of the rw binds, then reopen subtrees writable again (a later bind
// shadows an earlier one). Paths that do not exist are skipped.
func (b *Bubblewrap) WithGuarded(guard, reopen []string) (Sandbox, error) {
	nb := *b
	nb.guard, nb.reopen = append([]string(nil), guard...), append([]string(nil), reopen...)
	return &nb, nil
}

// WithHidden implements Hider: an empty read-only mount covers each path
// that exists when the command starts.
func (b *Bubblewrap) WithHidden(paths []string) (Sandbox, error) {
	nb := *b
	nb.hide = append([]string(nil), paths...)
	return &nb, nil
}

// WithPinned implements Pinner.
func (b *Bubblewrap) WithPinned(list func() []string) (Sandbox, error) {
	nb := *b
	nb.pin = list
	return &nb, nil
}

// pinArgs mount each pinned path on itself: a mount point cannot be
// renamed or removed. A folder outside the guarded trees comes before them,
// because its mount would cover theirs; the rest comes after.
func (b *Bubblewrap) pinArgs() (early, late []string) {
	if b.pin == nil {
		return nil, nil
	}
	ps := slices.Clone(b.pin())
	slices.Sort(ps) // a folder before what it holds
	var files []string
	for _, p := range slices.Compact(ps) {
		fi, err := os.Lstat(p)
		switch {
		case err != nil || fi.Mode()&os.ModeSymlink != 0:
		case !fi.IsDir():
			files = append(files, "--ro-bind", p, p)
		case slices.ContainsFunc(b.guard, func(g string) bool { return within(g, p) }):
			late = append(late, "--bind", p, p)
		default:
			early = append(early, "--bind", p, p)
		}
	}
	return early, append(late, files...)
}

// hideArgs mount the empty folders. Read-only, so a write fails instead of
// landing in a throwaway one.
func (b *Bubblewrap) hideArgs() []string {
	var out []string
	for _, h := range b.hide {
		paths := []string{h}
		if strings.Contains(h, "*") {
			paths, _ = filepath.Glob(h)
		}
		for _, p := range paths {
			if fi, err := os.Stat(p); err == nil && fi.IsDir() {
				out = append(out, "--tmpfs", p, "--remount-ro", p)
			}
		}
	}
	return out
}

// guardArgs are the bind flags for the guarded subtrees.
func (b *Bubblewrap) guardArgs() []string {
	var out []string
	for _, g := range b.guard {
		if _, err := os.Stat(g); err == nil {
			out = append(out, "--ro-bind", g, g)
		}
	}
	for _, r := range b.reopen {
		paths := []string{r}
		if dir, ok := strings.CutSuffix(r, "/*"); ok {
			// Every existing subdirectory, expanded at wrap time (a task
			// worktree created since the last spawn is bound too).
			paths = nil
			if es, err := os.ReadDir(dir); err == nil {
				for _, e := range es {
					if e.IsDir() {
						paths = append(paths, filepath.Join(dir, e.Name()))
					}
				}
			}
		}
		for _, p := range paths {
			if _, err := os.Stat(p); err == nil {
				out = append(out, "--bind", p, p)
			}
		}
	}
	return out
}

// Name implements Sandbox.
func (b *Bubblewrap) Name() string { return "bubblewrap" }

// Wrap implements Sandbox: bwrap flags then the original argv.
func (b *Bubblewrap) Wrap(argv []string) ([]string, error) {
	return b.args(argv, b.allowNetwork)
}

// args builds the bwrap command line for argv with a network posture.
func (b *Bubblewrap) args(argv []string, allowNetwork bool) ([]string, error) {
	if len(argv) == 0 {
		return nil, fmt.Errorf("sandbox: empty argv")
	}
	bin, err := b.resolveBin()
	if err != nil {
		return nil, err
	}
	net := "--share-net"
	if !allowNetwork {
		net = "--unshare-net"
	}
	out := make([]string, 0, len(argv)+len(b.rw)*2+len(b.ro)*2+len(bwrapSystemDirs)*2+10)
	out = append(out, bin,
		"--unshare-all", net, "--die-with-parent",
		"--dev-bind", "/dev", "/dev",
		"--proc", "/proc",
		"--tmpfs", "/tmp",
	)
	for _, d := range bwrapSystemDirs {
		// -try: a dir the distro lacks (/lib64 on arm64 Debian) is
		// skipped; a plain bind refused every spawn (live, M32).
		out = append(out, "--ro-bind-try", d, d)
	}
	// ro first, rw on top: a writable child of a read-only root (a
	// package cache inside a tool's prefix) must stay writable, and a
	// later bind shadows an earlier one at the same place.
	for _, r := range b.ro {
		out = append(out, "--ro-bind", r, r)
	}
	for _, r := range b.rw {
		out = append(out, "--bind", r, r)
	}
	early, late := b.pinArgs()
	out = append(out, early...)
	out = append(out, b.guardArgs()...)
	out = append(out, late...)
	out = append(out, b.credentialMasks()...)
	out = append(out, b.hideArgs()...)
	// The namespace's own root is a tmpfs holding the mount points: left
	// writable, a write to ~/.bashrc "succeeded" into a throwaway file
	// (live, M36 Linux). Read-only, it fails with EROFS and the agent gets
	// the access card. Binds are their own mounts and keep their mode.
	out = append(out, "--remount-ro", "/")
	return append(out, argv...), nil
}

// credentialMasks hides the credential paths that fall inside a bound
// root (F-088): bubblewrap shows only what is bound, but a CLI state root
// or a grant could cover ~/.config. A directory becomes an empty tmpfs,
// a file /dev/null.
func (b *Bubblewrap) credentialMasks() []string {
	var out []string
	for _, c := range CredentialPaths() {
		inside := false
		for _, r := range append(append([]string(nil), b.ro...), b.rw...) {
			if c == r || strings.HasPrefix(c, r+string(filepath.Separator)) {
				inside = true
				break
			}
		}
		if !inside {
			continue
		}
		fi, err := os.Stat(c)
		switch {
		case err != nil:
			continue
		case fi.IsDir():
			out = append(out, "--tmpfs", c)
		default:
			out = append(out, "--ro-bind", "/dev/null", c)
		}
	}
	return out
}

// ErrHelperMissing says the platform's sandbox helper (bwrap) is not
// installed. Boot does not block on it (ADR-0044): the IDE works, and
// agent spawns fail with the install command until it is present.
var ErrHelperMissing = errors.New("the sandbox helper is not installed")

// resolveBin finds bwrap at spawn time when it was missing at launch, so
// installing it unblocks agents without a restart.
func (b *Bubblewrap) resolveBin() (string, error) {
	if !b.missing {
		return b.bin, nil
	}
	p, err := systemLookPath(b.bin)
	if err != nil {
		return "", fmt.Errorf("agents run inside bubblewrap, which is not installed: %w — install it with your package manager (in the editor, :install bwrap shows the command), then ask again", ErrHelperMissing)
	}
	return p, nil
}

// WrapNetwork implements NetworkPolicy: it binds with the requested
// network posture for one invocation.
func (b *Bubblewrap) WrapNetwork(argv []string, allow bool) ([]string, error) {
	return b.args(argv, allow)
}

// Roots returns copies of the rw/ro root lists (for doctor/tests).
func (b *Bubblewrap) Roots() (rw, ro []string) {
	return append([]string(nil), b.rw...), append([]string(nil), b.ro...)
}
