# F-190 — Describe a team

Status: done (session 75) · wizard, starter, runtime · builds on F-045, F-079

## Problem
A team is picked by counting roles. People know what they are building, not how many testers it needs,
and every generated agent has the same generic job.

## Behaviour
- The team step opens on "describe it": say what you are building in your own words; `enter` drafts a
  team. Role counts and ready-made teams stay one `←/→` away, and are all there is without a CLI that
  has a read-only mode (named, ADR-0011).
- The draft names each agent, its role, voice, skills, its **focus** on this project, and why it is there.
- You review before anything is written: `x` drops one, `e` edits name, role, voice and focus,
  `c` asks for a change in words ("add someone for security, one fewer frontend"), `enter` hires them.
- `ctrl+p` → "Describe a team" does the same for a workspace that already has agents.

## Rules
- The model chooses only from this workspace's roles, personas and skills. An unknown role drops the
  member and an unknown skill or persona is replaced or left out; the review says which.
- Tools and sandbox policy come from the role, never from the reply (F-045).
- The focus becomes the agent's own instructions, so the review shows all of it (240 characters at most).
- Names and team slugs avoid every existing and archived agent. Writing is all or nothing (`ApplyAll`).
- One read-only call on the engine you picked: no tools, no session, 90 s at most, `esc` cancels, spend
  recorded under kind `write`. Repo text and the brief go inside the untrusted fence (ADR-0046).

## Acceptance
- [x] Works in a workspace with no agents (runtime test with an empty roster; live)
- [x] An unknown role, persona, skill, a duplicate or taken name, no lead, prose around the JSON and
      broken JSON each have a test
- [x] Nothing is written before `enter`; a failure leaves the draft open with the reason
- [x] Dropping the lead hands the lead to another planner-like member, or to you
- [x] A slow or cancelled draft cannot overwrite a newer one
