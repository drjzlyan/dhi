# F-208 — The office

Status: done (session 76) · workspace, tui/office, theme · builds on F-189, F-194

## Problem
CREW says what every agent does, as a table. It is accurate and nobody looks at it for long. DHI is
meant to feel like your own office: you should see your people at work and walk up to any of them.

## Behaviour
- CREW opens as a pixel-art office, animated. Every agent has a desk and a face of their own, the same
  one after every restart.
- Where a person is follows from what the agent is doing:

  | The agent | In the office |
  |---|---|
  | runs a turn | types at the desk, code runs over the screen |
  | works in an ideation session | sits at the meeting table |
  | works in a review's channel, or on `/review` | stands at the review screen |
  | records lessons after a reply | is at the bookshelf |
  | waits for your answer | stands at your desk with a hand up |
  | has a request waiting | at the desk, marked `+` |
  | is free | at the desk, ready |

- Agents need no rest: nobody wanders, sleeps or takes a break, and people hurry when they walk.
- Everything is a way in. Click a person for their card: what they do, for how long, at what cost, and
  buttons for Chat, Tasks, Ideate, Pair, Trace and Stop. A request shows its answers there. The task
  wall opens the board, the review screen the Reviewer, the meeting room the Ideator, the bookshelf
  what the crew has learned, your desk the inbox. Every click has a key.
- Pair without an open file asks for the file first, then starts.
- `w` switches to the list and back.

## Rules
- Only real state. A signal DHI does not have is not drawn (ADR-0011).
- A desk belongs to an agent: it does not move when the state changes.
- A room has a fixed number of places; who does not fit works from the own desk.
- More agents than desks: floors, with pgup/pgdn. The rooms are shared by all floors.
- An approval can be answered only while the whole request is on screen (F-189).
- State is never colour alone: place, posture, a mark on the name plate, and the card in words.
- The list shows instead when the terminal is under the office's size or has fewer than 256 colours.
- Reduced motion: no animation, everybody is where they belong at once.
- The clock runs only while the office is drawn, slower while nobody works or walks.

## Acceptance
- [x] State mapping table-tested from live turns and approvals
- [x] People never overlap, whatever the mix of states; desks stay put
- [x] Every row is exactly as wide as asked, 92–240 columns
- [x] Every spot and button reaches its feature, by click and by key
- [x] Text in the office meets WCAG AA in all three themes
- [x] Animation starts, slows and stops as described; reduced motion has none
- [x] Real run with stub CLIs: walk through, clicks, CPU
