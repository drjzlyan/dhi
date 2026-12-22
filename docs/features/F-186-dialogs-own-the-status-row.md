# F-186 — Dialogs own the keys, and a task starts from its title

Status: done (M39) · editor, workspace, settings, reviewer, ideator

## Problem
- With a dialog open the status row still offered the keys of the view behind it: "a assign · T take
  it" while typing a task title, "i insert · gd definition" under the trust card. None of them worked,
  and clicking one typed its letter into the form.
- New task asked for a slug first, an identifier nobody has in mind, and refused the title typed there.
  Assignee and team were blank text fields that did not say what they accept.
- The board's assignee picker did not hold the keyboard: a digit or `?` in a name went to the shell.
- An inactive field's value sat one column right of the active one's.

## Behaviour
- While a dialog, card, picker or form is open, a surface reports no view hints; the dialog names its
  keys (ADR-0040: one home per hint). Editor cards count as capturing input, so digits and `?` do not
  switch views behind them.
- The board filter, channel search and reaction bars count as dialogs here: they name their own keys.
- New task: title, then id, assign to, team. The id follows the title until you edit it. Assign to and
  team are choices (`←/→`): nobody, you, each agent; no team, each team.
- Someone outside the roster is still assigned with `a` on the card, where a typed name is accepted.
- Values share one column.

## Acceptance
- [x] Every surface: no view hints under a dialog
- [x] Title only creates a card with a derived id; an edited id is kept; a taken id gets a number
- [x] Assign and team offer the roster and the teams
