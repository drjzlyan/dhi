# F-213 — Memory that sticks

Status: done (session 77) · lessons, runtime · builds on F-068, F-078, F-192

## Problem
- "Remember that…" and "from now on…" were kept only if the model chose to call a tool.
- Near-duplicates merged, so "production listens on 5433" vanished into "staging listens on 5432", and a
  changed preference kept its old wording.
- A preference rarely shares words with the next task, so past the first few it stopped reaching agents.
- Finished work was deleted after 30 days with nothing kept, so an agent forgot it ever did it.

## Behaviour
- A sentence of yours that starts "remember that", "from now on", "going forward", "in future" or "for next time" is stored
  before the turn runs, in your words, for every agent. No model call. The thread says so and where to
  change it. Questions ("do you remember…?") and "remember to…" (this task) are not stored.
- Your words merge only with the same words, and never fade. Your six newest reach every turn, whatever the
  task; older ones when they match. Each shows its date: the newer beats the older, yours beat an agent's.
- Before old finished work is deleted, one dated line (goal, outcome, DHI's check) is filed in the agent's
  journal under the month it happened, where recall finds it. If that line cannot be written, nothing is deleted.
- An agent whose answer leans on an old memory says so, with its date.

## Rules
- DHI still never puts another agent's private memory in a prompt or a tool's answer (F-192).
- Stored secrets are masked before anything is written.
- Only what you typed counts. Scheduled cards and approved plans, which DHI posts in your name, are marked
  (`bus.KindAuto`) and never kept as your words.

## Acceptance
- [x] A remembered sentence reaches the same turn's prompt and another agent's next turn
- [x] Two facts that read alike both stay; a preference reaches unrelated work
- [x] A scheduled card or an approved plan never becomes your preference
- [x] Finished work older than 30 days is still found by recall

## Known limits
- The sandbox gives every agent the whole `.dhi` folder, so an agent's own file tools can open another's
  memory and run files. Seen in the live run; it was so before. Closing it is its own item (ROADMAP).
- A remembered sentence is found by its opening words, in English.
