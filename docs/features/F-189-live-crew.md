# F-189 — The crew, live

Status: done (session 75) · workspace, runtime, shell

## Problem
"3 agents working" is all DHI says while agents run. To learn who is on what, how far they are, what it
costs and who waits for you, you open each DM, card and trace in turn. Nothing shows the whole crew.

## Behaviour
A CREW section in the Workspace, one row per agent: waiting on you, then working, then free.

```
 ◆ 1 waiting on you   ⠹ 1 working   today 12 runs · $1.42
 ▌ ◆ sage    needs your answer              ▁▁▁▁▁▁▁▁          1:05
       wants exec go test ./... — to check the fix
   ⠹ forge   Edit api/handlers/users.go     ▁▂▅▇▃▆█▃  $0.31   4:12
   ○ atlas   free · last on csv-export 12m ago
```

- `enter` opens the conversation, `r` the card's trace, `x` stops that one turn, and the usual approval
  keys answer a waiting request in place. A key only answers the request the row last showed; when
  another took its place, the first press says so.
- The cursor follows the agent, not the row number: rows re-sort while you read.
- Wide panes add the agent in full: the request, what was asked, and the trail of its last 12 steps.
- The "N agents working" chip opens it by click; `ctrl+p` has "Live crew".
- The Workspace still opens on the board (your board is the plan; CREW is the moment).

## How
- `internal/agentkit/live` holds the types; the runtime keeps one record per turn, carried in the turn's
  context, so retries, verify rounds and reflection all report into it. In memory only.
- Cost is the turn's own: what the CLI streams, replaced by its final figure per run. CLIs that report
  only at the end show no cost until then. Today's total is the spend ledger, read off the UI thread.
- Once the reply is posted the row says "recording what it learned" and `x` is not offered: stopping
  would do nothing. A queued turn has no process yet, so it is counted, not stoppable.
- The one-second refresh runs only while CREW is drawn; another view ends it.

## Acceptance
- [x] Two agents on one thread show as two rows, and stopping one leaves the other running (race test)
- [x] An approval is answered in the row and the parked call continues; a stale row answers nothing
- [x] A finished turn is gone from the snapshot at once and from the screen at the next tick
- [x] 72 columns keep name, state and elapsed time (golden)
- [x] The refresh starts by any route in, never twice, and stops behind another view
