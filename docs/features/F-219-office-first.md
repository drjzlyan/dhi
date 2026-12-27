# F-219 — The office comes first, and shows the way of the work

Status: done (session 80) · app, workspace, tui/office, boot · ADR-0059 · builds on F-208, F-211

## Behaviour
- Workspace is view 1 and CREW its first section. `1` leads to the office from anywhere in it.
- The office has a workflow row: `Ideas 1 → Backlog 3 → Active 2 → Review 1 → Done 2`, with live counts.
  Each stage opens its place. Beside it stands the one next step; `space` or a click leads there:

  | First that is true | Next step | Leads to |
  |---|---|---|
  | somebody asks | Answer Quill | that person and the request |
  | a review is open | Review 1 open change | the Reviewer |
  | a card is in review | Check "…" | the card |
  | a card has nobody | Give "…" to someone | the board, asking who |
  | a card was not started | Start "…" | the card |
  | no open card | Create a task | the new-task form |

- Motion: people start and stop gently and move twice as often per second, sit and breathe, wave when
  they need you. A card that changes lane slides over the task wall; one that is done gets a short cheer.

## Rules
- `space` never answers a request: it only leads to it.
- Two clocks: walking and cards run at 20 frames a second, only while something moves. Typing, blinking
  and the sky keep their pace.
- Cards move on the wall only when a card really changed lane. More than four at once move without a show.
- The row uses the card's spare line; the office needs no larger window. When the buttons wrap or a
  request is long, the row gives way.
- Reduced motion: no walking, no slides, no cheer.

## Acceptance
- [x] Where DHI opens is table-tested, and tried in the app: team, no workspace, small window, setting off, a queued tour
- [x] Next step order, clicks and `space` tested
- [x] Two half steps equal one step; a walk has no jump and no stall
- [x] CPU, 10 s in a 150×44 window: calm 5 % before and after; one agent working 15 % before, 17 % after
