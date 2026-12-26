package sandbox

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Seatbelt wraps command execution in macOS's sandbox-exec (SBPL
// profiles). The profile is deny-by-default with scoped allows derived
// from the root lists, so a wrapped process can only touch DHI-managed
// trees plus the system paths dyld and exec need. Network stays allowed:
// network permission is governed by the policy engine at the tool layer
// (ADR-0006); the OS layer is defense-in-depth against path/process
// escape.
type Seatbelt struct {
	bin          string
	profile      string
	rw           []string
	ro           []string
	allowNetwork bool
	guard        []string // write-denied subtrees inside rw (Guarded)
	reopen       []string // writable again inside a guard
	hide         []string // neither readable nor writable (Hider)
	pin          func() []string
}

// seatbeltSystemDirs are read/exec allows every macOS process needs
// (dyld caches, libSystem, shells, core utils).
var seatbeltSystemDirs = []string{
	"/bin", "/usr/bin", "/sbin", "/usr/sbin", "/usr/lib", "/System",
	"/private/var/db/dyld", "/dev",
}

// NewSeatbelt builds the adapter around a sandbox-exec binary path and
// generates its profile. rw roots are readable+ writable; ro roots are
// readable/executable only. Roots must be absolute and canonical (jail
// roots already are — NewJail canonicalizes them).
func NewSeatbelt(bin string, rw, ro []string) (*Seatbelt, error) {
	return NewSeatbeltNetwork(bin, rw, ro, true)
}

// NewSeatbeltNetwork builds a seatbelt adapter whose profile either
// allows or denies network (F-030 P2: DHI-served children are
// network-denied by default; host agent CLIs keep network).
func NewSeatbeltNetwork(bin string, rw, ro []string, allowNetwork bool) (*Seatbelt, error) {
	if bin == "" {
		return nil, fmt.Errorf("sandbox: seatbelt: empty binary path")
	}
	return newSeatbelt(bin, rw, ro, allowNetwork, nil, nil, nil)
}

func newSeatbelt(bin string, rw, ro []string, allowNetwork bool, guard, reopen, hide []string) (*Seatbelt, error) {
	return Seatbelt{bin: bin, rw: rw, ro: ro, allowNetwork: allowNetwork, guard: guard, reopen: reopen, hide: hide}.build()
}

// build copies s with its profile generated, so a changed copy never
// carries another's rules.
func (s Seatbelt) build() (*Seatbelt, error) {
	p, err := seatbeltProfile(s.rw, s.ro, s.allowNetwork, s.guard, s.reopen, s.hide)
	if err != nil {
		return nil, err
	}
	s.profile = p
	s.rw, s.ro, s.guard = slices.Clone(s.rw), slices.Clone(s.ro), slices.Clone(s.guard)
	s.reopen, s.hide = slices.Clone(s.reopen), slices.Clone(s.hide)
	return &s, nil
}

// command puts argv behind the profile and the paths pinned right now.
func (s *Seatbelt) command(profile string, argv []string) []string {
	if s.pin != nil {
		if ps := s.pin(); len(ps) > 0 {
			var b strings.Builder
			for _, p := range ps {
				b.WriteString(" (literal " + sbplQuote(p) + ")")
			}
			profile += "(deny file-write*" + b.String() + ")\n"
		}
	}
	return append([]string{s.bin, "-p", profile, "--"}, argv...)
}

// WithPinned implements Pinner.
func (s *Seatbelt) WithPinned(list func() []string) (Sandbox, error) {
	c := *s
	c.pin = list
	return c.build()
}

// WrapNetwork implements NetworkPolicy: it re-generates the profile
// with the requested network posture for one invocation.
func (s *Seatbelt) WrapNetwork(argv []string, allow bool) ([]string, error) {
	if len(argv) == 0 {
		return nil, fmt.Errorf("sandbox: empty argv")
	}
	p, err := seatbeltProfile(s.rw, s.ro, allow, s.guard, s.reopen, s.hide)
	if err != nil {
		return nil, err
	}
	return s.command(p, argv), nil
}

// WithExtraRoots implements RootExtender: a new Seatbelt whose profile
// also allows the extra rw roots (merged, deduped). Used by the runtime
// to admit each rostered CLI's state + binary roots (claude lives under
// ~/.local and writes ~/.claude — neither belongs to the workspace jail).
func (s *Seatbelt) WithExtraRoots(rw []string) (Sandbox, error) {
	if len(rw) == 0 {
		return s, nil
	}
	seen := map[string]bool{}
	for _, r := range s.rw {
		seen[r] = true
	}
	merged := append([]string(nil), s.rw...)
	for _, r := range rw {
		if r == "" || seen[r] {
			continue
		}
		seen[r] = true
		merged = append(merged, r)
	}
	c := *s
	c.rw = merged
	return c.build()
}

// WithExtraReadOnly implements ReadOnlyExtender.
func (s *Seatbelt) WithExtraReadOnly(ro []string) (Sandbox, error) {
	if len(ro) == 0 {
		return s, nil
	}
	c := *s
	c.ro = mergeRoots(s.ro, ro)
	return c.build()
}

// mergeRoots appends the new, non-empty roots not already present.
func mergeRoots(have, add []string) []string {
	seen := map[string]bool{}
	out := append([]string(nil), have...)
	for _, r := range have {
		seen[r] = true
	}
	for _, r := range add {
		if r != "" && !seen[r] {
			seen[r] = true
			out = append(out, r)
		}
	}
	return out
}

// WithGuarded implements Guarder: writes under guard are denied even
// inside an rw root, except under reopen (SBPL: the last matching rule
// wins — live-verified).
func (s *Seatbelt) WithGuarded(guard, reopen []string) (Sandbox, error) {
	c := *s
	c.guard, c.reopen = guard, reopen
	return c.build()
}

// WithHidden implements Hider.
func (s *Seatbelt) WithHidden(paths []string) (Sandbox, error) {
	c := *s
	c.hide = paths
	return c.build()
}

// Name implements Sandbox.
func (s *Seatbelt) Name() string { return "seatbelt" }

// Wrap implements Sandbox: `sandbox-exec -p <profile> -- argv…`.
func (s *Seatbelt) Wrap(argv []string) ([]string, error) {
	if len(argv) == 0 {
		return nil, fmt.Errorf("sandbox: empty argv")
	}
	return s.command(s.profile, argv), nil
}

// Profile returns the generated SBPL source (exposed for doctor/tests).
func (s *Seatbelt) Profile() string { return s.profile }

// seatbeltProfile generates the SBPL source. Deny-by-default; every
// allow is scoped to a registered tree or a system path.
func seatbeltProfile(rw, ro []string, allowNetwork bool, guard, reopen, hide []string) (string, error) {
	if len(rw) == 0 {
		return "", fmt.Errorf("sandbox: seatbelt: no rw roots")
	}
	var b strings.Builder
	b.WriteString("(version 1)\n")
	b.WriteString("(deny default)\n")
	// Network posture is explicit (F-030 P2): DHI-served children are
	// denied by default; host agent CLIs pass allowNetwork=true.
	if allowNetwork {
		b.WriteString("(allow network*)\n")
	} else {
		b.WriteString("(deny network*)\n")
	}
	b.WriteString("(allow process-fork)\n")
	// A child may stop what it started (a dev server, a hung test), and
	// nothing outside its own sandbox. Without this every kill fails EPERM
	// and the CLI leaves its background commands running (live, codex).
	b.WriteString("(allow signal (target same-sandbox))\n")
	b.WriteString("(allow sysctl-read)\n")
	b.WriteString("(allow mach-lookup)\n")
	// Reading preferences, managed ones included, goes through cfprefsd's
	// read-only shared memory; codex refuses to start without it ("Failed
	// to synchronize managed preferences", live M32). Read-only: nothing
	// is written.
	b.WriteString("(allow user-preference-read)\n")
	b.WriteString("(allow ipc-posix-shm-read*)\n")

	subpaths := func(roots []string) string {
		var sb strings.Builder
		for _, r := range roots {
			sb.WriteString(` (subpath ` + sbplQuote(r) + `)`)
		}
		return sb.String()
	}
	// Read: rw + ro roots + system dirs. Write: rw roots only.
	b.WriteString("(allow file-read*" + subpaths(rw) + subpaths(ro) + subpaths(seatbeltSystemDirs) + ")\n")
	b.WriteString("(allow file-write*" + subpaths(rw) + ")\n")
	// Device nodes every shell and git touch (F-086, live): a redirect to
	// /dev/null, a terminal, the fd links. Without them `cmd >/dev/null`
	// and git fail EPERM before doing anything.
	b.WriteString(seatbeltDeviceWrites)
	// Guarded subtrees (F-071 hardening): DHI's own control files are
	// written by DHI, never by a wrapped child — deny, then reopen the
	// parts a child legitimately writes. Later rules win.
	if len(guard) > 0 {
		b.WriteString("(deny file-write*" + subpaths(guard) + ")\n")
		var plain, eachDir []string
		for _, r := range reopen {
			if dir, ok := strings.CutSuffix(r, "/*"); ok {
				eachDir = append(eachDir, dir)
			} else {
				plain = append(plain, r)
			}
		}
		if len(plain) > 0 {
			b.WriteString("(allow file-write*" + subpaths(plain) + ")\n")
		}
		// "dir/*" reopens every subdirectory of dir but not the files
		// beside them (task worktrees live next to the card files).
		for _, d := range eachDir {
			b.WriteString(`(allow file-write* (regex #"^` + regexp.QuoteMeta(d) + `/[^/]+/"))` + "\n")
		}
	}
	// Exec: registered trees + system dirs + the developer tools /usr/bin/cc
	// and friends hand off to (a Rust or cgo link runs Xcode's clang).
	b.WriteString("(allow process-exec*" + subpaths(rw) + subpaths(ro) + subpaths(seatbeltSystemDirs) + subpaths(developerDirs()) + ")\n")

	// Host CLIs (claude et al) read the world as the user — bun/node
	// runtimes touch system fonts, timezone data, cert stores, and the
	// CLI's own tool state; enumerating those per-CLI is unbounded and
	// every missed tree aborts the binary cryptically (SIGABRT, no
	// stderr). Reads therefore open to the user's scope, and the
	// credential trees are fenced explicitly (a deny wins over an allow
	// in SBPL). The REAL boundaries stay deny-default: writes are
	// jailed to the workspace + declared roots, and exec only to the
	// admitted trees (F-025/ADR-0012: the CLI runs as the user, the
	// sandbox guards path/process escape).
	b.WriteString("(allow file-read*)\n")
	// Credentials are neither read nor written, even inside a writable
	// tool home (~/.cargo/credentials.toml).
	for _, d := range CredentialPaths() {
		if d != "" {
			b.WriteString(`(deny file-read* file-write* (subpath ` + sbplQuote(d) + `))` + "\n")
		}
	}
	// Hidden paths come last, after the broad read above: the last matching
	// rule wins. Their names stay visible, so a walk over the workspace
	// reports one refused folder instead of failing on a stat.
	for _, h := range hide {
		m := `(subpath ` + sbplQuote(h) + `)`
		if strings.Contains(h, "*") {
			m = `(regex #"^` + strings.ReplaceAll(regexp.QuoteMeta(h), `\*`, `[^/]+`) + `(/|$)")`
		}
		b.WriteString("(deny file-read* file-write* " + m + ")\n(allow file-read-metadata " + m + ")\n")
	}
	return b.String(), nil
}

// developerDirs are Apple's developer tools: the active one xcode-select
// points at, and the Command Line Tools. Read and execute only.
func developerDirs() []string {
	var out []string
	for _, d := range []string{"/var/db/xcode_select_link", "/Library/Developer/CommandLineTools"} {
		if r, err := filepath.EvalSymlinks(d); err == nil {
			out = append(out, r)
		}
	}
	return out
}

// seatbeltDeviceWrites admits writes to the harmless device nodes only.
const seatbeltDeviceWrites = `(allow file-write* (literal "/dev/null") (literal "/dev/zero") (literal "/dev/tty") (literal "/dev/dtracehelper") (regex #"^/dev/fd/") (regex #"^/dev/ttys[0-9]+$") (literal "/dev/ptmx"))
(allow file-ioctl (literal "/dev/null") (literal "/dev/tty") (regex #"^/dev/ttys[0-9]+$") (literal "/dev/dtracehelper"))
`

// CredentialPaths lists the user's credential trees reads may
// never cross, even with broad file-read. Missing dirs are harmless
// (a deny on an absent path never matches). DHI's own secrets and
// grants files are among them (F-088): an agent must not read the
// values DHI injects by name, nor the grants it is held to.
func CredentialPaths() []string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return nil
	}
	cfg := os.Getenv("XDG_CONFIG_HOME")
	if cfg == "" {
		cfg = filepath.Join(home, ".config")
	}
	return []string{
		filepath.Join(home, ".ssh"),
		filepath.Join(home, ".gnupg"),
		filepath.Join(home, ".aws"),
		filepath.Join(home, ".kube"),
		filepath.Join(home, ".config", "gcloud"),
		filepath.Join(home, ".azure"),
		filepath.Join(home, ".netrc"),
		filepath.Join(home, ".git-credentials"),
		filepath.Join(home, ".docker", "config.json"),
		filepath.Join(home, ".cargo", "credentials.toml"),
		filepath.Join(home, ".cargo", "credentials"),
		filepath.Join(home, ".gradle", "gradle.properties"),
		filepath.Join(home, ".local", "share", "keyrings"),
		filepath.Join(cfg, "gh"),
		filepath.Join(cfg, "dhi", "credentials.toml"),
		filepath.Join(cfg, "dhi", "grants.json"),
	}
}

// sbplQuote renders an absolute path as an SBPL string literal.
func sbplQuote(p string) string {
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return `"` + strings.ReplaceAll(strings.ReplaceAll(p, `\`, `\\`), `"`, `\"`) + `"`
}
