# ADR-0054: The terminal emulator is charm.land/cvt

Date: 2026-12-25 · Status: accepted · Supersedes point 1 of ADR-0030 (the module only). Serves: F-061.

## Context
`github.com/charmbracelet/x/vt` is deprecated in favour of `charm.land/cvt`, the same library under a new
module path. The deprecation fails lint, so dependency updates could not merge.

## Decision
`internal/vt` imports `charm.land/cvt`. Everything else in ADR-0030 stands: `internal/vt` is still the only
package that imports the emulator.

## Consequences
- No change for users. The app's screens, colours, wide characters, a pager on the alternate screen and
  scrolling were compared before and after, and look the same.
- `github.com/charmbracelet/glamour` is deprecated too (`charm.land/glamour/v2`). Lint accepts it today; it is a
  separate change because v2 is a new major version.
