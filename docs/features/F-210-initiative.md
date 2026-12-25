# F-210 — Initiative (and F-211, opening on the office)

Status: done (session 76) · autopilot, runtime, wizard, settings

The user's decision (2026-12-25): agents may read, review, run tests and draft plans on their own; never
change files, install or push without a yes. DHI opens on the office once there is a team.

- Autopilot cards get `mode` (ask, review, plan) and `tests`. Such a card runs only as a read-only turn.
- `own-check`, `own-plan`, `own-review`: three daily runs, given to fitting roles. Setup asks; Settings →
  AUTOPILOTS `i` switches.
- Tests run on a throwaway worktree of the last commit, offline. Nothing is installed for them.
- `office_first` (Settings → CONFIG) off opens on the Editor.

- Opening DHI runs what was missed today, once. Before, a daily card whose time had passed waited until
  the next day (F-015 promised the catch-up). Only a launch does this.

## Acceptance
- [x] A read-only card never starts a turn that writes, and is refused without read-only turns
- [x] Tests run in a copy, offline, without repository hooks; the checkout and its edits stay as they are
- [x] Nothing is installed to run tests; the agent says what is missing
- [x] A plan that waits for an answer blocks the next one
- [x] Setup asks once, names the cost, and opens on the earlier answer when run again
- [x] Live run with a stand-in CLI: three runs at launch, a failing test reported, no copy left behind

## Known limits
- Uncommitted work is not tested. Projects that must install dependencies first are not tested.
