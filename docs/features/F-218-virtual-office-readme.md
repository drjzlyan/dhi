# F-218 — "Your virtual office" on the front page

Status: done (session 79) · README, scripts, branding · builds on F-100, F-208, F-211

## Problem
- The README opened on the setup checklist and never showed the office. The tapes still expected the Editor as the
  first screen, so `make record` filmed the wrong thing.

## Behaviour
- The README opens with the office: people at work, a question answered, a conversation opened.
- `scripts/tapes/office.tape` films it with `scripts/demo/stand-in-claude.sh`, which speaks a coding CLI's stream
  format and calls no model. The README says so under the picture.
- The tagline is "your virtual office" in the app, the installer and the Homebrew formula.
- Found while filming: the line naming who is working ran past the chat into the thread pane. It now names the
  people without what each one does when the column is too narrow.

## Acceptance
- [x] `make record` plays all five flows from the screen DHI opens on today
- [x] No personal data in any frame; nothing is spent on a model
- [x] The working line fits its column at every width (unit test)
