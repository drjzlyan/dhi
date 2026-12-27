# ADR-0059: The office is the first view

Date: 2026-12-27 · Status: accepted · Supersedes in part: ADR-0041 §4 and ADR-0055 §1 (the Editor is
view 1), ADR-0014 §1 (order of the Workspace sections). F-219.

## Context

DHI opened on the office, but the office was view 2 and the third section in it. The number under your
finger and the first tab said "editor", the screen said "office". The user decided: the crew is the
first window and the first tab.

## Decision

1. **Views:** 1 Workspace, 2 Editor, 3 Ideator, 4 Reviewer, 5 Settings. Only the first two trade places.
2. **Workspace sections:** CREW, INBOX, BOARD, CHANNELS, REPOS. The view starts on CREW.
3. **A view's own number, pressed again, or a click on its open tab, leads to its first screen.** So `1`
   always leads to the office. From another view the number keeps your place.
4. **Where DHI opens is a rule of its own** (`boot.Landing`), not whichever view comes first. Without a
   team, with a queued tour, a blocked start or `office_first = false` it opens on the Editor's start
   page, which has the setup checklist.
5. Code and messages name a view by its id. Its number is worked out where it is shown.

## Consequences

- `1` and `2` swap for people who know the old keys. The tab bar shows the numbers.
- An empty office offers to hire: enter opens the team step.
