# F-188 — Channels, lists and help: the last rough edges

Status: done (M39) · workspace, kit, shell

## Problem
- The composer floated under the last message and moved with every reply.
- A channel opened on its oldest message, and the view stayed there while replies arrived below it.
  Focusing the composer jumped to the oldest message too.
- Selecting a message pushed its author's name two cells right.
- The open channel and the selected inbox row were lit under their text only; other lists light the row.
- `?` listed terminal setup notes first; the keys of the current view started below the fold.
- A narrow channel took y/n for a pending approval without showing the approval.
- At 72 columns the status row dropped every action hint but kept the setup pill.

## Behaviour
- The composer sits on the last row. Messages gather above it, newest nearest.
- A channel opens on the newest message and follows arrivals. Scrolled back, it stays where you are;
  sending a message returns to the newest.
- `j`/`k` scroll through a message taller than the pane before moving on.
- The start page's five actions fit on one row.
- A transcript keeps a fixed two-cell gutter for the cursor.
- The open channel and the selected inbox item are lit across the row.
- A narrow channel shows the pending approval.
- `ctrl+p` lists actions for the current view before places to go.
- `?` starts with "<view> — here", then global keys, then keyboard notes.
- A message too long for the status row is clipped; it used to vanish.
- A droppable status segment yields before the second-to-last action hint does.

## Acceptance
- [x] Composer on the last body row, narrow and wide, empty and full
- [x] A long channel opens on, and follows, the newest message; reading back is not disturbed
- [x] Every line of a reply taller than the pane can be reached
- [x] A narrow channel shows the pending approval with its keys
- [x] The author column does not move with the cursor
- [x] Help opens on the current view's keys
- [x] 72 columns: the board shows at least one action key
