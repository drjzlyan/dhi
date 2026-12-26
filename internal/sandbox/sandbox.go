package sandbox

import (
	"fmt"
	"path/filepath"
)

// Sandbox is the OS-isolation seam (ADR-0006): adapters wrap command
// execution in platform sandboxes (bubblewrap on Linux, seatbelt on
// macOS). The default Noop adapter changes nothing so core milestones
// stay unblocked while isolation strengthens incrementally.
type Sandbox interface {
	// Name identifies the adapter ("noop", "seatbelt", "bubblewrap").
	Name() string
	// Wrap returns argv to execute for the requested command.
	Wrap(argv []string) ([]string, error)
}

// Noop is the pass-through adapter used until OS adapters land.
type Noop struct{}

// Name implements Sandbox.
func (Noop) Name() string { return "noop" }

// NetworkPolicy is implemented by adapters that can wrap a command with
// an explicit network posture (F-030 P2). Noop cannot deny network, so
// callers must refuse rather than silently allow when it is absent.
type NetworkPolicy interface {
	WrapNetwork(argv []string, allow bool) ([]string, error)
}

// RootExtender is implemented by adapters whose rw roots can grow after
// construction. The agent runtime uses it to admit each rostered CLI's
// state + binary roots before the first spawn (claude lives under
// ~/.local and writes ~/.claude — neither belongs to the workspace
// jail). Adapters without it keep their boot profile unchanged.
type RootExtender interface {
	WithExtraRoots(rw []string) (Sandbox, error)
}

// ReadOnlyExtender is implemented by adapters whose read-and-execute
// roots can grow: a folder of programs the human let an agent run
// (F-087 exec grants), never writable.
type ReadOnlyExtender interface {
	WithExtraReadOnly(ro []string) (Sandbox, error)
}

// Guarder is implemented by adapters that can deny writes to subtrees of
// their rw roots (F-071 hardening: DHI's control files under .dhi/ are
// written only by DHI itself, never by a wrapped agent or tool child).
// A reopen entry "dir/*" reopens each subdirectory of dir but not the
// files beside them.
type Guarder interface {
	WithGuarded(guard, reopen []string) (Sandbox, error)
}

// Hider is implemented by adapters that can make paths unreadable and
// unwritable, whatever else the profile allows (ADR-0056). "*" in a path
// stands for one path element.
type Hider interface {
	WithHidden(paths []string) (Sandbox, error)
}

// Pinner is implemented by adapters that can pin paths: a pinned file cannot
// be changed, and neither a pinned file nor a pinned folder can be renamed,
// removed or replaced. What is in a pinned folder keeps its other rules.
// list runs before each start, so it covers what exists by then.
type Pinner interface {
	WithPinned(list func() []string) (Sandbox, error)
}

// Refuse is a Sandbox that starts nothing: a boundary that could not be
// built must not turn into a wider one (ADR-0011).
type Refuse struct{ Err error }

// Name implements Sandbox.
func (Refuse) Name() string { return "refuse" }

// Wrap implements Sandbox.
func (r Refuse) Wrap([]string) ([]string, error) { return nil, r.Err }

// WrapNetwork implements NetworkPolicy.
func (r Refuse) WrapNetwork([]string, bool) ([]string, error) { return nil, r.Err }

// Wrap implements Sandbox by returning argv unchanged.
func (Noop) Wrap(argv []string) ([]string, error) {
	if len(argv) == 0 {
		return nil, fmt.Errorf("sandbox: empty argv")
	}
	return argv, nil
}

// Guard couples a Jail with a Policy and the active Sandbox adapter;
// it is the single seam agents go through for fs/exec requests.
type Guard struct {
	Jail    *Jail
	Policy  *Policy
	Sandbox Sandbox
}

// NewGuard wires a guard. The Noop default is for tests and explicit
// opt-outs only; production injects the platform adapter via
// runtime.Config.Sandbox (ADR-0011: no silent fallbacks).
func NewGuard(jail *Jail, policy *Policy) *Guard {
	return &Guard{Jail: jail, Policy: policy, Sandbox: Noop{}}
}

// Check evaluates op against absPath: outside the jail denies regardless
// of policy; inside consults the policy relative to the owning root.
func (g *Guard) Check(op Op, absPath string) Decision {
	_, rel, ok := g.Jail.Root(filepath.Clean(absPath))
	if !ok {
		return Decision{Effect: Deny, Reason: "path outside workspace jail"}
	}
	return g.Policy.Evaluate(op, filepath.ToSlash(rel))
}

// Exec returns the wrapped argv after confirming exec is allowed by
// policy (exec rules carry no path scope; they are workspace-wide).
func (g *Guard) Exec(argv []string) ([]string, Decision, error) {
	d := g.Policy.Evaluate(OpExec, "")
	if d.Effect != Allow {
		return nil, d, fmt.Errorf("sandbox: exec denied: %s", d.Reason)
	}
	wrapped, err := g.Sandbox.Wrap(argv)
	return wrapped, d, err
}
