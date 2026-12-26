# F-217 — Agents suggest tools to install

Status: done (session 79) · dhitools, setprop, settings · ADR-0043, ADR-0044 · builds on F-070, F-091, F-110, F-207

## Problem
- An agent that lacked a program or a company's integration could only say so in chat, and you had to find the
  command or the page yourself.

## Behaviour
- `tool_suggest {name, reason}` is served to every agent. It takes a program from `hosttools.Tools` that is missing
  here, or a company in `install.Vendors`. Anything else is refused, with the list of what can be suggested.
- The agent posts the suggestion in its thread, with the exact command, and carries on without the tool.
- Settings → PROPOSALS lists it. `y` shows the command DHI would run now, and enter runs it in your terminal. For an
  integration you choose who gets it, and sign in with the company.
- A failed install stays on the list. `n` is remembered: agents cannot ask for that tool again.

## Acceptance
- [x] Nothing runs before you have seen the command; esc runs nothing
- [x] A look-alike plugin, a shell line and an unknown name are refused
- [x] Every company in `install.Vendors` can be suggested from the live catalog (`DHI_LIVE_INSTALL=1`)
- [x] A real agent suggests one by itself when the work calls for it

## Known limits
- A new integration reaches agents after DHI restarts, as in setup.
