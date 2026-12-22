# F-192 — Agents recall what matters

Status: done (session 75) · recall, runtime, dhitools, settings · builds on F-045, F-063, F-068, F-078, F-153

## Problem
A prompt carried an agent's four newest journal lines, whatever the task. Older entries went to monthly
archives nothing read again, the middle of long notes was cut, and what the agent did in other threads
was not searchable. An agent that had solved a problem in March solved it again in June.

## Behaviour
- **Every turn:** the two newest journal entries, the notes, and up to five memories that match the
  request and the task's title, each with its date and source.
- **`memory_recall {query, limit}`:** every agent can search everything it knows in one go: journal and
  archives, notes, its past work (episodes), its lessons and the team's knowledge base.
- **Settings → BRAIN, `r`:** ask what an agent would recall, and see exactly what it would get.

## Rules
- Private stays private: an agent reads its own journal, notes, lessons and episodes, plus the shared
  knowledge base and your preferences. Never another agent's.
- One corpus, one scale: TF-IDF scores from different corpora cannot be compared, so everything is
  indexed together. Lexical, not semantic: it matches words, and says "nothing matched" below the floor.
- Newer wins between near-equal matches; near-duplicates collapse to the newest. Dates are shown so the
  agent can tell an old fact from a current one.
- The memory section keeps its budget and its place in the fit order. The current thread's own episode
  is not recalled into itself.
- Indexed once and reused until a file changes (size and mtime). Recalled text is fenced as untrusted.

## Acceptance
- [x] Fixture of 300 entries: recall@5 against the old newest-four behaviour (`TestRecallBeatsNewest`)
- [x] A fact only in an archived month reaches the prompt and the tool
- [x] Another agent's journal, notes, lessons and episodes never appear
- [x] No match, an empty memory and a damaged line each degrade by name
- [x] An unchanged memory is not read twice
