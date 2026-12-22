# F-194 — What got done, and what to do next

Status: done (session 75) · workspace, editor · builds on F-016, F-074, F-097, F-189

## Problem
CREW showed who is working and went blank when the work was done, which is when you want to know what
came out of it. The answer was spread over the board, the inbox, the trace and the ledger.

## Behaviour
- CREW lists **FINISHED** cards under the agents, newest first: the card, what came of it (ready to
  review, shipped, failed, turn finished), who did it and when. Results since your last visit are
  marked and counted.
- The detail pane is a receipt: what the agent said, runs, cost, tests, PR.
- `enter` does the next useful thing: the review when one is waiting, otherwise the trace.
- The cursor rests on what matters most: a request that waits for you, else the first new result.
- The start page says what is new in one line; `w` opens CREW on it.

## Rules
- Only what the cards record. A run without a reported cost shows no price (ADR-0011).
- A card an agent is working on now is in the crew list, not in FINISHED.
- "New" means since you last had CREW open. The first launch marks nothing new.
- No streaks, scores or nagging: the line disappears once you have looked.

## Acceptance
- [x] Outcomes, order, cost and "new" from fixture cards; a card in progress is left out
- [x] `enter` opens the review or the trace; the resting cursor follows the priority above
- [x] The mark survives a restart and is written off the UI thread
- [x] Start page line appears with new results only
- [x] Goldens wide and narrow; live run
