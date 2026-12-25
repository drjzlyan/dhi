# F-213 — Memory that sticks

Status: in progress (session 77) · lessons, runtime · builds on F-068, F-078, F-192

## Problem
- "Remember that…" and "from now on…" were kept only if the model chose to call a tool.
- When you changed your mind, the near-duplicate merge kept your old wording.
- Finished work was deleted after 30 days with nothing kept, so an agent forgot it ever did it.

## Behaviour
- A sentence of yours that starts "remember that", "from now on", "going forward", "in future" or "for next time" is stored
  before the turn runs, in your words, for every agent. No model call. The thread says so and where to
  change it. Questions ("do you remember…?") and "remember to…" (this task) are not stored.
- What you say replaces what you said before on the same thing, and never fades.
- Before old finished work is deleted, one dated line (goal, outcome, DHI's check) joins the agent's
  journal, where recall finds it. If that line cannot be written, nothing is deleted.
- An agent whose answer leans on an old memory says so, with its date.

## Rules
- An agent still never reads another's private memory (F-192).
- Stored secrets are masked before anything is written.

## Acceptance
- [ ] A remembered sentence reaches the same turn's prompt and another agent's next turn
- [ ] A changed preference replaces the old one
- [ ] Finished work older than 30 days is still found by recall
