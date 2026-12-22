# F-189 — The crew, live

Status: proposed · needs your go-ahead · workspace, runtime, shell

## Problem
"3 agents working" is all DHI says while agents run. To learn who is on what, how far they are, what it
costs and who waits for you, you open each DM, card and trace in turn. Nothing shows the whole crew.

## Proposal
A CREW section in the Workspace, one row per agent, busy ones first:

```
 CREW                                                        2 working · 1 waiting on you · $1.42 today
 ● forge   login-timeout   editing api/handlers/users.go      04:12   $0.31   ▂▃▅▂▇
 ◆ sage    rate-limit      asks: run `go test ./...`          01:05   $0.08   y yes · n no · o once
 ○ atlas   idle            last: planned csv-export            12m ago
```

- `enter` opens the conversation, `r` the trace, `x` stops, `y/n/o` answer a waiting approval in place.
- The "N agents working" chip opens it, by click and from `ctrl+p`.
- No sixth view: it is part of the Workspace (ADR-0041).

## How
- The runtime records agent, thread, card, start and last event for each turn, and returns a snapshot
  through an interface passed in from `cmd`. Cost comes from the episode store. Nothing new on disk.
- `x` stops one turn. Today's cancel stops every turn on a thread, so this needs a cancel per turn.
- Elapsed time refreshes once a second only while the section is open, reduced motion included.

## Open question
Where the Workspace opens: the board (today) or CREW while agents are working. Suggested: the board.

## Acceptance
- [ ] Two agents on one thread show as two rows, and stopping one leaves the other running
- [ ] An approval is answered in the row and the turn continues
- [ ] A finished turn leaves the busy group within a second
- [ ] 72 columns keep name, state and elapsed time
