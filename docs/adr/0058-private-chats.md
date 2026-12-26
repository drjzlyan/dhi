# ADR-0058: Your chat with one agent is private to it

Date: 2026-12-26 · Status: accepted · Supersedes: ADR-0056 where it shares direct messages. F-216.

## Context

Any agent could read your direct messages with another agent, through `channel_read` or the files in `.dhi`.
People expect a direct message to be private.

## Decision

1. An agent reads every group channel, and its own direct messages. `bus.MayRead` is the one rule.
2. `.dhi/channels`, `.dhi/exports` and `.dhi/traces` join the hidden paths of ADR-0056. Group channels too: edits of
   all chats share one file, and `channel_read` serves the groups, threads included.
3. When work that ran in a direct message is handed to another agent, it carries the plan and the test state, not
   your request or the last reply.

## Rejected

- Limiting a team's channel to its members: group chats are open to all agents, as the user decided.

## Consequences

- An agent that needs context from a private chat has to ask, or you say it in a group.
- Shared on purpose, whatever chat it came from: task cards with their run summaries, knowledge, and what you ask DHI
  to remember. Agents may still post to another's direct messages, which is how work is handed over.
- As in ADR-0056: nothing is hidden with the sandbox off, and agents on the same CLI share its session files.
