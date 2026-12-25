# F-209 — Setup from your own words

Status: done (session 76) · wizard, teamgen · builds on F-190, F-207

## Problem
Describing a project drafts the people (F-190), but not what they work with. The integrations step then
shows the same list to everyone, and setup asks what the project is although the project step just did.

## Behaviour
- The draft also proposes integrations, each with a reason, from the official list only (F-207). The
  review shows them under the team; `t` takes them all out or puts them back.
- After hiring, the integrations step lists the proposed ones first, marked "suggested" with the reason.
  `a` adds all of them, one after the other, to the bots they fit. `s` still adds one.
- "Describe a team" from the palette leads to the same step when something was proposed.
- The description starts from the project brief when one was saved, ready to edit.

## Rules
- Nothing is installed without a key press on the integrations step, whatever the reply says.
- A name outside the list is left out and the review says so. An installed one is not proposed.
- One failed install does not stop the others; every failure is named.
- Without a CLI that can draft, the step shows the whole list as before (ADR-0011).

## Not in this feature
- How much agents may start on their own. That stays off until the user decides the limits.

## Acceptance
- [x] Unknown, duplicate and installed integrations in a reply each have a test
- [x] Proposals survive editing and dropping members, and a change in words
- [x] `a` adds each suggested one once; a failure is named and the rest still go in
- [x] Nothing is installed by hiring alone
- [x] The description starts from the saved brief
- [x] Live run with a stand-in CLI
