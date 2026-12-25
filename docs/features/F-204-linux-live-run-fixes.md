# F-204 — Fixes from the live Linux run

Status: done (session 75) · editor, runtime, clirun · builds on F-064, F-113, F-117, F-144

## Problem
A live run on Linux (Debian 13, bubblewrap, opencode with a fake model) worked end to end and showed three faults.
None of them is specific to Linux.
- The terminal drawer and the crew chat could both hold the keyboard. The status row and the cursor said chat; the
  keys went to the terminal. After an approved install, typed messages vanished into the finished tab.
- `/plan`, `/review` and `/ask` in the Editor's crew sidebar were sent as text. The agent ran a normal turn that
  could write. `/model`, `/fork`, `/new` and `/compact` were sent as text too.
- A CLI that was never run here ended with "exited with an error" although DHI knew the fix.

## Behaviour
- The terminal takes the keyboard from the chat and gives it back when it is left (`focusTerm`, `blurTerm`).
- An install that succeeds gives the keyboard back; a failed one keeps it. A tab whose command exited with status 0
  is marked ✓, any other exited tab ✗.
- In the sidebar the three modes start the read-only turn in a direct message, and are refused by name in a channel,
  as in the Workspace chat. The other four name the Workspace chat.
- A never-run CLI: the final message says to run it once in a terminal. It counts as a sign-in failure, so it is not
  retried and may move to the fallback engine.

## Not covered
- Under bubblewrap an agent's own `git commit` has no author identity: ~/.gitconfig is not in the sandbox. DHI's
  `git_commit` tool is the intended way; it was not run live on Linux here.

## Acceptance
- [x] One owner of the keyboard (`TestTerminalAndChatNeverBothHoldTheKeyboard`)
- [x] Install returns it, ✓ and ✗ (`TestInstallFromChatGivesTheKeyboardBack`)
- [x] Read-only modes in the sidebar (`TestChatModeCommandsAreReadOnly`, `TestChatAskAnswersInTheSidebar`)
- [x] The fix is named (`TestNeverRunCLIEndsWithTheFix`)
