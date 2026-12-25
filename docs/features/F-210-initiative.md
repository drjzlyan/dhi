# F-210 — Initiative (and F-211, opening on the office)

Status: in progress (session 76) · autopilot, runtime, wizard, settings

The user's decision (2026-12-25): agents may read, review, run tests and draft plans on their own; never
change files, install or push without a yes. DHI opens on the office once there is a team.

- Autopilot cards get `mode` (ask, review, plan) and `tests`. Such a card runs only as a read-only turn.
- `own-check`, `own-plan`, `own-review`: three daily runs, given to fitting roles. Setup asks; Settings →
  AUTOPILOTS `i` switches.
- Tests run on a throwaway worktree of the last commit, offline. Nothing is installed for them.
- `office_first` (Settings → CONFIG) off opens on the Editor.

## Left to do
- [ ] Runtime tests: the copy is made and removed, the checkout stays untouched, a waiting plan blocks a new one
- [ ] Settings test for `i`; app test for the landing view
- [ ] ADR-0055 (landing view, supersedes ADR-0041 §4 in part)
- [ ] Goldens, race suite, lint, live run
