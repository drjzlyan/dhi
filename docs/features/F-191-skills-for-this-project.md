# F-191 — Skills for this project

Status: done (session 75) · assign, settings · builds on F-105, F-107

## Problem
DHI could say which agent fits a skill, not which skill fits the project. Finding one meant knowing its name.

## Behaviour
- Settings → SKILLS opens with **FOR THIS PROJECT**: up to two skills already here that fit an agent and
  nobody has, then up to four catalog plugins, each with who would use it and why ("you depend on
  `@stripe/stripe-js`", "a task mentions it: Move search to Pinecone").
- `enter` gives a skill (the F-107 dialog) or installs a plugin (the F-105 flow: fetched at a commit,
  everything in it shown, then who gets it). `x` never suggests it here again. `v` says why.
- `ctrl+p` → "Recommend skills for this project" lands on the first one.

## Rules
- Deterministic, no model call. A plugin needs a direct dependency, an open task or the stack in its name;
  a shared topic word is not enough. One plugin per product. Language-server plugins are left out: DHI
  runs its own.
- Worked out off the UI thread from the catalog already on disk. Only `f` uses the network.
- Nothing is installed or given to an agent without the existing review.

## Acceptance
- [x] Dependencies, tasks and stack each produce a suggestion with a reason; same input, same output
- [x] Held, all-bots, installed and dismissed items are not suggested
- [x] Opening the section makes no network request
- [x] Giving a skill removes it from the list
- [x] Checked against the real official catalog (316 plugins)
