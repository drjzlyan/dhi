# F-212 — Agents with a personality who know themselves

Status: in progress (session 77) · library, starter, teamgen, principal, behavior, runtime, wizard, settings, workspace

The user asked for agents who are "smart, witty and fun to work with", and self-aware.

## Behaviour
- **Voices.** Persona cards gain `humour` (how this one is funny) and `sample` (one line in their voice).
  Four new built-ins: `candid`, `curious`, `dry`, `playful`; the five old ones have both fields too.
- **A team sounds like different people.** Each hire takes a voice nobody on the team has yet, starting
  with those that suit the role. How you like replies no longer gives every hire the same voice; it is
  already in what every agent is told about you.
- **You hear them before you hire.** The team review and the library show the sample line.
- **Your choice.** Setup and Settings → CONFIG have `humour`: `light` (default) or `off`.
- **They know themselves.** Every agent is told its name, role, team, lead and teammates, that it is an
  AI, and that what it remembers is what DHI stored. It is told to disagree once, plainly, then do what
  you decide.
- **Track record.** What DHI recorded: cards worked on and finished, turns that failed and why. The
  office card shows the counts.

## Rules
- Humour goes only to a person, in chat: DHI adds the rule itself, so no card can leave it out. Never in
  code, commits, PRs, task comments, reviews, approval requests or bad news, and never first.
- No humour in plan or review turns, for reviewers, or when another agent or DHI started the turn.
- Every fact about an agent comes from the manifest, the org or the task store. No score is made up.
- Each CLI gets the same text (`TestPromptGoldens`).

## Acceptance
- [ ] Old cards still load; editing a card in Settings keeps every field
- [ ] A default team, and any described team DHI has to fill in, has no repeated voice while one is free
- [ ] The humour rule is absent for reviewers, plan/review turns, agent-started turns and `off`
- [ ] Identity, teammates and record reach the prompt; the record follows who ran, not who is assigned
- [ ] Goldens pin a filled prompt
