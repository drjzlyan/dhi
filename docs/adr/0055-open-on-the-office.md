# ADR-0055: DHI opens on the office once there is a team; agents start only read-only work

Date: 2026-12-25 · Status: accepted · Supersedes in part: ADR-0041 §4 (the Editor is the first screen).
F-208, F-210, F-211.

## Context

The office (F-208) shows the team at work. ADR-0041 made DHI open on the Editor, so most people would
not see it. Agents also did nothing until asked. The scheduled runs that exist (F-015) are ordinary
turns, which can write. The user decided both points.

## Decision

1. **With a team, DHI opens on the office.** Without one, or with `office_first = false`, it opens on
   the Editor. The Editor stays view 1, and tutorials and first setup start there.
2. **What agents start by themselves is read-only.** They may read, review, get test results and draft a
   plan. Changing files, installing, committing and pushing need a yes. This is enforced by the
   read-only turn (F-144), not asked for in a prompt. A card marked read-only is refused on a runtime
   without such turns.
3. **DHI runs the tests, not the agent.** They run in the sandbox, offline, on a throwaway worktree of
   the last commit under `.dhi/tmp`, without repository hooks. Uncommitted work is not tested.
4. **Setup asks**, and names the cost: three short runs on days DHI is open.

## Consequences

- Projects whose dependencies must be installed first are not tested on their own; the agent says so.
- A plan that still waits for an answer blocks the next one, so approvals do not pile up.
- Schedules the user made before keep working as they did, including ones that write.
