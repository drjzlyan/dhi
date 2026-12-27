# STATE — current position

### Session 79 (F-216; branch `private-chats`)

- The user decided: an agent reads group chats and its own direct messages, never another agent's. `bus.MayRead` is the rule; any new way to show chat text to an agent must ask it.
- All of `.dhi/channels`, `exports` and `traces` is hidden from children, so `channel_read` is the only way in. It takes a `thread` now. `episode.Private` keeps a private chat's words out of hand-offs.
- A PR opened from a direct message is reviewed in the team's channel, else `#general` (`prOpened`): in an agent's own chat `targets` wakes only that agent.
- F-217: `tool_suggest` records a `setprop` proposal on layer `install`; `cmd/dhi/toolsuggest.go` resolves names against `hosttools.Tools` and `install.Vendors` only. The command is worked out again when the user says yes, never read from the proposal file.
- F-218: README and tagline say "your virtual office". The demo config picks `cli:claude`, so tapes start in the office; `scripts/demo/stand-in-claude.sh` plays the agents.
- F-219 / ADR-0059 (session 80): Workspace is view 1, CREW its first section, `boot.Landing` decides where DHI opens. `internal/tui/office/motion.go` has two clocks: `StepHalf` (50 ms, only while something moves) and `Step`.
- Next: the older unticked walkthroughs (F-086, F-087, F-090, F-091, F-103, F-182, F-183).

### Session 78 (F-214, F-215; branch `private-memory`)

- PR #44 is merged. `workspace.PrivatePaths` lists what no child may read; add only paths git ignores. `guardWorkspace` applies it, `Workspace.Private` is the check for tools that run inside DHI.
- `dhitools.resolveVPath` returns a `sandbox.Spot`. New file tools must read and write through it, never by name.
- F-215: `gitcore.SettingsPaths` (read-only) and `PinnedPaths` (cannot be swapped) go through `guardWorkspace`. Tested by `TestChildrenCannotReadAgentMemory`; run it on Linux too (`DHI_LIVE_BWRAP=1`, as a non-root user). Sandbox rules go through `sandbox.WithReal` (both names of a linked path).
- CI on Linux now allows user namespaces and sets `DHI_LIVE_BWRAP=1`, so the live bubblewrap tests run or fail.
- v0.7.1 is released (2026-12-26, PR #46): F-214, F-215 and everything merged since v0.7.0. Advisory: GHSA-wpg5-7xm2-h2xc. `release.yml` updated the Homebrew tap by itself for the first time.
- Release gotcha: `release.yml` needs a macOS runner; when GitHub has none, rerun the failed job.
- Next: agents suggest tools to install; then "your virtual office" in the README with new recordings.

### Session 77 (F-212, F-213; branch `personality`)

- `behavior.Self` opens every prompt; it must not name an engine or model (`TestPromptGoldens`). What depends on who asks (`humourBlock`) or changes (`recordBlock`) sits after the cached sections.
- The humour limits are in `principal.HumourRule`, not in the cards. `humourBlock` decides when it applies.
- `starter.Voices` deals personas; a new built-in card must join `allPersonas` (a test checks).
- `lessons.Remember` finds "remember that…"; `SourceHuman` lessons merge only on the same words, never fade, and the six newest ride every turn. Messages DHI posts in the human's name carry `bus.KindAuto`; use `bus.Typed` to ask whether a person wrote one.
- Voices with a real model: `DHI_EVAL=1 DHI_EVAL_MODEL=sonnet go test ./internal/evals -run TestLiveVoices -v` (30 s, read-only). The runtime needs `CLIEnv: os.Environ()` or claude says it is not logged in.
- Open: tool suggestions.

### Session 76 (F-207, F-208; PR #40 `official-integrations`, branch `office` on top of it)

- User asked for official integrations only, open-source readiness, and "your virtual office". No new version until the user asks.
- F-207: `install.Vendors` is the list of companies and hosts; recheck with `DHI_LIVE_VENDORS=1`.
- F-208: `internal/tui/office` is the simulation (pixels, no app knowledge); `workspace/officeview.go` maps live turns to it. CREW's list tests set `office.list = true`. `lookSalt` was picked so the starter names look different.
- F-208 gotcha: anything `View` calls runs ten times a second in the office. File reads belong in `officeWalls` (once a second).
- F-209 (branch `onboarding`, on top of `office`): the team draft also proposes official integrations; `Wizard.followUp` adds the integrations step when a run would end without it. Do not press `a` in a live run without the user: it opens the vendor's login in the browser.
- F-210/F-211 (branch `initiative`, ADR-0055): the user allowed agents to read, review, test and plan alone, never to change files, install or push. `autopilot.Card.Mode` makes a card read-only; `runtime.InitiativeTurn` runs the tests in a throwaway worktree under `.dhi/tmp/check-*`. `launchAutopilots` is the only place that catches up missed cards.
- PR #43 is merged.

### Session 75 (M40 F-189…F-195, branch `m40`; M39 merged as PR #25)

- User asked: merge the fixes, build the recommended features (live crew, team from a description, skill recommendations, Cloudflare-like MCP calling, memory recall) and make the UI something builders come back to.
- F-193: `internal/agentkit/codemode` runs a script in DHI's own binary under another argv[0] (`IsWorker`, first thing in `main`). Any test binary that calls `mcp_execute` needs the same `TestMain`.
- F-193 gotcha: hook runners with `Native` skip hooks the CLI fires itself. The CLI never sees a script's inner calls, so they use `Runner.ForInner()`; without it they bypass plugin hooks. `TestAScriptsCallsPassEveryCheck` guards it.
- F-193: `Bridge.Raw()` returns unfenced replies and is only for codemode. Hook context goes to the agent through `hooks.WithNotes`, so it cannot break JSON a script parses.
- F-192: tests that set `rt.cfg.Memory` after `New` must also set `rt.mem = recallStore(rt.cfg)`.
- F-194: "new" is measured against `.dhi/tmp/crew-seen.json`, fixed while CREW is open.
- Bug found live and fixed: `[`/`]` typed in the composer switched sections (in v0.7.0 too).
- F-196 (follow-up PR after #26 merged; user's yes): read-only turns ask before each MCP call, even with network on `auto`. They ask per tool under `tools.ReadOnlyMCP`, because an "always" remembered for `network` would otherwise answer silently.
- F-203 (branch `open-items`): `ReadOnlyTurn` runs plugin hooks, under the agent's usual exec scope (the turn's own denies exec, which skipped them). Claude's stdin path builds the same flags as argv.
- F-204 (branch `linux-live`): live run in Docker (Debian 13 arm64, opencode 1.19.0, fake model). Bubblewrap install wait, `^x` while waiting, caches, hidden secrets, read-only home, leftovers and the own-MCP gate all hold. Found and fixed: terminal and chat both held the keyboard (`focusTerm`/`blurTerm` are the way in and out now); the sidebar sent /ask, /plan, /review as text, so a normal turn could write; a never-run CLI ended in "exited with an error".
- F-205 (branch `linux-identity`): agents' git under bubblewrap reads `.dhi/hooks/agent-gitconfig` (name and email only, `GIT_CONFIG_GLOBAL`); `.dhi/cache` was read-only in the sandbox although DHI pointed npm and Go there, now in `guardWorkspace`'s reopen list. A stopped opencode run leaves its `mcp-auth` lock; the next run waited 60 s and had none of DHI's tools, so every move into a worktree lost them. DHI's entry now says `oauth: false`. Gotcha: count tools in the request, never trust a fake model's text (it echoes history). Confirmed on macOS too (opencode alone, planted lock). F-206: a run whose CLI never asked for DHI's tools now says so in the thread; not for antigravity, whose start-up was not checked.
- F-197: before each codex spawn DHI runs `codex mcp list --json` in the run's folder and sandbox and switches every server off with one `mcp_servers={…}` override, placed before `mcp_servers.dhi.*` (after it, it wipes DHI's). Gotcha: `codex exec` trusts an unseen folder by itself and then loads the repo's `.codex/config.toml`, but `mcp list` hides those servers, so the list is taken with the folder and its parents trusted. The listing runs with `clirun.NoNetworkEnv`: codex contacts url servers while listing and sends the env values their entry asks for. Claude now gets `--strict-mcp-config` on runs without DHI's tools too. Rerun `DHI_LIVE_MCP=1 go test ./internal/agentkit/clirun -run TestCodexOffersOnly` on a new codex version (no tokens; checked on 0.167.0).
- F-198 (branch `live-run-fixes`, on top of `codex-mcp-gate`): first real task on both real CLIs. Claude finished; codex looped forever because `work_branch` took a card from the thread already on it. `tasks.JoinThread` adds a thread, `BindThread` still moves the card. The other five fixes are in the spec.
- F-199 (branch `codex-open-items`): per-run folder trust for codex; `DHI_RUN_ID` marks what a run starts (`runtime/leftovers.go`). Live gotchas: opencode, cursor and copilot need the real XDG folders, so choose the engine in the demo's agent files instead; a fallback engine can answer for a CLI that is signed out, so read the run log.
- F-200 (branch `opencode-mcp-gate`): opencode's servers go off through `OPENCODE_CONFIG_CONTENT`, built from `opencode debug config`. Rerun `DHI_LIVE_MCP=1 go test ./internal/agentkit/clirun -run OffersOnlyDHIs` on a new version (no tokens; without `-run` the flag also starts tests that use real accounts). opencode's docs describe a newer config shape (`mcp.servers`, `disabled`); 1.19.0 resolves it to the old one, and DHI refuses a shape it does not know.
- Live runs: DHI opens a setup page on first launch and typed text lands in it. Redirect `XDG_CONFIG_HOME` and look at the screen before typing.
- F-201 (branch `copilot-mcp-gate`): copilot's servers go off by name from `copilot mcp list --json`, which matches what a run loads (trusted folder or not).
- F-202 (branch `cursor-mcp-gate`): cursor-agent gets a per-run `CURSOR_DATA_DIR` plus `--plugin-dir`; never pass `--approve-mcps` again (it ignores the switched-off list). Recheck on a new version with `DHI_LIVE_MCP=1 go test ./internal/agentkit/clirun -run TestLiveCursorMCP` (two short turns).
- To repeat the live run: real HOME (the CLIs' logins), throwaway `XDG_CONFIG_HOME`/`XDG_DATA_HOME`, demo workspace, tmux. Always watch `.dhi/agents/<id>/runs`: a loop costs real quota.
- PR #26 was merged with the user's admin override: the macOS CI job never got a runner in four tries. Get a green macOS run before tagging.
- Run live on real claude 2.1.355 and codex 0.167.0 (F-198). Not run live: opencode, cursor-agent, copilot, antigravity, an MCP server over the internet, Linux.


### Session 74 (live review + M39 F-185…F-188, branch `m39` from main)

- User asked: run DHI, find issues and missing features, make it the best agentic IDE. Drove the real binary in tmux (demo workspace, offline `claude` stub, throwaway HOME/XDG) at 150 and 72 columns, dusk, dawn and high-contrast.
- F-185: one agent without an engine makes the whole runtime nil. The reason only reached stderr. `agentkit/crew.Problem` now carries it to the editor, channels, hand-off and tab bar; `ctrl+a` opens the `cli` step. Saving that step relaunches DHI and the crew starts.
- F-186: surfaces return no hints under a dialog. New editor cards must be added to `Model.cardOpen`.
- F-187: `hitMsg`/`searchDoneMsg` carry `searchGen`; `queueLiveSearch` debounces, capped at `liveSearchCap`.
- F-188: `chatPane.docked` keeps the composer on the last row; `placed/seenAt/seenN` make the cursor follow arrivals. `kit.Transcript` marks a cursor only with `Nav`: the Ideator and the crew panel used to mark their first row.
- Next: F-189 (live crew overview) is a spec only; it needs the user's yes.
- Channel `j`/`k` scroll inside a message taller than the pane (`Transcript.Skip`/`Over`).
- Not run live: a real CLI login, an approval or plan card answered end to end, ctrl+k, acting on an inbox item.
- Gates: race tests, vet, gofmt and `make lint` green; five goldens regenerated on purpose.

### Session 73 (PR #19 review + live run, branch `m38`)

- Reviewed PR #19 before merge: CI 4/4 green, `make verify` (race) green, `golangci-lint` 0 issues.
- Live run (real binary, throwaway HOME/XDG, tmux): wizard workspace step, open/edit/`:w` (disk byte-checked), tree `M` marker, git panel stage + commit (commit visible in `git log`), Settings page, Coding-agent step (detection shows "checking…" then all six CLIs, no freeze), quit guard + `d`, clean exit 0. No defects found, so no fix commits.
- Read `93c9c21`'s async closures for state read after return: they capture locals; `m.send` is a callback set at init.
- Seen once, not reproduced in 3 replays (exit 0, lock released): an empty `.dhi/tmp/swap/instance-*.lock` left after quit in a session that also created the workspace mid-run. Harmless: `sweepStaleLocks` removes it on the next launch.
- Gotcha: running copilot `--version` under a fresh HOME makes copilot unpack its package into `~/Library/Caches/copilot` (sandbox only).

### Session 71 (review + F-182 naming templates with AI parts + F-183 CLI detection, branch `m38`; uncommitted)

- User asked: review the existing branch/commit/PR conventions; let users define their own branch, commit (title + body) and PR (title + description) formats from symbols and AI-written parts, consistent on every CLI; then (mid-session) fix onboarding CLI detection (Copilot present but not detected on one machine).
- Review bugs found and fixed (F-182 "Problem"): SampleVars-based validation let unrenderable branch patterns save; `commit.subject` never enforced; `pr.title` only on pr_open; Reviewer PR pushed `review/<id>` regardless of `branch.review`; board PR only for the first member; board commit/push failures silently dropped (`evPingFlash` ignored err); learned PR templates turned braces into parens.
- F-182 (ADR-0052): `conventions/template.go` one language (`{symbol|filter}`, `{ai:hint}`, `{{ }}`), per-field rules, Render/Match/Shape/Prefill/Markers; `commit.body_format`; `described` built-in. Agents fill AI parts via `fill` on git_commit/pr_open/work_branch (refused before approval when missing); humans/pre-turn use `Runtime.WriteSlots` (read-only one-shot on the default agent, ledger kind `write`; refuses CLIs without read-only mode by name). `review.Service.OpenPR` renders title+body for every caller before pushing. Main: `cmd/dhi/naming.go` (`varsForBranch`, `nameTaskBranch`, `writeCommit`). Board commit/attach async; editor COMMIT_EDITMSG draft + async markers.
- F-183: hosttools searches gh's copilot download dir + node manager bins; one tolerant version parser for all adapters (stderr, ANSI, prerelease, non-zero exit); `Registry.DetectAll` keeps found-but-failing binaries; wizard shows "found, but --version failed" with the reason. Live: all six CLIs detected on this machine (copilot 1.0.88 at ~/.local/bin).
- Gates: `make verify` green, `make lint` 0 issues. Goldens regenerated deliberately: settings_conventions(_learn), new prompt_conventions (identical on all six CLIs).
- Not run live: an agent filling a `described` PR via pr_open; WriteSlots against a real CLI; setup on the machine that missed Copilot.
- Known hole (documented, ADR-0052 §5): an agent's own shell `git commit`/`gh pr create` skips the rules on every CLI; guidance forbids it, no commit-msg hook (ADR-0044).
- Review scope: the conventions/git/PR surface was reviewed in depth; the rest of the 479-file m38 diff relied on session 70's audit plus green gates.
- Follow-up fixes after review: ticket-format + slug fallback no longer refuses every commit (`noTicketKey`); `fill` advertised as a list of {key,text} (no open-map schema, Gemini-safe), object form still accepted; board commit prefill stops at the first AI part; `{member}` allowed in branch.task (attach fills it); body-format-only `fill`; work_branch asks for branch parts only when it creates the branch; Provision gets the turn ctx.
- Pre-existing flake fixed: editor tests raced async local-history writes against temp-dir cleanup (failed on clean HEAD under -race); `localhistory.Store.SetSync` + `syncHistory` in editor TestMain. Production stays async.
- Copilot: not reproduced (all six CLIs detected here); fixes cover likely causes. A 0.0.x copilot shows as a different major (red) vs tested 1.0.88.
- README recordings re-made on this tree (all four). M38 had broken three tapes: record.sh now pre-trusts `acme` (trust card ate the editor's typing) and clears `acme/.dhi/tmp/swap` before each tape (editor's killed session opened views on "Unsaved changes found"); settings.tape steps past the new desktop-notifications row; onboarding.tape waits for the detected CLIs (`Wait+Screen /coding CLIs found/`), because enter waits for detection now (F-184). One full `make record` run hung in ffmpeg on the onboarding GIF once; reruns were clean.

### Session 72 (F-184 slow work off the UI thread, branch `m38`; uncommitted, on top of session 71's work)

- User asked: fix the team-step freeze and move anything that impacts the TUI off the UI thread.
- Method: a temporary `DHI_SLOW_LOG` watchdog wrapping `App.Update`/`View` (deleted) over the four tapes, plus a scan of `context.Background()` sites in `internal/tui` and of `cmd/dhi`-injected hooks, plus timings on a clone of this repo (go-git status ~110 ms, stage one file ~130 ms, `Conflicts` ~100 ms, `git worktree add` ~400 ms).
- Converted (F-184 table): wizard team/CLI detection; Settings identity row (was `git config` in View), identity suggestion, skill install; Reviewer `PlanReview`; board attach (all paths; propagations now seeded on the AI-branch path too); editor tree status, panel refresh, stage/unstage, commit, stash, undo-turn, `:task` via just, `:sym`, `:calls` prepare.
- Separate bug fixed: Ideator `requestTurn` cancelled the turn's context on return, so every turn it dispatched died at once (`TestRejectRoutesToAuthor`).
- Kept sync on purpose (bounded/ordered): graph, file log, hunk apply, git config writes, conflict `git add`, `Runtime.Handle`, `term.Start`, format-on-save, non-just `:task`.
- Test helpers: editor `feed` settles background git work (`settleGitPanel`), `awaitTreeGit`, `awaitUndo`; reviewer `planNow`; workspace `awaitAttach`.
- Gates: `make verify` green, `make lint` 0 issues; final watchdog run over the four tapes: no Update/View over 50 ms.
- Not covered: CLI step's `r` doesn't invalidate the detection cache (only an install does) — pre-existing; large-repo timings extrapolated, not measured.

### Session 70 (M38 gap closure with subagents, branch `m38` off `g-a4-oversize-prompt`; not pushed)

- Phases 1–6 of docs/gaps.md are done: 52 gaps this session (F-127…F-176), one commit per gap plus audit-fix commits. `make verify` and `make lint` green on m38; live gopls suite green (`DHI_LIVE_LSP=1 go test -run TestLiveGopls ./internal/tui/surfaces/editor`, gopls 0.24 via brew, user-approved); live evals 13/13 on claude 2.1.311 (F-172), re-run 13/13 on the final tree after the audit fixes; real-binary smoke in tmux (throwaway HOME): wizard workspace, open/edit/:w, clean quit (exit 0, no lock/shim left), session restore on relaunch.
- Final audit (read-only auditors per phase group) found 19 issues (6 + 5 + 8); all fixed in three commits `m38 audit: …` (brief-digest fence F-122, OnRun for every spawn F-164, swap ownership by instance lock F-161, quit shutdown hook F-165, :untrust stops servers F-148, untrusted `just` never runs F-146, chord-key gating `WantsRawKey` F-133/F-167/F-176, visual gg, search buffer hot exit, docs).
- Phase 7 decided (user, 2026-11-05): ADR-0047 accepted (+ boundary rule: per-run config only, never persistent CLI config) → G-C3 F-179; ADR-0048 accepted amended (default fallback written at creation, editable) → G-C5 F-180; ADR-0049 and ADR-0050 rejected → G-C6, G-C10 dropped; ADR-0051 accepted → G-X2 F-181. G-X1 F-177, G-X3 F-178 done. Every gaps.md row is now done or dropped.
- Not run live: claude --settings hook firing (F-179), image flags (F-178), pytest/debugpy (F-177; not installed), :suggest against a real CLI (F-181); copilot resume (classifier-blocked). Gaps left in specs: ADR-0051 doctor row; ghost text end-of-line only.
- `m38` pushed to origin (no PR; CI not run).
- Known limits recorded in specs: visual `g` + anything but a/c/b/g is swallowed (e.g. `vgj`, regression from the audit fix); .editorconfig bare indent_size → spaces; same buffer in two panes shares one cursor; multi-cursor undo collapses cursors; normal-mode `r` not implemented in textbuf.
- Gotchas: agent worktrees in `.claude/worktrees/` (write-site audit skips `.claude`); parallel test load causes timeouts — rerun the package alone.

### Session 69 (Phase 1 review, branch `g-a4-oversize-prompt`, one fix commit on top of the stack)

- Reviewed G-A1…G-A4. Fixed:
  - `untrusted.defuse` lowercased the whole string, then indexed it with `s`'s byte offsets. ẞ and İ change byte length when lowercased, so content could close the fence or panic Wrap (a channel post was enough). It now matches the tag in `s` with an ASCII fold. Added a `FuzzWrap` test.
  - With `native_web = deny` (the default), antigravity refused every spawn that had no IDE-tools mirror. That covered every reflection run (`learn.go`), so agy never learned from a turn. Such spawns now get a deny-only mirror: an empty config body keeps the user's own `mcp_config.json`. The guard also checks `serveSession.webDenied`, not "a directory exists", so switching native_web to deny mid-turn refuses instead of running agy with web on.
  - Imports regrouped (the untrusted/clirun/checkpoint lines had landed in the stdlib group).
- Checked, no change: nothing truncates tool output after `Wrap`; the prompt goldens did not move.
- Next: Phase 2, suggested G-B1.

### Session 68 (G-A4, branch `g-a4-oversize-prompt`, fifth in the stack, on `g-a3-prompt-goldens`)

- G-A4 done (F-126): `Run.Delivery = "stdin"` and a doctor `prompt-size` row per CLI. Chose record-and-report over trimming. Phase 1 is complete; next: Phase 2, suggested G-B1.

### Session 67 (G-A3, branch `g-a3-prompt-goldens`, fourth in the stack, on `g-a2-agents-md`)

- G-A3 done (F-125): `TestPromptGoldens` snapshots the assembled system block and prompt (fresh and compacted); all six adapters assemble the same prompt today. Not in the fixture: memory, KB, lessons, episode. Next gap: G-A4.

### Session 66 (G-A2, branch `g-a2-agents-md`, third in the stack G-A1 → G-C1 → G-A2)

- G-A2 done in code (F-124): `standards.RepoInstructions` + `CLI.ReadsAgentsMD` + prompt section
  `repo-instructions` + Settings preview + doctor row. Canary runs (F-124 table) showed the CLI
  already reads AGENTS.md in its cwd, so no suppression; the gap was the other members' files.
- Not run: live `make eval` (existing fixtures are single-repo; section empty). agy 1.4.12 checked too: reads AGENTS.md, not CLAUDE.md.
- G-C1 decision (user): cursor runs with the doctor warning; `deny` does not refuse it. Next gap: G-A3.

### Session 64 (gap analysis, planning only)

- User asked for a comparison of DHI with Claude Code, opencode and VS Code, including prompt, memory
  and agent engineering. Result: `docs/gaps.md` (tracker) and ROADMAP M38. No code changed.
- Next: pick the first gap (suggested G-A1), set it `in progress` here, write its spec, implement.
  Verified in code: no content-trust fencing (ADR-0022 is install trust only); no adapter passes a
  tool deny flag (`clirun/claude.go:45,53`, `codex.go:79`, `antigravity.go:66`).
- Currently in progress: none. G-A1 done in session 65 (F-122, ADR-0046): `internal/agentkit/untrusted`
  fences tool results and prompt sections; live injection eval waits on G-C7. G-C1 done in code (session 65, branch `g-c1-native-web`, stacked on `g-a1-untrusted-fence`, F-123): `agents.native_web` deny by default; verified live for claude, codex, opencode, copilot (`--excluded-tools`) and antigravity (PreToolUse hook in the per-turn gemini dir). cursor investigated: its 2026.10.12 source approves web fetch/search under `--force` before reading any deny rule, so it is unrestrictable and says why in doctor (`WebDenyWhy`). Open decision: should `native_web = deny` refuse to run a CLI that cannot comply? Two live runs were blocked by the auto-mode classifier (`--allow-all-tools`, `--dangerously-skip-permissions`), so those exact flag combinations are checked by the CLIs' docs and the unit tests only.
- Plan file from this session: `~/.claude/plans/analyse-the-dhi-ide-composed-twilight.md`.

### Session 63 (M37: best-in-class audit, then the fixes, branch `m37`)

- User asked: a complete, user's-eye audit to make DHI best-in-class, then the changes. Audit =
  live tmux run in a sandboxed HOME plus three code audits (editor, agent loop, shell
  robustness). Plan `~/.claude/plans/i-want-dhi-to-dazzling-sky.md`. User chose all of P0–P6,
  approvals on alt+keys, and the default agent answering bare #general posts. ADR-0045; F-115–F-121.
  Commits on `m37`: P0 c582606, P1 1c96d61, P2 c55175d, P3 90d6c21, P4 1172458, P5 c7294b1,
  P6 (this one + docs). Not pushed, no PR, not released.
- **Data loss fixed (P0, F-115):**
  - Saving added a newline at the end of the file on every save; it is now byte-exact and keeps
    CRLF.
  - ctrl+c quit with unsaved buffers; there is now a quit guard (`surfaces.Unsaved`).
  - `:w` overwrote changes made outside DHI; it now checks a hash first (`:w!` and `:e!` decide).
  - Also: a crash with no roster (typed-nil runtime), a crash on clicking a `/` hint, background
    messages going only to the visible view (ADR-0045: now to all), and views left dimmed after
    a switch.
  - **Released as v0.5.1 (2026-11-01, PR #15, tap updated). P1–P6 go out as v0.6.0.**
- P1 (F-116): search enter lands on the hit; completion replaces the prefix and opens as you
  type; UTF-16 LSP columns; rename edits files that aren't open; gd/gR/]d/:diag; LSP starts
  async; Settings tab width, line numbers and scrollback now apply live; plus robustness fixes.
- P2 (F-117): approvals via alt+y/n/a, `/yes` `/no`, and ¥/å in an empty box (letters always
  type); bare #general posts go to `Runtime.DefaultAgent` (human posts only); ctrl+x stop;
  live progress and queue; suggestions reviewed per hunk with no focus steal; reply toasts and
  OSC 9 notices.
- P3 (F-118): keys outside a workspace explain themselves; ctrl+a with no team opens the team
  step; palette names fixed.
- P4 (F-119): tree a/r/d (trash in `.dhi/tmp/trash`), `:` in the tree, `:e`/`:w` with a path,
  ctrl+s, `:42`/`42G`, smart indent and pairs, `V`, `>`/`<`, `.`, search marks, sideways
  scroll, recent files, `:reopen`.
- P5 (F-120): @file/@selection/@problems; ctrl+k inline edit; `:fix`, `f` on a failing test,
  terminal ask; undo an agent's chat turn (`internal/checkpoint`, `.dhi/checkpoints/<member>.git`
  with the member as work tree; the member's .git is never written).
- P6 (F-121): hunk diff and staging, branches, push/pull in a tab, a commit message buffer,
  `:blame`, terminal scrollback and alt+w/alt+r; terminal output routed by stable tab id; the
  git panel scrolls.
- Not run live (needs the user's signed-in CLI): a real agent turn's progress line, ctrl+x, and
  `:undo-turn` after a real turn; LSP gd and rename with gopls (gopls is not installed here;
  covered by the fake server).
- Gotchas:
  - `textbuf.Buffer.Save` checks the file hash. Anything DHI writes outside the buffer must call
    `NoteDisk`/`NoteMoved`.
  - The chat composer's `tab` completes `@words`.
  - Editor messages that start async work go through `m.queue`. The shell drains every
    surface's queued commands after each message.
  - The tests drive terminal tabs by `m.terms[i].id`, not by index.

### Session 62 (M36: the user's system behind an approval boundary, branch `m36`)

- User asked: use the user's configuration without modifying it, drop the hermetic toolchain for
  what top IDEs do (package managers), and make isolation an approval boundary agents cross only
  with permission — the IDE never blocked. Decisions: package-manager installs after approving the
  exact command; git identity written globally and named, or kept to the workspace's repos;
  credentials never reach agents (DHI pushes on approval); package caches writable, everything else
  asks. ADR-0044 supersedes ADR-0005/0009/0036 and the install parts of 0011/0027/0029. Plan
  `~/.claude/plans/all-the-keys-should-playful-hanrahan.md`; F-109–F-114. Commits on `m36`: P0
  b43ce1c, P1 a9c743b, P2 086fc5d, P3 b4a7ea3, P4 0b717d9, P5 8921b16, P6 148d3b3, review fixes (this). Not pushed.
- Environment (F-109): `internal/hostenv` runs `$SHELL -ilc` once (3 s, own session, group kill),
  `hostenv.Apply()` at the top of main; palette "Reload shell environment".
- Tools (F-110): `internal/hosttools` = tool table, per-manager recipes (brew/apt/dnf/pacman/zypper,
  npm/go/rustup/uv; npm only with a writable prefix, checked with access(2)), `Find` also in
  GOBIN/GOPATH/bin, ~/.cargo/bin, ~/.local/bin; `Verify` for macOS's java stub. Editor card
  (`:lsp install`, missing rg on search, missing dlv, `:install <tool>`) runs the command in a
  drawer tab; the session now reaps and keeps the exit code. Wizard installs via tea.ExecProcess.
- No toolchain (F-111): package, bootstrap screen, relaunch gate, pin scripts/workflows deleted.
  Boot blocks only on broken workspace/settings. Repair `legacy-toolchain` deletes
  ~/.local/share/dhi/toolchain on yes (817 MB here; not applied). Verify's project toolchains are
  named with the install command, never downloaded. MCP servers' HOME is `.dhi/mcp-home`.
- Git (F-112): `gitcore.ResolveRunner(look, env)` = user's git + GIT_TERMINAL_PROMPT=0, detached
  from the tty (ssh can't prompt over the TUI); `gitcore.SetNetwork` routes clone/fetch/push/CloneAt
  through it (live SSH clone with the user's keys worked). gh token push auth removed. Identity:
  enter = ~/.gitconfig, w = this workspace's repos (setup state `local_identity` + repair for new
  members). Kept deliberately: loose default-ref copies and the cursor `info/exclude` line.
- Boundary (F-113): run/verify always wrapped; caches rw and PATH prefixes ro+exec
  (`sandbox.PackageCaches/ExecRoots`, live: sandboxed `go build` with Homebrew go works); more
  credential files fenced; denial cards for ~ files, programs, EROFS; network grants work;
  `git_push` tool (card "push x to origin (url)") and in the coding roles; missing bwrap → warning,
  spawns name `:install bwrap`, picks bwrap up without restart; `cmd/dhi/writes_audit_test.go`.
- Doctor/setup/docs (F-114): host/environment, installers, git/rg/gh, other tools, old toolchain,
  git/access (identity origin, helpers, ssh-agent key count); setup "tools" step (catch-up while a
  core tool is missing); README "What DHI changes on your machine"; AGENTS.md rule 5.
- After review: ~/.cargo and ~/.gradle writable (credentials fenced for writes too), ~/.rustup and
  Xcode/CLT exec roots — sandboxed cargo test and gradle build pass live; loose default-ref copies
  only under bubblewrap.
- Gotchas: seatbelt matches canonical paths (a workspace under /tmp needs /private/tmp); a
  workspace in a symlinked dir would hit the same (pre-existing). Write/exec grants do not reach
  `run` yet (they reach the CLI's sandbox).
- Follow-up (same session): grants reach `run`; agent spawns and `run` read the env per call (PATH
  exec roots too); the tools step is always on the checklist (Settings → SETUP); recipes drop sudo as
  root; bwrap's root is read-only (a ~/.bashrc write had "succeeded" into tmpfs). Linux checked live
  in Docker (Debian arm64): no-bwrap boot, doctor, `:install bwrap` → apt in a tab, ~/.bashrc card,
  caches, ~/.ssh hidden. SSH push auth checked with `git push --dry-run` through DHI's runner
  (nothing published).
- Then (user: "fix all the issues"): caches the user does not have go to `.dhi/cache`; a turn
  without bwrap waits (thread notice + editor install card via EditorRequest "install") and
  continues once installed; cursor's exclude line asks once (scope `git-exclude:<file>`); the
  packed-only default-ref copy is the asking `default-ref/<member>` repair (bubblewrap only).
- A CLI whose state folder does not exist yet (never run/signed in) is named before spawning under
  bubblewrap ("run `claude` once in a terminal to sign in"); DHI does not create it.
- The waiting/cache paths were re-run live in Docker in F-204.

### Session 61 (M35: every keyboard, paste & copy, standard skills + MCP, sign-in, re-runnable setup, branch `m35`)

- User asked: every key working on Mac and PC keyboards, copy/paste and basic editing, whether secret
  input reaches the environment without entering the model's context, official Atlassian/Slack/Zoom
  integrations with login only (no OAuth apps), skills in the widely used standard (no DHI formats),
  DHI deciding which bots get a skill or MCP server (or all bots), no DHI packs, and re-runnable
  onboarding. Plan `~/.claude/plans/all-the-keys-should-playful-hanrahan.md`; ADR-0042, ADR-0043;
  F-101–F-108. Commits on `m35`: P0 0204d1f, P1 b2b69f6, P2 d46e187, P3 48d7959, P4 55e0d30,
  P5+P7 ed321f4, P6 3a6a9e1, P8 9334901, live fixes ee48c0f. Not pushed, no PR, not released.
- Keys (F-101): `kit.NormalizeKey` at the shell chokepoint maps US Option characters (`¡™£…`) to
  alt+digit outside text, ESC b/f to alt+←/→; a focused terminal gets raw keys and keeps readline's
  ctrl+a/j/y; remaps never reach the palette/help; ⌥ in hints on darwin (`kit.MacKeys`).
- Editing (F-102): `kit.EditText` is the one editing core (word motion, ctrl+w/u/k, alt+backspace,
  rune-safe, paste). Composers and forms have a cursor and undo; filters/prompts use
  `EditQuery`/`EditRunes`. Buffer: `/ ? n N *`, `gg`, ctrl+d/u, pgup/pgdown, insert-mode line keys.
- Paste/copy (F-103): `tea.PasteMsg` → one `paste:` key to whatever has focus, never a binding.
  `kit.Copy` = OSC 52 + `toolchain.CopyToClipboard` (pbcopy/wl-copy/xclip, ADR-0042). Copy: yank,
  `Y` on chat messages and traces, palette Copy file path, terminal OSC 52. Select mode turns mouse
  capture off. Buffer click-to-cursor not done.
- Secrets (F-104): the flow already kept values out of the model; fixed MCP lookups to go
  workspace-first, plain values into `[settings]` (repair `credential-kinds`), label `‹secret:NAME›`,
  editor chat collects a missing secret masked. Rule: assigning a server grants its declared vars.
- Standards (F-105, ADR-0043): skills are SKILL.md folders (`internal/agentkit/skills`, lenient per
  the agentskills.io client guide), discovered from builtin (materialized to the cache), yours,
  `~/.agents/skills`, members' `.agents/.claude/skills`, `.dhi/skills`. Prompts carry an
  `<available_skills>` catalog; `skill_activate` and `skill_run {skill, script}` for assigned skills.
  MCP: `mcpServers` JSON (`.dhi/mcp.json`, `<config>/dhi/mcp.json`, members' `.mcp.json`).
  `internal/agentkit/install`: Preview → Apply, plugins and marketplaces in the vendor format,
  `installed.toml` lock, scripts non-executable until allowed. Packs, registry, signing,
  marketplace and catalog deleted; repairs migrate old cards/skills and swap the community
  Atlassian/Slack servers for the official ones.
- Sign-in (F-106): `internal/mcp/oauth.go` (RFC 9728/8414/7591, PKCE, loopback, paste-back, refresh,
  revoke). Tokens are secrets `MCP_OAUTH_<hash>`. Discovery checked live for Atlassian, Slack,
  Linear, Notion. Zoom's official plugin takes a token via `${VAR}` (no login path exists).
- Assign (F-107): `internal/agentkit/assign` recommends by role/topic with reasons; all-bots is a
  policy in `installed.toml` merged at run time (`runtime.Config.AllBots`).
- Setup (F-108): Settings → SETUP, re-runs prefilled (`CanRerun`, `LoadBrief`), esc on a re-run keeps
  ✓, start page keeps "c change a step".
- Live (tmux, sandboxed XDG_CONFIG_HOME/HOME): Option+5 bytes switch views; bracketed paste into the
  install dialog; local install with gated scripts; official marketplace (315 plugins); Slack plugin
  preview (10 skills + mcp.slack.com). Found and fixed: CloneAt argument order (every git install
  failed), stale library snapshot after install, list overflow/scrolling, a long flash blanking the
  status row, MCP servers read once at launch.
- Not done / open:
  - Real sign-ins need the user's accounts (Atlassian, Slack); not run. Installing from Settings
    opens the browser at once.
  - F-099 suite not rerun (no fixture assigns a skill, prompts unchanged). Skill loading checked live
    with the new `DHI_EVAL_SKILL`/`DHI_EVAL_ARM` knobs: with the client guide's wording the agent
    skipped the skill; a firmer catalog instruction got it read first (F-105 table).
  - Manual Terminal.app/iTerm2 checks (Option on/off, cmd+v, select mode) are the user's.
  - (Done after the report: buffer click/drag and the clickable wizard step bar — see below.)
- After review: the skill-file repair also renames the skill in agent manifests; setup's plugin
  install assigns only the servers (a plugin's skills wait in SKILLS); README narrowed (scripts are
  gated for skills DHI installs, not ones found in ~/.agents or a repo).
- Follow-up (same session): a click in a buffer places the cursor and a drag selects (`bufGeom`
  recorded by the render; app routes MouseMotion/MouseRelease as Drag/Release). The wizard's step
  bar is clickable (zones found in the rendered frame; gates now get clicks) and windows around the
  current step instead of collapsing to "2/10". Both checked live in tmux with SGR mouse sequences.
- Gotchas:
  - `gitcore.CloneAt(ctx, url, ref, dst)` — same order as `install.Fetcher`.
  - Settings caches the library; call `m.reloadLib()` after any skill write.
  - A live run with the real HOME lists every skill in `~/.agents/skills` (the user has ~200).
  - `padTo` now counts runes; goldens with `·`/`…` shifted by alignment only.

### Session 60 (M34: one identity, Editor first, setup as a checklist, branch `m34-ux`)

- User asked for real UI components with brand colors, the Editor as the first screen, and more
  interactive onboarding. Their decisions: one new DHI identity, kept the same in every view; Editor + a guided
  checklist (no wizard gate); full phased milestone; README recordings via VHS
  (`brew install vhs`, the user installs it). Plan `~/.claude/plans/hidden-cooking-dove.md`; ADR-0041; F-095–F-100.
  Session-59 work committed on main first (3a5e55b, the eval baseline for P6).
- P1 (F-095): palette dhi-dusk/dhi-dawn/high-contrast (saffron primary, indigo secondary,
  teal/lotus); retired names load via `settings.CanonicalTheme`. `SurfaceAccent/Text` return the
  focus color in every view. Component roles: `theme.Button(variant…)`, `SolidFill`, `Input`,
  `InputEdge`, `Placeholder`, `CardStripe/Title/Text`, `Badge(kind)`, `Link`; tokens `BgInput`,
  `BgCard`. ΔE00 test keeps brand and semantic hues apart. `go run ./scripts/palette <theme>` is a
  component gallery (pipe through freeze for a PNG).
- P2 (F-096): `kit.Button` (variant/focused/disabled, same width as before), `kit.Input`,
  `Checkbox/Radio/Toggle` (`‹choice›`), `kit.Badge`, `kit.Card`, `kit.Checklist`. Form rows are input
  wells: the `▎` edge replaces the old leading space, so geometry is unchanged.
- P3 (F-097): registry order Editor, Workspace, … Editor start page (`editor.WithStart`); welcome card
  removed. `alt+1..9` switch views from anywhere. `surfaces.AltDigitTaker` lets a focused
  terminal keep them. App: `OpenNewTask`, `StartLesson`, `QueueGate` (a gate started from a key or
  click; drained in `drainSurfaceCmd`), `Toast`.
- P4 (F-098): `wizard.Checklist` (per-step records; finished-but-unrecorded steps count as SKIPPED,
  never done, except catch-up steps that apply). `wizard.Single` runs one step; it never sets
  Finished, and relaunches on `env.Changed` (a CLI install sets it too). No auto-run or catch-up
  gate. `setup.ShouldAutoRun` removed. main caches the checklist and refreshes it after each
  step. `app.SetSetup(items, run)`: "setup N/M" pill (`StatusSegment.Drop/Key`), "Continue setup",
  and one "Set up: <title>" palette entry per step.
- Gotchas:
  - Live runs with a sandboxed HOME need the real `XDG_DATA_HOME`, or launch offers the 1.1 GB
    toolchain download.
  - Agent activity already shows in the tab bar on every view (`activityChip`). P6 restyles it; it
    does not add a pill.
  - Status-row clicks and palette commands must drain `queuedGate` (`takeQueuedGate`).
  - Goldens are ANSI-stripped, so palette changes don't touch them; glyph and text changes do.
- Done since: P5 (07d93bd); P6 tags + numbered rules (579e4ac), approval consequences + busy badge
  (4779cc2), finish contract merged after the live evals (F-099 has the table: 8/8 each, cost within
  noise); P7 live checks (dawn 72×30, high contrast 120×36, every shot); P8 recordings in
  docs/assets/recordings plus `make record`. The README PNGs are gone.
- Found live and fixed: plain text took the terminal's default fg (unreadable with dhi-dawn on a
  dark terminal). The shell now sets OSC 10 and restyles every line with theme Text
  (`App.View`); settings rows also restyle their values.
- Gotchas:
  - VHS: quote `Output` paths; there is no `Alt+<digit>`, so tapes use esc + digit.
  - record.sh runs vhs in $WORK, so DHI_REC_OUT is made absolute.
  - `DHI_REC_KEEP=1` keeps the work dir, including the per-flow .txt captures.
  - In zsh, `set -- $spec` does not split, so pass shot arguments explicitly.
  - `alt+N` was checked live with tmux M-2 from a focused buffer. macOS Terminal and iTerm2 only
    send it as alt with "Option as Meta" (otherwise ¡™£…); ctrl+p → Go to always works. Help says so.
  - Bubble Tea resets the OSC 10/11 colors on exit, so `v.ForegroundColor` is safe.
- Released: `m34-ux` fast-forwarded onto main (d854384), CI green, tagged **v0.5.0** (Latest,
  2026-10-20). Homebrew tap updated by hand ("dhi 0.5.0"; formula sha256s checked against checksums.txt).

### Session 59 (M31 live checks, on `main`)

- Closed the last M31 item, both checks run live in tmux. Identity write: a sandboxed HOME with no
  `.gitconfig` got the confirmed name and email. Lead interview: Settings → PROJECT → `i` → atlas
  in #atlas-team → three `project_update` proposals → `y` wrote each field. Real Claude CLI with
  the user's HOME; only DHI's config (XDG_CONFIG_HOME) was sandboxed. Details in F-080/F-083 "Live".
- Fixed from the live runs:
  - `textbuf.Undo/Redo` now bump `seq`. The syntax highlighter and git gutter cache on it, so the
    editor kept showing the pre-undo lines; the buffer itself was correct.
  - The PROPOSALS dialog wraps long values (`SettingProposal.lines(w)`, `displayText()`).
  - Proposal mentions trim the rationale's own period (`sentence`).
  - The Settings CONFIG hint "h back" is now "h/l cycle": `h` steps the value back, it does not go
    back to the rail. Sections switch with `[`/`]`.
  - `clirun.Registry.Detect` runs the version checks in parallel (about 2.5s before). The setup
    env caches the result for the CLI and team steps and drops the cache after an install.
  - The team step wraps the "coding CLIs found" line.
- Gotchas found driving the UI: `1`–`5` don't switch views from the editor (normal mode keeps
  them), so use ctrl+p → "Go to Workspace". In the chat pane, `tab` toggles rail focus only when
  the pane is wide enough, otherwise the shell cycles views; `,`/`.` switch channels.
- "◆ N waiting" counts unread @mentions too, so it stays after proposals are approved until the
  channel is read. That is the intended behaviour, not a bug.

### Session 58 (onboarding hardening, F-094, on `main`, uncommitted)

- User asked that skipped setup steps never break onboarding, and that the workspace step let them
  pick member repos instead of adding all of them.
- Workspace step: when it finds more than one repo it shows a picker with nothing selected (space/x
  toggles, a selects all, l chooses later). Follow-up from the user: enter with nothing selected
  takes the default (every repo); `l` skips the step and creates nothing, because a workspace
  cannot load with zero members. The step keys reach the status row through an optional `Keys()`
  on a step, merged in `Model.keys()`. The list shows 10 rows at a time (`kit.Scroller`). Checked
  live in tmux with 30 repos and a sandboxed HOME.
- Skips: ctrl+x settles only steps that `Applies()`. `setup.Scoped(user, ws)` and `WorkspaceSteps`
  make `loadSetupState` take workspace, project, team and integrations from the workspace's own
  setup.json only. Team is in `catchUpIDs`. The done step lists `Env.Skipped`. Esc works while the
  identity check is running.
- Gotcha: `Persist` still writes the full state to both files. `Scoped` filters on read, so the
  user file can hold workspace step ids that are ignored.
- Released: committed as c21da1c on main, CI green, tagged **v0.4.1** (Latest, 2026-10-14);
  Homebrew tap updated by hand ("dhi 0.4.1").
- The `.dhi/` changes that were in the tree at session start (dev.toml → atlas/forge/quill/sage,
  conventions.toml, etc.) are the user's own and were left alone.

### Session 57 (M33: command deck UI refresh, branch `m33-ux`)

- User asked for a bold UX/UI pass; chose "bold refresh", all surfaces, the "command deck"
  direction. Plan `~/.claude/plans/unified-jingling-treasure.md`; F-093, ADR-0040. Branch `m33-ux`
  from `main` (M32 was already there), committed locally, NOT pushed, no PR.
- Done: `kit.Panel` renders deck panes by default (`Boxed` keeps frames for boot/repair gates and the
  wizard card) with identical geometry, so hit origins are unchanged. Bodies grew one row (footers
  gone: `h-3` → `h-2` in each mainPane). `surfaces.HintProvider` (`Hints() (flash, hints)`) feeds
  `kit.StatusLine` (ModeBlock, Flash, Hints, Globals, More, `KeyAt` for clicks); gates show SETUP +
  their own hints (`gatechain.Chain.Hints`). Editor `Hints()` switches by focus zone like
  StatusContext. `kit.Composer`, `kit.EmptyInline`, `kit.Count`; `theme.DeckRule/DeckDivider/
  ModeBlock/ModeFill/OnFill/SurfaceText/RailActive`; contrast + 256-color tests.
- Screenshots: `scripts/screenshots.sh` now warms up (accepts repairs, skips setup) so shots show the
  app; `DHI_SHOT_THEME/SIZE/OUT`, `DHI_SHOT_FIRSTRUN=1` + `gate|wizard|team`. README assets
  regenerated.
- Gotchas:
  - Tests that looked for hints/flash in `View()` now use `fullView(m)` (workspace `clicks_test.go`,
    settings `settings_test.go`): View + Hints.
  - Spinner frames are `· ◦ • • ◦ ·` (braille rendered as tofu in the capture font); `GlyphBusy` is
    `●` and must never be a frame (bootstrap reduced-motion test).
  - Light theme: BorderFocused is too pale for text, so use `theme.SurfaceText()` for hue-colored
    text and `ModeFill()` for solid fills.
- P8: shell `toaster` seam (`TakeToast`) polled after every Update; `kit.Toast`, `kit.OverlayAt`,
  `kit.Buttons`, `RailRow.Group` (Rail windows over display lines; headings never clickable).
  Workspace `noticeShipped` diffs card statuses (first look records only). Inbox approval buttons
  hit-mapped at `w+2`; `m.inboxPreviewOn` decides whether decision keys go to the status row.
- Status-row spans carry `global`: surface hints go straight to the surface (`tab` in the git panel
  must not switch views).
- Released: `m33-ux` fast-forwarded onto main (with M31–M32), lint fixes for M32's findings, CI
  green, tagged **v0.4.0** (Latest, 2026-10-14); Homebrew tap updated by hand ("dhi 0.4.0").

### Session 56 (M32: agents that can ask, branch `m32`)

- Plan: `~/.claude/plans/for-tasks-that-needs-nested-kernighan.md` (7 phases, one commit each);
  ADR-0039. `m32` is cut from the unpushed `m31`.
- Decisions (user): secrets stay in the fenced 0600 `credentials.toml`; skills only from the DHI
  registry; host env keeps being inherited; grant default "this workspace" (+ once / everywhere).
- P1 DONE (F-086): `CLI.TempEnv` + private `.dhi/tmp/<agent>` (TMPDIR and, for claude,
  `CLAUDE_CODE_TMPDIR` — live-verified that TMPDIR alone still fails EPERM on /private/tmp);
  `.dhi/tmp` reopened under the guard + gitignored; run runner TMPDIR `.dhi/tmp/run`.
  `work_branch` harness tool (card + bind thread + Provision + carry via stash) → `relaunch` →
  `continueTurn` posts `@agent continue: …`; `git_commit` refuses main/master/origin HEAD.
  `Runtime.WaitBackground` tracks Handle's turns (fixed a test failing on the m31 base).
- P2 DONE (F-087): `permission_request` (write path / network / exec), `clirun.DeniedPath` →
  `StreamEvent.Denied` → `offerAccess` card; grants are `write:<path>` scopes with a `tools.Layer`
  (once/workspace/everywhere, user file via `PersistUser`); `spawnSandbox` adds them per spawn.
  `Approvals.Decide` + `DecideKeys` (y/o/a/g/n) on chat pane ask strip, inbox rows, editor chat.
- P3 DONE (F-088): `CredentialPaths` += dhi credentials.toml/grants.json (seatbelt deny, bwrap
  mask); `internal/redact` (credstore `Values`/`Stamp`) on `bus.Redact`, `runtime.Config.Redact`
  (`redactHandler`, run Summary/Error, transcript records). No keychain fence: claude itself
  uses `/usr/bin/security`.
- P4 DONE (F-089): `secret_request` → `Approvals.AskSecret` (Missing) → workspace `decideAsk` masked
  form (`fSecret`) → `credstore.SetIn` (workspace table keyed by abs root, or global) → grant
  `secret:NAME`; `Deps.SecretEnv` via `EnvRunner.RunEnv` into run/skill_run only; Settings
  SECRETS; doctor `secrets/host-env`. `continueTurn` now Adds to bg before posting (race).
- P5 DONE (F-090): `settings.Snapshot`/`SaveChanged`/`LayerHas`/`DuplicateKeys`/`RemoveKeys`;
  Settings `m.saved` + `s` toggle (`saveEverywhere`), profile rows → user; `SetEngine` → user layer;
  repair `config-copies` (`repair.Input.UserConfig`); `standards.UserPath` (set in `main()`),
  STANDARDS `u`; wizard `instructions` step (+ catch-up).
- P6 DONE (F-091): `skill_search`/`skill_suggest` → `skillprop.Review` (registry.Fetch digest/
  signature + `pack.ReadSkills`) → PROPOSALS SKILLS (v review, y scope + attach → `skillprop.Install`
  re-verifies the reviewed sha). `library.UserSkillsDir`, `registry.UserDir` (keys inherited, index
  served), set in `main()`; boot `ReadOnly` root for your skills; pack scripts copied + recorded.
- P7 DONE (F-092): live tmux runs of the yume-forge DM. Fixed: Seatbelt /dev writes, Go caches in
  BuildEnv, default-branch ref lock in the guard (`gitcore.DefaultBranchRefs`), TMPPREFIX,
  `work_branch` auto + claude `MCP_TOOL_TIMEOUT` (WaitEnv) 1h, relaunch stops the spawn, carry
  excludes .dhi, `Run.Context` (last call) for resume, served tools finally get `cfg.Run`
  (pre-existing: `run` never worked for CLI agents), chat-pane notes.
- Review fixes: carry moves only files dirtied this turn (pre-dirty stay, agent told); stall
  watchdog re-arms while `Approvals.PendingFor(agent)`; `SaveChanged`/`DuplicateKeys` treat `scopes`
  as one table (`replaceTables`).
- Round 2 (all "not verified" items): session id from claude's init line survives relaunch;
  `CleanTmp` at launch; `LooseDefaultRefs` for packed main; push guard (config-defined pre-push hook
  via GIT_CONFIG_*, script in .dhi/hooks); exec grants (`exec:<dir>`, `ReadOnlyExtender`); codex
  tool_timeout_sec; Seatbelt preference reads (codex would not start); bwrap `--ro-bind-try`
  (arm64 Linux had no /lib64 → every spawn failed); wizard skips you/instructions once global;
  dangling ~/.gitconfig named. Live: codex fix flow, push guard, signed skill install everywhere,
  second workspace inherits skill/instruction/engine, Linux bwrap + full suite green in Docker.
  NOTE: this machine's ~/.gitconfig is a dangling link to dotfiles/.gitconfig — never ran
  `git config --global` writes here; the wizard's write failed safely.
- Round 3 (all four other CLIs live): `xdgDir` state roots (opencode, cursor, copilot ~/.copilot,
  antigravity cache); `interpreterDirs` for script CLIs (cursor's env bash); cursor nested
  tool_call parsing; opencode tool error text; copilot inline `--additional-mcp-config` (project
  .mcp.json no longer loaded); worktree excludes go to the common dir and stay; **gitcore.Open uses
  EnableDotGitCommonDir — DHI's git_commit silently lost every commit in a task worktree**;
  antigravity text deltas coalesced. All four: fix committed on a task branch, main untouched.
- Known gaps (superseded where round 2 fixed them): remote main is unprotected (push is not blocked — use GitHub branch
  protection); a spawn stopped for relaunch has no session id, so the continuation starts fresh
  (claude's system/init line carries session_id — capture it); Linux guards only existing ref
  files (packed-refs main is unprotected); `.dhi/tmp/<agent>` is never cleaned.
- M32 COMPLETE in code on `m32` (not pushed, no PR). Open: live skill suggestion + two-workspace
  global check; codex/opencode TempEnv/WaitEnv; Linux. One editor-package test failed once under
  `make verify` load and never again (5 reruns) — watch it.
- Gotchas:
  - Package vars set by main (standards.UserPath, library.UserSkillsDir, registry.UserDir) are ""
    in tests; set + t.Cleanup them in tests that need a user layer.
  - Settings must refresh `m.saved` whenever it reloads `m.cfg` (setprop does).
  - `standards.UserPath` is "" unless main sets it — tests stay hermetic.
  - `credStore` in main is the one store: `secretStore()`/`secretSaver()` avoid typed nils.
  - A tool that changes cwd or sandbox must set the turn's `relaunch`; the running spawn can't
    see the change. P2 grants reuse this.
  - DM messages are top-level; `work_branch` with the same slug rebinds the card to the new thread.

### Session 55 (M31: onboarding that knows you, branch `m31`)

- Plan: `~/.claude/plans/what-are-the-planned-partitioned-prism.md` (7 phases + polish, one commit
  each). M30 was already on `origin/main` (STATE below said unpushed: it is merged). `m31` is cut
  from it, committed locally, NOT pushed, no PR.
- P1 F-079: roles lead/fullstack/frontend/backend/tester/product-manager/designer/devops;
  `starter.Compose(counts)` → one team per lead (none → led by you), `ApplyAll` all-or-nothing;
  wizard team step defaults to custom counts; Settings TEAMS `a` adds by role (or into a team).
  Found + fixed: Settings form dialogs rendered an EMPTY box (the modal never got the form rows).
- P2 F-080: `.dhi/project.toml` brief (`internal/agentkit/brief`, Detect from README/manifests/
  verify commands/CI), `project` prompt section (prio 1), wizard project step, Settings PROJECT
  (e/d/i), `project_update` harness tool → PROPOSALS (`setprop.LayerProject`), doctor row.
  `kit.Form.ViewWidth` fits long fields.
- P3 F-081: `[profile]` (user config) + `internal/agentkit/principal`: `Voice()` REPLACED the
  fixed `teammateVoice` (it includes those chat rules); `Tuning.Principal` (git name resolved once in
  `liveTuning`); wizard `you` step; Settings CONFIG YOU group; composed personas follow detail.
- P4 F-082: `commit.body` example; `conventions.InferCommits` / `InferFromExample` /
  `PRTemplate` / `Learn`; `Runner.Subjects`; wizard conventions step preselects "detected" + a
  template toggle (the old "wizard templates" item); Settings CONVENTIONS `p` / `g`.
- P5 F-083: `gitcore.SuggestIdentity` (repo config, top author, managed gh `api user`, os/user),
  wizard found → `e` edits, unset → prefilled + candidates; Settings YOU `git identity` row.
- P6 F-084: CONFIG rows for engine, sandbox, reflect model, languages, keys, license, max subject;
  `e` types any value (checked by `settings.Check`); guard test `TestEverySettingHasAPlaceInSettings`.
- P7 F-085 / ADR-0038: `internal/repair` (gitignore safe; library refs + dangling teams ask),
  `repairgate` launch card, doctor `repairs/*`, `setup.State.Skipped` + `wizard.CatchUpSteps`
  (project, you offered once to finished setups). Untracked this repo's `.dhi/setup.json`.
- Live-verified in a scratch repo (tmux, `XDG_CONFIG_HOME` isolated): full wizard incl. detected
  brief, learned conventional commits + PR template, 2 leads → 2 teams, profile saved; deleting
  `.dhi/.gitignore` + a lead's manifest → repair card → fixed. NOT live: the lead interview (needs
  an agent turn), identity write (this machine has no global git user.name — skipped on purpose).
- Review fixes: the interview hands the post to `Runtime.Handle` (a bare bus post wakes nobody);
  Settings gets `Runtime` only when it is live (typed nil panicked on Handle); ctrl+x marks the
  remaining steps skipped so catch-up never nags; TEAMS `a` uses the profile persona; CONFIG rows
  show plain labels (`settingLabels`) and the guard reads `m.cfgKeys`; without git the gitignore
  repair only writes a missing file the root .gitignore doesn't cover.
- Open: `.dhi/conventions.toml` is still untracked here (your call); workflows/packs/dependencies
  still name their files in the UI.
- Gotchas:
  - CONFIG rows are walked by index: add a row in DISPLAY order in the const block, render it with
    its settings key (`add(row, key, value)`) and give it a `settingLabels` entry.
  - `go build ./cmd/dhi` drops a `dhi` binary in the repo root — use `-o` or `make build`.
  - The voice block is `principal.Profile.Voice()`; there is no `teammateVoice` any more.
  - Settings form dialogs: the body is `m.dform.ViewWidth(...)` set in `View`; never set
    `m.dlg.Lines` for a form dialog yourself.

### Session 54 (M30: teammate-grade collaboration, branch `m30`)

- Plan: `~/.claude/plans/transient-baking-sun.md` (7 phases, one commit each).
- P1 DONE (F-072): Slack-like rail (no `dm:`), rail `/` filter + `ctrl+g` switcher, stream
  lines hidden from chat/unread/inbox, live status line, `bus.KindAlert`, teammate-voice prompt
  + reply sanitizer, `kit.RenderMarkdown` in workspace/editor/ideator chat.
- P2 DONE (F-073): owner-first board cards, `enter` card page (all comments formatted), `a`
  fuzzy assignee picker, `T` take-it (assign + worktree + active + editor root), reassign stops
  the old agent's turn (`Runtime.CancelThread`) and hands off with the worktree; agent
  `task_assign` hand-offs via `Runtime.agentReassigned`.
- P3 DONE (F-074): transcript records carry `at`/`attempt` + a `prompt` record (+ full text with
  `agents.trace_prompts`) + stderr tail; `internal/agentkit/trace` merges runs, thread, comments,
  activity; board `r` / inbox failed run open the trace view (run chips, filters, search, `x`
  export to `.dhi/traces/`). Old `runReplay` remains only for a failed run whose card is gone.
- P4 DONE (F-075): `conventions.Template` + built-ins + `Templates`/`Active` (applying copies
  into the flat rules — consumers read only flat rules), `worktree.task`, `commit.subject`,
  `{ticket}` via `TicketFor`, Settings CONVENTIONS section (saves to `.dhi/conventions.toml`),
  `taskVars` in main feeds branch/worktree/PR vars.
- P5a DONE (F-076): `internal/agentkit/verifyplan` (detect + prepare + env signatures), member
  `verify` override, ask-gated prepare (network scope → approvals), `toolchain.BuildEnv` cache
  redirection for agents and the runner (`agentEnv` in main), wider `run` allowlist.
- P5b DONE (ADR-0036): optional rust/jdk/maven/gradle/dotnet pinned (`scripts/pin-optional.py`),
  sha512 pins, Rust component merge, `tools/<name>/current` + `ToolEnv`, `Config.Toolchain` seam
  → `ensureTools` asks via approvals then installs. Live-verified on darwin/arm64 only
  (`DHI_SMOKE_OPTIONAL=1`); the other three platforms are pinned but not run.
- P6 DONE in code (F-077): `Result.VerifyRounds/Verify`, fixture `verify`/`max_iterations`/
  `expect_verify_rounds`, fixtures fix-retry-hidden, multi-bug, py-fix-failing, ts-fix-failing.
  NOT RUN LIVE (tokens): `DHI_EVAL=1 DHI_EVAL_TASK=fix-retry-hidden make eval`.
- P7 DONE (F-078, ADR-0037): `internal/fsx`, tolerant `jsonl` (ReadTolerant/Tail/Repair/
  Compact), bus quarantine + `Bus.Recent`, journal rotation + digest, lesson Policy, episode GC,
  session compaction (`Episode.LastContext`), prompt budget (`budgetfit.go` sections), history
  brief, `[memory]` settings + CONFIG rows, BRAIN `m`, notes paging, doctor memory checks.
- M30 is COMPLETE in code on branch `m30` (not pushed, no PR). Open items:
  - live eval `DHI_EVAL=1 DHI_EVAL_TASK=fix-retry-hidden make eval` (spends tokens);
  - optional toolchains live-checked on darwin/arm64 only, and without the sandbox;
  - `T` take-it verified live (attach → editor root → edit → `:w` lands on the task branch). The
    editor's worktree roots are not persisted: after a restart, `T` on the card reopens it. Not
    checked: member-reload terminal cleanup with a terminal opened inside a taken worktree;
  - not done: channel-file segmentation, KB index cache, spend rotation, wizard templates.
- Review fixes after M30: bus caches parsed channel files (`Bus.ReplyCount`), `Bus.Recent`
  recovers a thread root outside its window, co-author saves to the user conventions file,
  verify installs grant `verify-deps` (never `network`).
- Gotchas:
  - The prompt builder is a list of `section`s (`cliPromptAt`); a new block must be a section
    with a priority/floor, or it escapes the budget.
  - Settings and the runtime open separate `lessons.Store`s: caps for BRAIN come from
    `m.cfg.Memory`, not the store.
  - Go verify has no prepare on purpose (the module cache is shared); don't add `go mod download`
    or every Go task asks for network.
  - `conventions.Config` holds a map: compare with `reflect.DeepEqual`, never `==`.
  - Card activity is stamped with the wall clock: goldens that render it must select a run
    first (run-scoped views omit activity).
  - `formSubmit`: `f` points at `m.form`; read `f.orig` BEFORE `closeForm()`.
  - `bus.Conversational(m)` is the one filter for "what people see". Any new chat view must
    use it. `unread.AddressedToHuman` already does.
  - Alerts are `KindAlert`: never replayed to the agent, always attention. Don't post
    human-facing failures as `KindReply` (they would replay as the agent's own words).
  - Workspace keys: send Escape and the next key separately in tmux, or they parse as alt+key.
  - Runtime presence methods must stay nil-safe: main wires method values even with no crew.

### Session 53 (M29: Virtual Employee, P1 = F-065)

- Plan: `~/.claude/plans/make-sure-the-agent-jazzy-otter.md`. There are seven phases.
- P1 status:
  - Code is done and passes `make verify` and lint.
  - It is uncommitted, on `main`'s working tree. Proposed branch: `m29-p1-f065`, then a PR.
  - Live eval baseline (claude, 3 repeats x 2 fixtures):
    - Both arms succeed 6/6, so the fixtures are too easy.
    - DHI costs 4% less ($1.35 vs $1.41) with an 86% cache share.
    - DHI is 1.9x slower and emits 2x the output tokens.
    - The figures are in F-065 "Live baseline".
- P2 is DONE (F-066, ADR-0031).
  - Episodes live in `.dhi/episodes/<agent>/<key>.json`; the spend ledger in `.dhi/spend.jsonl`.
  - Resume is live-verified for claude 2.1.285 (`--resume`) and codex 0.147 (`exec resume <id>`).
    Codex's resume form takes no `-C`/`--sandbox`.
  - The runtime re-reads `[agents]` and `[budgets]` every turn (`liveTuning` in main).
  - The feature workflow is injected ONLY on task-bound turns. Card lookups go through
    `Runtime.boundTask` (thread root).
- P2's live eval FAILED 0/8: agents made private sibling worktrees DHI never saw. Fixed in P3.
- P3 is DONE (F-067, ADR-0032). Live: DHI 8/8, $2.27 vs raw $2.56, 1.16x wall time.
  - A task turn with no worktree is provisioned via `Config.Provision` (one member only; `auto-…`
    autopilot cards are skipped).
  - DHI's file tools resolve the card's members into the worktree (`Deps.MemberRoots`).
  - Verify runs only in a task worktree that changed (hermetic git fingerprint).
  - Board hand-off binds the card to its brief.
  - Grants persist in `.dhi/grants.json`.
- P4 is DONE (F-068): lessons in `.dhi/memory/**/lessons.json`, reflection in runtime/learn.go,
  Settings BRAIN (ADR-0033). NOT done: a live eval of learning.
- P5 is DONE (F-069, ADR-0034): `internal/agentkit/forge`, `.dhi/tools/`, Settings PROPOSALS.
- P6 is DONE (F-070): `internal/agentkit/setprop`, `settings.CheckChange`/`SetLayerKey`
  (one key, never the whole layer), PROPOSALS lists settings proposals.
- P7 is DONE (F-071): `tasks.SetPlan/Ready/Release`, runtime/team.go (`ReleaseReady`, `WatchTasks`
  started in main, lead block, hand-off brief, reviewer on pr_open, parent PR gate), Agent HQ
  (workspace/hq.go), rituals (autopilot/rituals.go, Settings AUTOPILOTS `t`).
- Hardening after review (ADR-0035): `.dhi/` is write-denied to wrapped children except
  `.dhi/tasks/*/`, `.dhi/reviews/*/` and `.dhi/sessions` (main `guardWorkspace`). Task worktrees
  default to `.dhi/tasks/<slug>/<member>` NEXT TO the card files; never reopen `.dhi/tasks` whole.
- Post-P7 live regression (claude, 1 run each):
  - Both arms 4/4. Single-turn tasks: DHI is about 15% cheaper than raw.
  - BUT kv-followup cost DHI $0.85 vs raw $0.59. In P3 it was $0.52–0.54.
  - Suspect the new always-served harness tools (plan_update, lesson_record) adding tool turns on
    multi-turn work. Confirm with DHI_EVAL_KEEP=1 DHI_EVAL_TASK=kv-followup DHI_EVAL_REPEAT=3
    before changing anything.
- M29 is COMPLETE in code. Open items:
  - Live evals of learning, the tool forge and team flows (only the P1–P3 loop has live numbers).
  - Harder eval fixtures that need a second verify round.
  - Verify runs only for Go modules.
- Gotcha: eval/agent envs must keep USER. Claude on macOS reads its Keychain login by user, and
  without it the run fails as "Not logged in".
- User decisions:
  - Autonomy envelope: auto inside the task worktree; push, PR, network, settings and new tools ask.
  - Lessons are applied automatically and reviewable; shared lessons go through review.
  - Custom tools are recipes plus sandboxed scripts, approved first.
  - DHI-owned episodes plus verified CLI resume.
  - Evals are first-class.
- `bus.Message.Kind`:
  - `stream` marks relayed CLI lines and runtime notices (`Runtime.notice`).
  - `reply` marks an agent's final reply.
  - Prompts replay an agent's own messages only when they are `reply`.
  - Any new agent status post must use `notice`.
  - An agent's `channel_post` into its own thread is not replayed to it, which is a known gap.
- Token invariant: `Usage.TokensIn` is FRESH input (codex subtracts cached). Every eval figure and
  cache share counts `CacheWrite`.
- `Bus.History(ch, 0)` is the channel's TOP LEVEL only. For a thread, use `Runtime.conversation`.
- Failure handling:
  - Classification lives in `clirun.Classify`. Claude's `Finalize` now keeps the error reason, and
    the runtime keeps a stderr tail.
  - The retry notice still starts with `retrying (attempt n/N)`, which the reviewer matches.
- Evals:
  - `internal/evals` with fixtures in `internal/evals/testdata/tasks`.
  - `make eval` spends real tokens and writes `.dhi/evals/scorecard.jsonl` (gitignored).
  - NOT RUN LIVE yet.

Updated: 2026-10-09 (session 52: M28 UI cohesion, F-064, merged via PR #8
and released as **v0.2.0** (Latest). Plan:
`~/.claude/plans/cryptic-meandering-volcano.md`.)

### Session 52 (M28: UI cohesion, F-064)

- DONE + RELEASED v0.2.0 (PR #8 rebase-merged; 4 phase commits): background
  integrity, theme tokens, component upgrades, README screenshots. See
  `docs/features/F-064-ui-cohesion.md`.
- Root cause of the "bands" bug: a background style wrapping already-styled text
  (`bg.Render(styled)`) loses its background at every inner reset. Use
  `kit.PaintRow(row, w, bgStyle)` or `kit.Restyle(style, s)`, never `st.Render` on
  composite strings. `golden.Snapshot` now fails on such holes when its input
  carries ANSI; tests that pre-strip their output skip the check, so add a sweep
  case to `bg_integrity_test.go` for any new screen.
- Dialogs: `kit.Overlay` no longer dims; it splices and clears a phrase-wide side
  margin. A `kit.Modal` is now Height = body + 2 (no shadow row).
- Gotchas: `⎇` is missing from many fonts (branches show as pills); freeze ignores
  SGR 39 and 49, so `scripts/screenshots.sh` rewrites both; the drawer's shell needs
  a neutral prompt in the sandbox home (the script writes one).
- Homebrew: tap `drjzlyan/homebrew-tap` created with the v0.2.0 formula (tested:
  install, audit clean). The release workflow will update it once the repo has the
  `HOMEBREW_TAP_TOKEN` secret AND the `HOMEBREW_TAP_REPO=drjzlyan/homebrew-tap`
  variable (set both together; the variable alone fails the release). Until then,
  update `Formula/dhi.rb` by hand per release (`scripts/gen-formula.sh`).
- Next: consider zebra rows (`BgRowAlt` is defined but
  not used yet) and cursor-line shading in the editor.

### Session 51 (M27: public readiness)

- RELEASED: v0.1.0 (Latest; darwin arm64/amd64, linux amd64/arm64). Verified from the real
  release: the README one-liner installs; install.sh with DHI_REQUIRE_SIGNATURE=1 + cosign
  passes; `cosign verify-blob` on checksums.txt is OK. v0.1.0-rc1 has a tag but no release
  (its verify job caught an MCP early-exit race, fixed); rc2 is the prerelease. #4/#5/#7
  merged. cosign's first run can take minutes (its trust-root setup), not a DHI issue.

- DONE + pushed: P1 CI green (lint, GNU base64, antigravity `~/.gemini`
  bug, replay golden) + branch protection (4 checks, admins not enforced);
  P2 F-054 layout contract; P3 F-055 clicks/notices/accents/theme-follow;
  P4 F-056 regex project replace + F-057 split panes; P5 README,
  `scripts/screenshots.sh` + `scripts/demo`, CONTRIBUTING/CoC/SECURITY,
  issue+PR templates, Dependabot, CODEOWNERS, repo settings (topics,
  discussions, wiki off, private vuln reporting, Dependabot alerts+fixes).
- Real bugs found by walking the app with real data: workspace search
  never streamed results (`surfaces.CmdSource` now lets a surface queue a
  cmd from a key); results hidden while a file was open; raw tabs pushed
  Go code past the panel edge; CHANNELS crashed without a bus at narrow
  width; first frame before resize crashed the Workspace view; the
  reviewer's new-review dialog locked forever after a failed start.
- VERIFIED LIVE: GitHub review POST (scratch PR #6, closed + branch
  deleted); three-column review screen; worktrees.root (real worktree under
  an external root); release-git on macos-15-intel + ubuntu-24.04-arm
  (macos-13 is retired); all four git assets match the pin PR; macOS
  artifacts now `minos 12.0` (MACOSX_DEPLOYMENT_TARGET).
- BLOCKED ON THE USER (merges need their approval):
  - PR #7 pin hermetic git v2.55.0. URGENT: the re-run replaced the
    darwin/arm64 + linux/amd64 assets, so `main`'s old pins no longer
    match the release until #7 merges. Verified locally (checksums,
    toolchain tests in a worktree).
  - Then add darwin/amd64 + linux/arm64 to `scripts/release-platforms.txt`
    and the README platform line; tag v0.1.0-rc1 → verify install.sh →
    v0.1.0; then `gh release edit hermetic-git-v2.55.0 --latest=false`.
  - Dependabot #5 (actions; green; softprops v3 keeps make_latest) and #4
    (go deps; rebase requested after the flake fix).
- Gotchas:
  - Check that `golangci-lint` says `0 issues.` before committing (one
    slip this session).
  - Screenshots need `stty oxtabs` in the tmux pane, TERM=xterm-256color +
    COLORTERM=truecolor, and SGR 39 rewritten for freeze; the script does
    all of it.
  - A key that starts async work must queue its cmd (`TakeCmd`).
- P7 DONE + pushed: F-058 key remaps ([keys], shell translates, chrome shows
  pressed keys); F-059 Ideator artifact export (file / task / tracker via an
  agent); F-060 toolchain read-only to sandboxed agents (verified live under
  seatbelt; bwrap binds ro before rw); F-061 full VT emulator in the drawer
  (ADR-0030, charmbracelet/x/vt pseudo-version; vim verified live; ctrl+c goes
  to a focused terminal, ctrl+q quits; Emulator.Close races Read, so close the
  reply pipe writer instead); F-062 publisher tool `scripts/registry-sign` (the
  verification side had already shipped); F-063 KB lexical-vector retrieval
  (hashed TF-IDF, works without rg; not semantic).
- Also fixed: two CI-only flakes (inbox approval goroutine, autopilot dispatch
  order), installer/formula derive platforms from the release.
- Late fixes: MCP stdio lost the dead server's stderr (exec's hidden copy
  goroutine raced stdout EOF; DHI now owns the pipe); reviewer agent-review
  test pumped one event (flake); CoC contact now the private report form.
- Final main CI: green (4/4). Never run here: release.yml + cosign path of
  install.sh (installer tested from file:// only), Linux bwrap live test
  (may skip on hosted runners), tracker export against a real tracker,
  theme-follow in a real light terminal.

### Session 50 (M26: review screen F-049, then deferred M25 items)

- F-049 DONE (commits a5be362..): review cards schema 2; suggestions vs
  human comments; `S` submit dialog → one `POST pulls/{n}/reviews` as the
  human (`internal/review/submit.go`); `internal/tui/syntax` is the only chroma
  importer; word marks in `gitdiff/words.go`; `reviewer/gaps.go` expandable
  context (`e` on a `⋯` row, reads the worktree copy); `reviewer/screen.go`
  three columns when `width >= kit.WWide` and a review is open on DIFF.
- Gotchas: never pipe `go test | tail` into a commit (it hides failures); fakes
  of `review.GH` (3 of them) must implement `SubmitReview`/`Login`.
- NOT verified: a real review POST (needs a scratch PR and the user's OK;
  `DHI_SMOKE_GH` live test is read-only); no tmux walk of the 3-column screen.
- F-050 DONE (ADR-0029): `internal/langserver` table; `lsp.Manager.EnsureServer/Locate/
  SetManagedRoot`; `Client.CanFormat`; editor `:lsp [status|install <lang> [yes]]`;
  `[editor.languages.<id>]` settings; doctor reports bad overrides. FOUND+FIXED: the LSP
  manager was never started in the real app; `withCursor` panicked on blank lines.
  Verified in tmux with real gopls and a real confirm-gated TypeScript install.
- Gotcha: pins in `langserver.Builtin()` are verified by `DHI_SMOKE_LSP=1 go test ./internal/langserver`.
- F-051 DONE: `tutorial.Events` + `do:<event>` awaits; `surfaces.Emitter` wired in `app.New`;
  editor/workspace/reviewer emit on success only; new `review` lesson. Add a surface event by
  adding the constant + description in `internal/tutorial/events.go`, emitting it, and a lesson
  that waits for it (a test fails on dead events).
- F-052 DONE: Settings LIBRARY `p`/`e`/`x` author personas (builtin edit = local shadow copy);
  conventions are a `conventions.Source` read at use (commit/PR/branch/header/prompt) and re-read
  when the layer files change (`settings.LiveConventions`); the runtime re-opens the library when
  `library.Fingerprint` changes. Found by -race: `review.Store.mutate` aliased snapshots (fixed).
- F-053 DONE: `internal/worktrees` layout; `worktrees.root` setting + Settings row; boot creates the
  base and allows it in the sandbox; runtime `ExtraRoots`.
- Platforms: darwin/amd64 + linux/arm64 pinned for go/rg/uv/node/gh (all matched vendor checksums).
  NOT shippable yet: hermetic git must be built by CI (`release-git.yml` matrix now has macos-13 and
  ubuntu-24.04-arm; needs a push + dispatch), merge its pin PR, then add both platforms to
  `scripts/release-platforms.txt` (guard test enforces it). Untested: the CI changes themselves.
- All four deferred items done and PUSHED to origin/main (acce501..77477ea, 2026-10-09).
- Open, needs the user: (1) dispatch `release-git` on GitHub, merge its pin PR, add darwin/amd64 +
  linux/arm64 to `scripts/release-platforms.txt`; (2) live GitHub review test against a scratch PR
  (never run); (3) three-column review screen never walked in tmux; worktrees.root never run with a
  real git worktree end to end.

### Session 49 (M25 P1: layered conventions, F-042)

- Plan: `~/.claude/plans/lets-work-on-user-agile-kazoo.md` — 7 phases, a
  commit each, **no push until all done** (user instruction).
- P1 shipped: `internal/conventions` (pure) embedded as
  `settings.Config.Conventions`; branch patterns replace the hardcoded
  `task/<slug>`/`review/<id>`; `git_commit` validates + appends the
  co-author trailer; `Guidance()` rides the agent system prompt;
  Settings rows. `settings.UnknownKeys` now recurses.
- Fixup (same session): conventions are a TRACKED team contract in
  `.dhi/conventions.toml` (layers: defaults < user < user conventions <
  team conventions < personal config); `Config.Save` never writes them,
  `settings.SaveConventions` does. Co-author needs an explicit value +
  `co_author_enabled` (pointer in the layer so a layer can switch it off).
- **P2 shipped (F-043, ADR-0026):** `kit/anim.go` (SpinnerGlyph, ProgressBar,
  Typewriter, Stepper — pure, caller owns the clock); `internal/setup`
  (state, auto-run policy, member discovery, `InitWorkspace` + `.dhi/.gitignore`);
  `workspace.CreateWith/SanitizeName`; `gitcore.SetIdentity/IdentityCommands`;
  `surfaces/wizard` (Gate; `Step` interface — later phases append steps to
  `wizard.DefaultSteps`); `surfaces/gatechain` (+ `RelaunchGate`);
  `App.StartGate/SetSetupGate` + palette "Run setup wizard"; `runTUI` returns
  `relaunch bool` and `main` loops. No `dhi setup` subcommand.
- **Bugs fixed on the way:** (1) the space key never reached any text input
  (`"space"` vs `" "`) — `keyString` in the shell; (2) a gate finished by a
  KEY press was not released until the next message; (3) services captured at
  launch never saw git installed by the first-run bootstrap — `RelaunchGate`.
- Gotchas: wizard steps get `f` = frames since entry and must render complete
  at f=0 under reduced motion; verify E2E with tmux + fresh `HOME` /
  `XDG_CONFIG_HOME` and the real `XDG_DATA_HOME` (toolchain) so the real git
  config is never touched.
- **P3 shipped (F-044):** `internal/version` vars + `dhi version`;
  `scripts/{release-platforms.txt,build-release.sh,install.sh,gen-formula.sh,pin-sizes.py}`;
  `.github/workflows/release.yml` (cosign keyless; optional tap via
  `HOMEBREW_TAP_REPO` var + `HOMEBREW_TAP_TOKEN` secret). Manifest pins carry
  `size`; first run now ASKS (bootgate FirstRun, sizes/total/root) and the
  bootstrap view has an overall progress bar. Release platforms are guarded
  against the manifest by a test.
- **NOT verified:** release.yml has never run (needs a tag); cosign verify path
  in install.sh untested. Run a `v0.1.1-rc1` tag to exercise both.
- Gotcha: after changing any pin run `scripts/pin-sizes.py` (the test fails
  without sizes).
- **P4 shipped (F-045):** personas are a library kind (`library/persona.go`, 5
  built-ins, `.dhi/personas/`); manifest schema 6 `persona`; `Compose` order is
  manifest → role → Voice → skills; `model = "default"` = the CLI's own model.
  `internal/agentkit/starter` (templates solo/squad/studio, atomic `Apply`);
  wizard `team` step (`wizard/team.go`, Env: RosterCount/DetectCLIs/ApplyTeam/
  SetEngine/Engine); doctor `agents/library`.
- **Latent bugs fixed:** policy presets used ops the sandbox rejects; Settings
  agent edit dropped policy/scopes/workflow/etc. (now edits the stored manifest);
  reviewer `fakeCrew` race.
- Gotcha: to add a manifest field, bump `SchemaVersion`, gate it with
  "requires schema" in Parse, write it in Marshal AND the round-trip compare.
- **P5 shipped (F-046, ADR-0027):** `clirun/{assess,install}.go` (version policy:
  same-major drift warns, major change fails; install catalog verified against
  vendor docs; `ManagedLook` = PATH first then `<toolchain>/clis/*/node_modules/.bin`),
  `toolchain.Manager.NPMInstall` (hermetic npm, private cache), wizard `cli` step
  (before `team`), doctor `RuntimesAt(toolRoot)`. A step can now queue a command
  from a key (`TakeCmd`) and block navigation (`Busy`).
- **NOT verified:** a real vendor npm install (tests + tmux use a fake npm).
  cursor-agent is manual (script only; binary may be `agent`), antigravity has
  no verified command.
- Gotcha: `dhi doctor` resolves the workspace from the CWD, so run it from the
  project you mean (the tmux shell resets cwd to the repo).
- **P6 shipped (F-047, ADR-0028):** `internal/credstore` (plain-text 0600 file,
  lookup env → file → keychain); MCP card schema 2 `auth_env` (Bearer) +
  `mcp.BearerClient`; bridge: shim dirs first on stdio PATH (`Config.ToolBin`),
  `mcp__<server>__*`; `agentkit/catalog` (atlassian, github, linear, notion,
  slack, teams=unavailable; pinned, with trust labels); wizard `integrations`
  step; `kit.NewSecretField`; doctor `mcp/credentials` (names only).
- **Verified under the real seatbelt sandbox:** atlassian (98 tools), notion (24),
  slack (8) start and list tools with a private `HOME` (`<prefix>/mcp-home`) — the
  first probe without the sandbox had hidden that every stdio server failed under it.
  **NOT verified:** any call to a vendor service with a real credential; the Linux
  bubblewrap profile. Teams needs an OAuth client (not built).
- Gotcha: to add a catalog entry, read the vendor docs, pin the version from the
  registry, and the catalog tests enforce pinning/validity.
- **P7 shipped (F-048):** `toolchain.Delve()`/`SourceBuilt()`, boot offers + bootgate
  build queue (failures now SHOWN — they used to vanish), real delve built + live
  smoke passed. `internal/tutorial` (4 lessons) + `app/coach.go` (4-row strip,
  `observe` events, `ctrl+]` / `ctrl+\`), palette entries, wizard tour offer
  (`t`; marker `tour.pending` across a relaunch).
- **Review pass (advisor) closed four gaps before wrap-up:** copyright header + PR
  title/body templates are now enforced where DHI controls the write (P7a); the CLI
  step sets a default engine when a cloned team workspace has none; MCP stdio servers
  are verified under the real OS sandbox (see F-047); CI lint was run.
- **Programme M25 P1–P7 complete.** Open: LSPs for
  other languages need editor support first; releases need a pushed tag to exercise
  `release.yml`; Teams needs an OAuth client.
- Decision: missing agent CLIs get a confirm-gated install (P5); needs a
  new ADR superseding 0012.
- Gotchas: Go `iota` stops when one const gets an explicit expression
  (settings row constants); worktree root + copyright-on-write + `pr`
  templates are deferred (F-042).
- Untracked noise to ignore in P7 housekeeping: `.dhi/agents/*/runs/`,
  `scripts/__pycache__/`.

### Session 48 (M21: agent hand-offs + team lead routing, F-036)

- Gap audit vs the brief produced the M21–M24 plan (ROADMAP tail). M21
  shipped: `Runtime.Handle` now also dispatches agent-authored messages
  (final reply in `cliTurn`, and `channel_post` via `dhitools.Deps.Relay`)
  with `maxAgentHops=8` per channel, reset by any human post. Bare human
  post in `#<team>` goes to `org.Team.Lead` when a rostered agent.
- Board `n` form gained `assign`/`team`; `Model.handoff` posts the brief
  (bound thread → `#team` → `dm:assignee`) and dispatches; also on assign.
  `task_create` gained assignee/team/labels/priority.
- Gotchas: hop key is the CHANNEL (thread roots differ between a
  top-level trigger and its reply); dispatched Turns use
  `context.WithoutCancel` (the spawning turn's ctx is cancelled on
  return); tests for routing build a `Runtime{}` with empty `entry`s and
  never reach `Turn`. macOS `sed -i` needs `''` — use Edit.
- **M22 (F-037) shipped same session:** task schema 3 comments +
  activity (`internal/tasks/comments.go`), `task_comment` tool, board `N`
  + side-pane notes; `Store.mutate` is now serialized (`mutMu`).
- **M23 shipped (F-038/F-039/F-040):** `editor/pair.go` (`:pair :ask
  :unpair`, `editor_context` + `editor_propose_edit` tools via optional
  `dhitools.PairAPI`, review overlay `y/n/A`, `ctrl+y`); editor chat now
  dispatches turns (it never did — a real bug); `internal/dap` + `dapfake`
  (testutil) + `editor/debug.go` (`:break :debug :cont :next :step :out
  :stop :eval`, panel, `debug_state` tool via `DebugAPI`);
  `internal/testrun` + `editor/tests.go` (`:test`); `editor/format.go`
  (format-on-save via `textbuf.SetBeforeSave`, `:fmt`, `:set [no]fmt`),
  `editor/symbols.go` (`:sym`), `editor/gitgutter.go` + `internal/linediff`
  + `gitcore.Repo.HeadContent`. `:` from visual mode now keeps the
  selection (`textbuf.TakeSelection`).
- Gotchas: `Buffer.Text()` keeps the trailing newline of a file; gutter
  marker column is the old single space (layout unchanged); `dlv` is NOT
  provisioned hermetically yet; editor-side async results ride
  `termMsgs` (add a `teaMsg` kind, handle in `Update`).
- **M24 shipped (F-041).** BUG FIXED: the shell used to take `1-9 ? tab`
  before surfaces saw them (typing `2+2?` switched views) — now
  `surfaces.InputCapturer.CapturesInput()` (editor: focused buffer/term/
  chat/git/prompts; workspace/ideator/reviewer/settings: forms, composers,
  filters). `ctrl+p` palette (`kit.Palette`, `surfaces.CommandProvider`),
  tab-bar presence chip (`Runtime.ActiveCount`, one tick chain,
  `App.SetActivity`), welcome card (`App.SetWelcome`, `.dhi/welcome.seen`),
  `kit.EmptyState`, `kit.Rail.RowAt` + `Click` on 4 surfaces, tokens raised
  to WCAG AA + `high-contrast` theme (`theme/contrast_test.go`),
  `settings.ThemeNames()`.
- Gotchas: tests that drove `HandleKey` directly never hit the shell's
  global key handling — test shell-level behavior through `App.Update`;
  `handleGlobal(key, capturing)`; app `Update` wraps `update` to arm the
  activity tick; goldens for every empty state / inbox / shell statusline
  changed deliberately.
- All of M21–M24 landed in session 48; nothing from the audit plan is
  left except the items listed as Deferred in F-039/F-040/F-041.

### Session 47 (F-025: reviewer REVIEWS + editor rail; F-025 closed)

- Reviewer REVIEWS windows by review (a selected row expands a detail
  line, so groups carry rows) with cursor-follow; mainPane paints the
  thumb on overflow. `reviewsScroll` reports metrics.
- `kit.List.Scroller()` exposes the list window; the editor files rail
  (a `kit.Panel`) paints the right-edge thumb when files overflow.
- F-025 per-pane scrollbars is **complete**: reviewer DIFF/transcript/
  FILES/REVIEWS, workspace INBOX/REPOS, editor files rail. BOARD is the
  documented exception (multi-lane grid scrolled per lane by
  `kit.Columns`; no single right-edge thumb); CHANNELS tails without an
  offset. F-025 doc closed.
- Tests: reviewer REVIEWS fits/overflow + cursor-follow; editor rail
  fits/overflow. `make verify` green (one full-suite run showed a
  pre-existing doctor git-subprocess load flake; rerun + isolated run
  green).

### Session 46 (F-025: reviewer FILES scroll window + scrollbar)

- Reviewer Model gained `offsets [secCount]int`. `filesBody(w, h)` pins
  the header rows and windows the file rows with cursor-follow;
  mainPane paints the thumb for `secFiles` when files overflow.
- Tests: FILES fits→no bar / overflow→bar + offset cursor-follow.
  `make verify` green.
- Remaining (clip, not scroll): workspace BOARD lanes; reviewer REVIEWS
  (cursor detail block). They adopt when they gain windows.

### Session 45 (F-025: workspace INBOX scroll window + scrollbar)

- INBOX now renders through a scroll window: `inboxBody(w, h)` windows
  by item (via `inboxGroups`) with cursor-follow on `offsets[secInbox]`;
  `inboxScroll(w)` reports visual-row total/offset for the pane
  scrollbar. Wrapping is preserved (a group carries its wrapped rows).
- mainPane paints the thumb for `secInbox` when it overflows. Normal-
  size goldens unchanged (window only engages past the budget).
- Tests: INBOX window/cursor-follow/metrics + overflow→bar. `make
  verify` green.
- BOARD (lanes) and FILES (reviewer list) still clip; they adopt when
  they gain windows.

### Session 44 (F-025: workspace REPOS scroll window + scrollbar)

- Workspace Model gained `offsets [secCount]int` (first visible row per
  section). REPOS now renders through a real scroll window:
  `reposBody(w, h)` windows member rows + the dependency block, follows
  the member cursor (`m.cursors[secRepos]`), and clamps via
  `clampOffset`. mainPane paints the `Panel.SetScroll` thumb from
  `reposRowCount(inner)`.
- Workspace mainPane also moves the HintBar to a real `SetFooter` row
  (output-identical to the old content-embedded bar) so the track spans
  exactly the body; goldens unchanged.
- Tests: REPOS fits→no bar / overflow→bar + offset cursor-follow.
  `make verify` green.
- INBOX/BOARD/FILES still clip; they adopt the pattern when they gain
  scroll windows.

### Session 43 (F-025 follow-on: per-pane scrollbars)

- `kit.Panel.SetScroll(Scroller)` paints a `█` thumb on the pane's right
  edge (track `│` on the border shade) when the window overflows the
  body budget; a fitted scroller leaves the plain edge. Shares glyphs
  with `Scroller.Scrollbar`; `kit.NewScroller(total, height, offset)`
  builds one from a surface-owned offset (offset is unexported).
- Reviewer: mainPane now sets the HintBar as a real `SetFooter` row (so
  the track spans exactly the body), and wires scrollbars for the DIFF
  viewport (`m.scroll`) and the run-transcript pane (`m.transcriptScroll`);
  `diffSegmentsView` is the shared wrap geometry for render + bar.
- Other surfaces (inbox/board/files) clip rather than scroll, so they
  have no window to paint yet — adoption is follow-on as panes gain
  offsets.
- Tests: kit right-edge thumb (present when overflowing, absent when
  fitted); reviewer DIFF fits→no bar / overflow→bar. `make verify` green.

### Session 42 (F-009 follow-on: prepareRename validation)

- `lsp.Client.PrepareRename(path, line, col) (Range, bool, error)`
  handles all three wire shapes (bare range, `{range,placeholder}`,
  `{defaultBehavior:true}`) and `null` (declines).
- Editor rename flow: `dispatchRename` now calls prepareRename in the
  async goroutine before `textDocument/rename`; a valid range anchors the
  edit (beats the client word guess), an explicit decline surfaces
  `lsp: not renameable here` (new `lspMsgNote`) and sends nothing, and
  an unsupported/erroring server degrades to the client range. The
  prompt still opens instantly off the client word.
- Tests: lsp PrepareRename shapes table; editor rename flow now exercises
  the prepareRename round-trip + a decline test (buffer untouched).
  `make verify` green.

### Session 41 (F-015 follow-on: per-autopilot task cards)

- Autopilot cards gained an opt-in `create_task` flag (strict TOML,
  default false; `SetCreateTask`), toggled in Settings → AUTOPILOTS
  with key `c` (row shows a `task` marker).
- When set, each run (workspace scheduled path *and* Settings run-now)
  creates a task card `auto-<slug>-<msgID>` and `BindThread`s it to the
  run's DM message, so the run's record lands on the card.
- `runtime.recordRun` now resolves the card via `bus.ThreadOf(trigger)`
  instead of `trigger.Thread`, so a **top-level** trigger (autopilot DM,
  thread 0 ⇒ its own id) matches the bound card. Backward compatible:
  threaded triggers are unchanged (`ThreadOf` returns `Thread`).
- Tests: autopilot `SetCreateTask` persistence; workspace create/bind +
  default-off; runtime `recordRun` top-level matching. Settings golden
  regenerated (hint line). `make verify` green.

### Session 40 (docs: fix stale statuses + close landed deferrals)

- Feature status headers that still read "planned"/"in progress" now
  reflect reality: F-003, F-006, F-008, F-013, F-018, F-019, F-027,
  F-030 (in progress → complete), F-031, F-032. No feature file reads
  planned/in-progress anymore.
- Deferred sections: struck-through + annotated the items that have
  since **landed** (F-010 MCP-stdio sandbox; F-016 true-unread &
  per-item snooze; F-026 LSP nav + ideator preview; F-028 fs tools;
  F-031/F-034 executable skill scripts; F-034 index signatures) and the
  items **closed (not planned)** (F-012 easings + terminal detection;
  F-016 external notifications; F-017 multi-human; F-020 MCP
  registries; F-025 tab badges + empty-state; F-029 per-agent
  identity; F-033 voice/video). The remaining deferred entries are the
  genuinely open/design items.

### Session 39 (fix a real Approvals data race)

- The intermittent editor `DATA RACE` was **production**, not test-only:
  `tools.Approvals.signal()` read the `changes` channel field while
  `Changes()` lazily created it, unsynchronised — a concurrent
  `AskScope` + `Changes()` mutated/read the same pointer. (It also made
  `TestChatApprovalFlow` hang past its deadline.)
- Fix: the channel is created once in `NewApprovals` and never
  reassigned, so `Changes()` returns it and `signal()` reads it
  lock-free (no `a.mu` — `Resolve` already holds it, so a locking
  `signal` would self-deadlock). Documented the constructor requirement.
- Reproduced with `editor -race -count=20`; after the fix 20 iterations
  are clean. Added `TestApprovalsConcurrentChangesAndAsk` (bounded
  concurrency under `-race`). `make verify` green.

### Session 38 (drop the deferred api engine kind — cleanup)

- Per decision, removed the never-built `engine = "api:<provider>"`
  path rather than leaving it deferred. Code: `manifest.ParseEngine` no
  longer special-cases `api:` (it is now a plain unknown-kind refusal);
  the `case "api"` branch + "not built yet" message are gone and the
  test asserts the unknown-kind refusal.
- Docs: new **ADR-0024** supersedes ADR-0019 §5's forwarding clause
  (ADR-0019 is otherwise untouched — append-only); ROADMAP drops the
  `api:<provider>` deferred bullet and the "only deferred item" status
  note; F-030 drops the Part D/acceptance/Deferred `api:` mentions;
  product.md states best-effort containment plainly with no future path.
- No remaining `api:` engine artifact in code or docs (ADR-0019/0024
  history excepted). `make verify` green.

### Session 37 (de-flake the async test waits)

- The long-standing "known flakes" (`TestCLIRuntimeEndToEnd`,
  `TestMemoryAndKBReachTheSystemBlock`, clirun `TestDetect`, editor
  `TestChatApprovalFlow`) were **tight test deadlines**, not product
  bugs: their helper waits (2–5 s) expired under `-race` + full-suite
  contention while a stub CLI subprocess was spawning.
- Introduced a shared `asyncTimeout = 30s` in the reviewer, runtime, and
  editor test packages and used it for `pumpCmd`/`waitReply`/chat
  outcome waits; raised the `runtime_clitest` drain to it; bumped the
  production `Registry.Detect` per-adapter probe 5s → 10s (a stub
  `--version` under load can exceed 5s; still bounded).
- `make verify` (gofmt + vet + race) is now green on **three consecutive
  full runs** — the flake caveats in earlier session notes no longer
  apply. (A one-off editor `DATA RACE` warning seen earlier did not
  reproduce across these runs; keep an eye out.)

### Session 36 (M19 follow-on — executable skill scripts)

- Skills gained an optional `script: <rel-path>` frontmatter key
  (relative to `.dhi/skills`, no `..`/absolute; `validScriptRel`).
  `library.Store.Script(slug)` resolves it, refusing builtin/absent/
  non-executable/escaping paths by name. Scripts run directly (shebang,
  no shell) under the sandbox.
- Human path: LIBRARY `r` on a skill runs its script (confirm → async
  through the injected runner, network denied) and shows stdout/err in a
  dialog. New Settings `Deps.RunScript` seam (wired from `runRunner`).
- Agent path: served `skill_run` tool (dhitools `Deps.Skills *library.Store`
  wired from `runtime.lib()`, scope `Exec`, approval-gated, network per
  the network scope). `runPlan` carries skill+args; argv = [script, ...].
- Tests: library resolution/frontmatter, dhitools skill_run
  (happy/denied/no-runner/no-library/unknown), settings run flow.
  Goldens regenerated (LIBRARY hint bar). `make verify` green.
- Docs: F-027 deferred item struck; LIBRARY hints add `r run script`.

### Session 35 (M19 follow-on — pack-sourced LIBRARY badges)

- Settings LIBRARY now badges pack-installed roles/skills with
  `pack:<name>` (from `pack.Installer.Records()` provenance), distinct
  from `builtin` and `local`. `libPackBadges` reads the marketplace
  records once per render; a malformed provenance simply yields no
  badge (the listing never fails). Tests cover the badge for a role and
  a skill from one installed pack.
- Docs: F-027 LIBRARY source column updated.
- Observed once under full-suite `-race` load (did not reproduce isolated
  over 3 runs, nor on the next full run): a `DATA RACE` warning +
  `TestChatApprovalFlow` timeout in `internal/tui/surfaces/editor`.
  Treat as an intermittent to watch; the editor package passes `-race`
  isolated.

### Session 34 (M19 follow-on — index signature verification)

- `internal/agentkit/registry/sign.go`: Ed25519 publisher signatures. A
  detached `index.toml.sig` (lowercase hex) covers the raw `index.toml`
  bytes; `ParsePublicKey`/`PublicKeyHex`/`VerifyIndex`/`SignIndex`.
  Pinned keys live in `.dhi/registry/trusted_keys`
  (`TrustedKeys`/`TrustKey`/`UntrustKey`; malformed pins refuse by name).
- Policy: with a key pinned, `Refresh` REQUIRES a verifying signature
  (unsigned source refuses by name) and the cached sig is re-verified on
  every `index()` read (tamper/legacy-unsigned cache refuses); with no
  key, digest-only mode (documented). Invalid signer/untrusted key
  refuses and caches nothing.
- Settings MARKETPLACE: `t` pins a publisher key (form), `T` clears
  (confirm); the section shows the trust mode.
- Tests: sign round-trip/refusals, trust idempotency, refresh policy,
  tampered/unsigned cache, marketplace pin/clear. `make verify` green.
- Docs: F-034 registry bullet updated.

### Session 33 (M18 follow-on — pending proposals in the inbox)

- `inbox.Build` gained a 4th source `props []ideation.Proposal`; new
  `Proposal` ItemKind (severity just below `approval`) with
  `ProposalID/Name/Caller`; row names the caller, name and mode, jump
  targets the Ideator.
- `ideator.Model.SelectProposal(id)` focuses SESSIONS on the pending
  proposal (false when decided/gone). `App.SelectProposal` routes it
  (mirrors `SelectReviewer`); workspace `Deps.Sessions` +
  `Deps.OpenIdeator` aggregate + jump (nil seam degrades with a named
  hint). `cmd/dhi` wires `sessionStore` + `appRef.SelectProposal`.
- Tests: inbox proposal item + rank, ideator `SelectProposal`,
  workspace proposal row + jump/degrade. `make verify` green.
- Docs: F-016 sources table gains `proposal` (+ the previously-undocu-
  mented `dependency` row) and the severity order.

### Session 32 (M15 P3a + P3b — antigravity MCP; dhi-action removed)

- `agy` reads MCP servers only from `<gemini_dir>/config/mcp_config.json`
  and takes the dir via the undocumented-but-working `--gemini_dir`
  flag (`agy --gemini_dir=<dir> mcp list` honours it; the flag parses
  before the subcommand, not after). It does NOT honour a plain HOME
  swap for auth: a mirror-HOME boots to "Authentication required" even
  with `~/.gemini/oauth_creds.json` symlinked, so HOME must stay real.
- New clirun seam `MCPGeminiDir func(baseDir, configBody) (dir, cleanup,
  err)` + `MCPGeminiDirFlag`; `RunInput.MCPGeminiDir`. Antigravity's
  helper `antigravityMCPGeminiDir` builds a per-turn mirror of the real
  `~/.gemini` (symlinks every entry except `config/mcp_config.json`,
  which carries DHI's loopback endpoint). The runtime writes the mirror
  under `<ws.Root>/.dhi/mcp/gemini-*` (admitted + gitignored) and passes
  `--gemini_dir=<mirror>`; cleanup removes it after the turn.
- `MCPOK` flipped for antigravity; `MCPWired` now accepts the dir path.
  All six adapters (claude/codex/opencode/cursor/copilot/antigravity)
  are MCP-wired. Live-verified: `DHI_LIVE_MCP=1 go test
  ./internal/agentkit/clirun/ -run TestLiveAntigravityMCP` — agy called
  DHI's served `echo_probe` (2026-09-30, agy 1.2.11).
- Tests: `TestAntigravityGeminiDirMirror` (symlink/mcp-file layout +
  cleanup), `TestAntigravityMCPArgs`, updated `TestMCPConfigWiring`
  (dir-delivery branch), `TestMCPCapabilityDeclared` (+antigravity),
  runtime `TestServeToolsGeminiDirForAntigravity` (replaces the obsolete
  non-MCP-fallback test — no adapter is non-MCP now), doctor
  `TestAgentToolsNoEngineWarns` (replaces the fallback-warns test).
- Gotcha: with every adapter MCP-capable, the "no verified MCP wiring"
  doctor/fallback test cases are unreachable via real adapters; the only
  remaining warn is "no engine and no workspace default".
- Known flakes unchanged. Untracked `.dhi/agents/dev/` — do NOT commit.
- **P3b done in the same session — `dhi-action` removed at parity:**
  `pr_open` is now a served dhitools tool (new `dhitools.PRSeam` in
  `Deps.PR`, scope `Push`, workflow `pr` gate + approval + per-changeset
  fan-out; task_create/status/assign were already served). Deleted the
  `internal/agentkit/toolbridge` package and the runtime's
  `dispatchActions`/`bridge`/`allowedActions`/`cliPrompt` advertising
  path (and the `mcp` param); `Config.PR` is now `dhitools.PRSeam`
  wired into `serveTools`. Updated doctor `agent-tools` wording and
  many "fallback" comments; removed the obsolete runtime action tests;
  added `TestPROpenTool`/`TestPROpenRefusals`. `make verify` green.

### Session 31 (M20 — depth & cohesion, F-035)

- **P0 board Jira depth** (`d9aa3f2`): task schema 2 adds
  `Labels/Priority/Epic/Due` (schema-1 cards load unchanged) with
  `SetLabels/SetPriority/SetEpic/SetDue/NormalizeLabels/PriorityRank/
  ValidPriority`; board keys `L`/`P`/`E`/`D`, `/` filter over
  title/slug/labels/epic/assignee, `space` mark + `M` bulk move + `C`
  clear; priority glyphs + metadata line in the card detail.
- **P1 channel depth** (`depth P1`): new `internal/agentkit/channelmeta`
  stores reactions/edits/pins over `.dhi/channels/meta.json` (atomic;
  malformed refuses by name) — the bus JSONL stays append-only. Chat
  pane gains `/` search, `+` reaction picker (tokens +1/ok/?/!),
  `e` edit of the human's own messages, `p` pin; rows render
  `(edited)`/`[+1]`/`pin` markers and the header shows the pinned count.
  Goldens regenerated (channel hints; board help).
- **P2 live work log** (`depth P2`): `Runtime.Working` tracks in-flight
  turns per thread (key `channel#root`, set in `Turn` around `cliTurn`
  AFTER the strict refusals). New workspace `Deps.Working` seam; the
  board shows a `●` working glyph on the bound card and a live
  "agent working — live in the thread" detail line. Progress/command/
  error events already streamed into the thread; replay stays durable.
- **P3 editor co-editing** (`depth P3`): agent `editor_apply_edit`
  reaches `editor.Model.ApplyReplace` (live buffer, one undo step);
  that path stamps the edit and the buffer title shows
  `● agent editing` for a 6s window (`agentEditWindow`), path-scoped —
  truthful, no fake state.
- Known flakes (pass isolated): `TestCLIRuntimeEndToEnd` (reviewer),
  `TestChatGrantAlways` (editor), `TestMemoryAndKBReachTheSystemBlock`,
  clirun `TestDetect`. Untracked `.dhi/agents/dev/` — do NOT commit.

### Session 30 (M19 — pack registry & MCP install, F-034)

- **P0 extended pack kinds**: pack schema 2 adds `roles`, `skills`,
  `standards`, `mcp_servers` (plus agents/workflows). All-before-write
  validation; conflicts refuse by name; provenance records every kind;
  uninstall removes exactly what it wrote. New `internal/agentkit/
  mcpserver` (`.dhi/mcp/<slug>.toml`, stdio/http, declared env NAMES
  only, declared origins) joins the reserved `.dhi` tree. Roles/skills
  validate via new `library.ParseRole/ParseSkill` + `WriteRole/
  WriteSkill`; standards fragments merge into the workspace layer by
  value. Settings PACKS shows per-kind counts.
- **P1 signed registry**: `internal/agentkit/registry` — index.toml pins
  a SHA-256 content digest per pack; `Refresh` clones via hermetic git &
  caches `.dhi/registry`; `Install` recomputes the canonical digest
  (path+content, `.git` ignored) and refuses by name on mismatch;
  `pack.InstallDir` installs a pre-resolved verified dir. Settings
  MARKETPLACE section (r refresh / f search / enter digest-verified
  install / v inspect); doctor `registry`, `packs/provenance`,
  `mcp/servers` rows.
- **P2 MCP under trust**: `internal/agentkit/mcpbridge` dials installed
  servers for a turn; per-agent allowlist via `mcp__<server>__<tool>`;
  stdio spawns through the OS sandbox (network only when origins are
  declared); credentials resolve by name from env / macOS keychain
  (never `.dhi/`); every call crosses network scope (deny-by-default)
  and approvals. `scopes.ToolScope` maps `mcp__*` → Network.
  `serveTools` composes DHI + bridge via a prefix-routing
  `compositeHandler`; `runtime.Config.MCPServers` wired from cmd/dhi.
- Known sabotages/flakes unchanged. Untracked `.dhi/agents/dev/` — do
  NOT commit.

### Session 29 (M18 — ideation round-table & canvas, F-033)

- **P0 session model + floor protocol** (`internal/ideation`): schema 2
  adds `Mode` (1:1|group|breakout), `Moderator`, `Parent`, `Turns`;
  schema-1 cards load as group (no mod/parent/turns). `CreateSession`/
  `CreateBreakout`/`SetMode`/`SetModerator`/`GrantFloor`/`ReleaseFloor`/
  `Breakouts`; `Remove` refuses a parent with breakouts; `Open` warns on
  a dangling breakout parent. A `proposals.toml` registry (skipped by
  card scan) records agent proposals: `Propose`/`Proposals`/
  `PendingProposals`/`Decision` (pending→accepted/declined, no
  resurrection). 6 new tests.
- **P1 tools + mermaid**: `session_read`, `artifact_create`,
  `artifact_edit`, `propose_session` added to `servedSlugs` + manifest
  `BuiltinTools`; scopes read/write/read; artifact writes are
  VPath-safe, approval-gated via Write, rescan + author-claim.
  `preview.IsMermaid`/`RenderMermaid` (deterministic ASCII outline:
  flowchart edges with node-label resolution + sequence messages),
  `RenderMermaid` wired into the canvas. Tests in dhitools + preview.
- **P2 surface**: IDEATOR is now SESSIONS · PARTICIPANTS · CANVAS ·
  TRANSCRIPT. SESSIONS lists pending proposals (`a` accept / `x`
  decline — accept opens; nothing opens otherwise) then sessions with
  mode chips + nested breakouts (`b`); PARTICIPANTS has the moderator
  slot + floor (`f` grant/dispatch, `m` moderator, `a` invite, `x`
  remove); CANVAS unifies artifact list + live preview + `e` open-in-
  editor seam; TRANSCRIPT stamps each message `#id` + floor header.
  Floor protocol in `agent.go`: human mention grants first participant,
  an addressed agent hands on, unaddressed returns to the moderator,
  bounded by `roundTableMaxTurns=24`; 1:1 auto-invites its sole agent.
  Goldens regenerated (sessions-proposal, participants, canvas-markdown,
  canvas-mermaid, transcript-composer; obsolete artifacts-list/
  preview-markdown/chat-composer removed).
- `cmd/dhi` wires `ideator.Deps.OpenInEditor` → `app.OpenInEditor`.
- Known flakes unchanged (TestCLIRuntimeEndToEnd in reviewer, and the
  runtime/clirun ones). Untracked `.dhi/agents/dev/` — do NOT commit.

### Session 28 (M17 — cross-project work)

- **P0 multi-changeset** (`tasks.Commit`/`PushBranch`, `toolbridge`
  prOpen): every changeset committed/pushed/PR'd on its own branch; a
  per-member failure is named and the others still proceed (no silent
  skip, no rollback).
- **P1 declared dependencies**: `workspace.toml [[dependency]]
  from/to/kind` (kind module|api|build) strict-decoded (bad kind,
  self-edge, missing endpoint, duplicate refuse); `Workspace.
  Dependencies/DanglingDependencies/DependentsOf/SetDependencies`;
  doctor `dependencies` row (dangling member WARN by name); the REPOS
  section renders the graph (`from → to (kind)`, missing member
  flagged). `saveConfig` preserves edges across roster edits.
- **P2 propagation proposals**: attaching a changeset seeds pending
  `tasks.Propagation` from `ws.DependentsOf`; inbox gains a
  `Dependency` kind; `a` accepts (creates `<origin>`-derived
  `dep-…` task in the target member and links it), `x` declines
  (creates nothing); re-seeding never resurrects a decided proposal.
- Known flakes unchanged (TestCLIRuntimeEndToEnd,
  TestMemoryAndKBReachTheSystemBlock, clirun TestDetect). Untracked
  `.dhi/agents/dev/` — do NOT commit.

## Where we are

**Session 48 added M21–M24 on top of M15–M20 (all landed; nothing committed
at the time of writing — see the working tree).** Open items after it:
hermetic `dlv` provisioning (the real-delve run is done); the deferred lists in F-039/F-040/F-041 (split panes, regex
project replace, terminal alt-screen, searchable help, list/lane clicks).
Behavior change to know: with an editor buffer focused (normal mode too)
`?` and `tab` no longer reach the shell — `esc` first, or `ctrl+p`.

**The planned roadmap M15–M20 is fully landed (M20 complete 2026-09-29,
M15 complete 2026-09-30); `make verify` green.** M15 engine inversion
(the host CLI is the engine; all six adapters serve DHI tools over the
loopback MCP endpoint; `dhi-action` removed), M18 ideation round-table,
M19 pack registry + MCP install, and M20 depth & cohesion (board depth,
channel depth, live work log, editor co-editing) all shipped. Beyond
M20 only the optional follow-ons and the deferred backlog remain
(below).

**M14 is complete (P0–P4); `make verify` green.** P4 shipped F-029:
`gitcore.ResolveIdentity` (one resolver, reads the user's git config
through the hermetic binary under the HOST config path via
`Manager.GitIdentityEnv`; named refusal `ErrIdentityUnset` when unset),
injected into `tasks.Store.SetIdentity` and `editor.WithIdentity` so
task-card + editor commits are authored by the user's real identity;
external-PR consolidated comments drop agent handles and the PR-body
DHI footer is gone; doctor gains an `identity` row (Warn when unset
naming the fix, OK naming the identity — never Fail on absence).

**The roadmap was re-based beyond M14.** A full design session locked
the "virtual workspace" north star and planned M15–M20 (see ROADMAP
"North star"): M15 engine inversion + IDE tool surface, M16 feature
workflows, M17 cross-project work, M18 ideation round-table, M19 pack
registry + MCP install, M20 depth & cohesion. New ADRs **0019–0022**
(0019 supersedes 0012/0013: DHI owns the loop, the host CLI is the
engine) and feature specs **F-030–F-035**.

**M15 P0 landed (engine inversion).** Manifest schema 3 adds
`engine = "cli:<name>"` (optional; empty = inherit the workspace
default) via `manifest.ParseEngine`/`EngineString`; `runtime` stays as
a synonym for schema 1/2 and refuses alongside `engine`; unknown engine
kinds refuse by name (ADR-0024 drops the `api:` path). Settings gained a strict `engine` default;
`runtime.Config.DefaultEngine` + `runtime.engineName` resolve the
effective engine, refusing by name when neither is set; doctor
`agent-tools` resolves the inherited engine. Adapter selectability
follows detection — claude/codex/opencode today; cursor/copilot/gemini
join once installed and MCP-verified. Next: M15 P1 (the IDE tool
catalog).

### Session 27 (M16 — feature workflows P0–P2)

- **P0 `internal/agentkit/workflow`**: strict TOML decode of
  `.dhi/workflows/<slug>.toml`; builtin `feature`
  (worktree_create → implement → test → commit → push → open_pr →
  review); gates warn|block|exception-approval; `CheckGate(seam,Progress)`
  with the ADR's exact hard blocks (worktree→commit, tests→PR);
  `Available`/`Load`/`Resolve`/`Render`. 15 tests.
- **P1 layering + injection**: manifest schema 5 `workflow = "<slug>"`
  (agent layer), org team `workflow` + `SetTeamWorkflow` (team layer),
  `.dhi/workflows.toml` `default` (workspace layer), builtin last;
  malformed refuses at `Turn`; the resolved workflow's guidance is
  appended to the CLI system block; the active slug is recorded on the
  task card.
- **P2 enforcement**: `dhitools.Deps.Gate` refuses `git_commit` with no
  worktree; `toolbridge.Bridge.Gate(taskSlug,"pr")` refuses a PR while
  tests haven't passed. Progress is DURABLE task state:
  `Progress.Worktree` from the card's changesets, `Progress.TestsPass`
  set when the served `run` observes a passing `go test` (OnRun →
  `tasks.SetTestsPass`). `doctor` gains a `workflows` row (malformed
  FAIL; dangling agent/team/task slug WARN).
- **P3 landed (all four M16 items complete)**:
  - exception-approval review bypass: completing a task (`task_status →
    done`) crosses the `review` step; the bypass routes through the
    approvals queue and is recorded as `tasks.Bypass{Step,Reason,At}`
    (declining refuses). `Progress.Reviewed` = any recorded bypass.
  - packs ship workflows: `pack.toml` `workflows = [...]`, validated
    with `workflow.Parse` before any file lands, written to
    `.dhi/workflows/`, provenance-tracked, removed on uninstall,
    conflict-refused against non-owned files.
  - Settings WORKFLOWS section: browse builtin/local, `n` authors a new
    definition via the strict form (`workflow.Save` validates), `d`
    toggles the workspace default, `v` previews steps. New goldens
    regenerated (rail entry).
  - board: `boardWorkflowLine` shows the task's active workflow + next
    enforced step (or complete/missing).
  - `workflow.Save`/`SaveDefault`/`NewDefinition`/`NextStep`/`Parse`
    write+inspect API added.
- `make verify` green (known flakes unchanged: TestCLIRuntimeEndToEnd,
  TestMemoryAndKBReachTheSystemBlock, clirun TestDetect). Untracked
  `.dhi/agents/dev/` — do NOT commit.

### Session 26 (M15 P3 — MCP tool serving; adapter swap)

- **Gemini adapter deleted** (deprecated); **antigravity (`agy`)**
  adapter added and live-verified on 1.2.11. `agy -p <prompt>
  --output-format stream-json --dangerously-skip-permissions`; events
  `init` / `step_update` (state, step_type user_input|agent_response|
  tool, text_delta, tool_info.parameters.CommandLine, usage) / `result`
  (status SUCCESS|…, response, usage). State root ~/.gemini/
  antigravity-cli (+ ~/.cache/antigravity). Registry now: antigravity,
  claude, codex, copilot, cursor-agent, opencode.
- **MCP loopback server was the real P3 blocker** (`internal/mcp`):
  POST-only + protocol 2024-11-05 made streamable-HTTP clients silently
  drop every served tool. Fixed: GET SSE stream held open for the
  session; POST replies SSE-framed when the client Accepts
  text/event-stream; ProtocolVersion `2025-11-25`; ToolInfo now emits
  lowercase keys (`name`/`description`/`inputSchema`); rpc `error`
  omitempty. Diagnosed by replaying opencode's real requests.
- **MCP delivery seam generalized** (`clirun.CLI`): `MCPConfigFile`
  (optional) + `MCPConfigEnv` + `MCPConfigArgs(configPath, endpoint)`;
  `RunInput.MCPURL`; runtime `serveTools` threads path+endpoint and
  writes a file only when the adapter declares one. Deliveries: claude
  file+argv (`--mcp-config … --strict-mcp-config`), opencode env file
  (`OPENCODE_CONFIG`, merges with the user's global config), codex
  inline argv (`-c mcp_servers.dhi.url="…"`).
- **Live-verified end-to-end** (agent really calls a served tool
  through DHI's loopback server): claude ✓, opencode ✓, codex ✓,
  cursor-agent ✓, copilot ✓. Repro: `DHI_LIVE_MCP=1 go test
  ./internal/agentkit/clirun/ -run
  'TestLive(Claude|OpenCode|Codex|Cursor|Copilot)MCP' -v` (real runs,
  real tokens). `MCPOK` flipped only for those five; antigravity stays
  on the fallback by decision.
- **cursor-agent**: parser was wrong vs its real stream (text nests
  under `message.content[]`; usage is camelCase `inputTokens`; thinking
  deltas on their own subtype) — fixed + live-verified (Tested
  2026.09.26); MCP delivered as a worktree `.cursor/mcp.json` +
  `--approve-mcps`, git-excluded via `excludeFromGit` (info/exclude,
  removed on stop — decision: worktree + git-exclude).
- **copilot**: parser/flags fixed against its real envelope (terminal
  is `result` with top-level `exitCode`; tools are
  `tool.execution_start`/`tool.execution_complete`; assistant text in
  `assistant.message`), live-verified 1.0.88; MCP via worktree
  `.mcp.json` + git-exclude + `--allow-all-tools --disable-builtin-mcps`
  (workspace `.mcp.json` IS loaded even though `copilot mcp list` does
  not surface it).
- **antigravity left on the fallback by decision (2026-09-26).** `agy`'s
  MCP list lives only in the user-global `~/.gemini/config/mcp_config.json`;
  project `.antigravitycli/*` is ignored and no env relocates it
  (`ANTIGRAVITY_APP_DATA_DIR`, `CASCADE_GLOBAL_CONFIG_OVERRIDE` tried).
  Wiring would require mutating the user's global config each turn →
  deferred; `MCPOK=false` by choice, not gap. Revisit with a mirror-HOME
  or transient-register design.
- Known flakes (pass isolated): `TestCLIRuntimeEndToEnd`,
  `TestMemoryAndKBReachTheSystemBlock`, clirun `TestDetect`.
- Untracked `.dhi/agents/dev/` exists — do NOT commit.

### Session 25 gotchas (planning re-base + M14 P4)

- **Identity reads use the HOST git env, not the hermetic one.** The
  managed hermetic config (`GitEnv`) has no `[user]` section by design
  (ADR-0009), so `ResolveIdentity` builds a Runner with
  `Manager.GitIdentityEnv(nil)` (= `Env(nil)`): the user's HOME/global
  config apply, the hermetic shim is still first on PATH. Never route
  identity reads through `ResolveRunner`/`GitEnv` — they'd report unset
  on a machine that has a perfectly good git config.
- **Doctor `identity` is Warn, not Fail, when unset.** The IDE boots and
  agents run; commit paths refuse at use with the SAME message
  (ADR-0011 "refused capability surfaces at use"). The F-029 spec's
  "fails when a commit path would refuse" is read as the use-time
  refusal, not the doctor row.
- **Commit paths refuse when the resolver is nil.** `tasks.Store.Commit`
  checks `identity == nil` BEFORE opening the repo, and the editor panel
  does the same — the refusal names `git config --global user.name`, so
  tests assert on that substring, not a generic error.
- **`fakeGH.CreatePR` now captures the body** (service_test) — the
  signature has a `body` param between title and base; the old fake
  ignored it. Any new GH fake must keep all six params.
- **External-PR bullets are now plain `- text`** (no `**author**:`); the
  reviewer external-publish test asserts `- **` is absent.
- **Planning re-base conventions**: ADRs append-only (0019 supersedes
  0012/0013, does not edit them); feature specs F-030–F-035 match the
  ROADMAP milestones M15–M20; product.md carries the vision/principles.
- Known flakes under full `make verify` remain: the CLI-stub e2e
  (`TestCLIRuntimeEndToEnd`), clirun `TestDetect`, and occasional
  runtime-package timeouts; all pass isolated with `-race` — rerun
  before treating as real.
- **Engine resolution precedence (M15 P0)**: `manifest.Agent.Runtime`
  is the resolved CLI name and is empty exactly when the engine is
  inherited. `runtime.engineName` is the single resolver (manifest
  engine → workspace default → named refusal); `buildEntry` and
  `extendSandboxForRoster` both go through it, so a roster with no
  engine metadata still admits sandbox roots correctly.
- **Marshal derives the engine pair**: callers may set only `Runtime`
  or only `Engine`; `Marshal` computes `wantEngine`/`wantRuntime` for
  the round-trip check, so partial structs still marshal (this bit
  org/pack/settings tests when it was first missed).
- **Settings `engine` is `omitempty`** so a default empty engine does
  not appear in saved config; validation is format-only
  (`cli:<slug>`), registration is checked by runtime/doctor.
- **Served-tool seams must be wired in `cmd/dhi`'s Config literal,
  not just in `serveTools`.** A scripted replace meant to add
  `Git`/`Identity`/`Sessions` to `newAgentRuntime`'s Config silently
  no-matched (different field alignment), so production served those
  tools with nil seams (silent refusal) while every unit test — which
  builds `Deps` directly — stayed green. When adding a served tool:
  edit the Config literal explicitly and grep it back; tests that build
  `Deps` by hand do NOT cover main's wiring.

### Session 24 gotchas (M14 P3)

- **Serving is in-process; approvals are why.** ADR-0017 named a
  `dhi __toolserve` stdio child, but the approvals queue is in-memory
  and the human answers it in the TUI — a child process would need its
  own queue. ADR-0018 supersedes that with `mcp.ServeLoopback` (HTTP on
  an ephemeral 127.0.0.1 port) started per turn. `mcp.ServeStdio` is
  kept in reserve for stdio-only adapters; no `dhi` subcommand exists.
- **The MCP HTTP client must accept `202`.** `HTTPHandler` answers
  notifications (`notifications/initialized`) with 202; the client's
  `write` originally treated any non-200 as an error and handshakes
  broke. 202 = accepted, nothing pending.
- **Nil `serveSession` must not be dereferenced.** `serveTools` returns
  nil when the allowlist has no served slug or the adapter lacks
  `MCPOK`; `cliTurn` now captures `mcpConfig` behind a nil guard
  instead of `defer serve.stop()` / `serve.configPath` (which panics).
- **`MCPOK` is the per-adapter gate.** Only claude declares verified
  MCP wiring today; codex/opencode/gemini/copilot/cursor ignore
  `MCPConfig` entirely and keep the `dhi-action` fallback. `MCPConfig`
  reaches argv only on claude (`--mcp-config … --strict-mcp-config`).
- **`dhi-action` is suppressed per turn when MCP serves.** `cliPrompt`
  takes an `mcp bool`; the bridge contract is advertised only when
  serving is off (avoids double contracts).
- **Served slugs are one source of truth.** `dhitools.Serves(name)` /
  `ServedTools()` drive both the runtime's serving decision and the
  doctor row; `memory_write_notes` was missing from `manifest.
  BuiltinTools` and had to be added (allowlist validation).
- **Doctor `agent-tools` is one row**: OK when idle or all interested
  agents are MCP-capable; Warn naming each agent on a non-MCP runtime.
- **Latent inbox-golden time bomb fixed.** `seedInbox` pinned `b.Now`
  but not `m.now`, so relative stamps drifted from "now" to "6d" a few
  days after the golden was written. Pin `m.now` to the same instant as
  `b.Now` in any fixture that renders relative time.


## Session 22 gotchas (M13)

- **ansi.Width skips escapes itself** — raw styled strings measure the
  same as stripped ones; kit.runeWidth delegates. ansi.Clip is strict
  (a wide rune that would overflow is not written).
- **kit.Modal content height = len(body)+3** (the shadow row). Scroll
  needs Height set; the appended busy/error row stays PINNED outside
  the scroll window. Rail foot is its OWN row (fixed-Height rails
  shrink the row budget; overflow scrolls with the cue riding the
  foot). List group rows are never the cursor — no selectable row in
  the travel direction means the cursor STAYS PUT.
- **kit.Form in-value cursor**: NewTextField prefill sets cur=len —
  DIRECT `.Value = x` writes leave cur at 0 (settings editAgentForm
  reconstructs fields for this reason). Backspace deletes BEFORE the
  cursor; paste arrives as the composed key "paste:<text>".
- **kit.Transcript**: View() []string (rows field/method collision
  renamed); textCol = authorW+8 so the cursor marker eats SLACK, not
  the author label; Tail windows by LINE with cursor-follow so `k`-nav
  never vanishes; human rows carry TabActive (matches the workspace
  convention); markdown rides an injected seam — kit must NOT import
  internal/preview.
- **Mouse**: MouseModeCellMotion set on the shell's tea.View; surface
  coords are body-local (row 1 of the screen = body row 0). Wheel
  synthesizes j/k ×3 through HandleKey with guards (finder, composer,
  terminal, rename/action, insert mode, forms, dialogs never see it).
- **chroma seam** (editor/syntax.go — the ONLY chroma import): kinds →
  theme tokens, never chroma hexes; whole-buffer lex cached on
  textbuf.Buffer.Seq (bumped in snapshotBefore/insertAt/deleteRange —
  NOT a version check against 0, the highlighter carries a done flag);
  cursor/visual lines render plain so rune inversion stays exact;
  unknown lexer/oversize = plain, never fake-colored.
- **floatPopup** covers to the right margin (no cell-splicing) and
  EXTENDS past short buffers (appending rows the panel pads) — the
  first version broke the LSP popup test by clipping the box to a
  2-row base.
- **internal/vt**: SGR passes through INLINE (colors are session
  content, not chrome); newline grows history LAZILY (a trailing \n
  leaves the cursor unmaterialized → Pending() → the "_" prompt
  marker lands on its own row); ESC+charset is 3 bytes (ESC ( B).
- **bus.Now** (injectable clock) — pins transcript stamps in goldens;
  wall-clock minute boundaries made this load-bearing.
- **statusFlash toasts**: 4s TTL from FIRST appearance; identical
  content keeps its stamp (dedupe); form-internal errors stay
  persistent (validation feedback, not a toast).
- **diffRows cache** keyed by layout+file-shape fingerprint + openID —
  the fingerprint alone let two same-shaped reviews alias stale row
  pointers. Benchmarked: warm 4.4µs vs cold 27.5µs (20 files × 40
  lines).
- **theme lint** allows lipgloss.NewStyle + token refs; use
  TextStyle/InfoText/AccentDimText/AccentText/Accent2Bold/Keycap/
  AddWash/DelWash. lipgloss.Style is NOT comparable — flag a wash with
  a bool or compare Kind, never `style == lipgloss.Style{}`.
- Verify FAIL on TestCLIRuntimeEndToEnd = the known CLI-stub flake —
  rerun isolated.

## Gotchas carried (still load-bearing)

1. go-git Push needs a REGISTERED remote; fixtures use bare local origins.
2. Test fakes must fully implement seams; event pumps must NOT re-arm.
3. Read form fields BEFORE closeForm(); waitReply before
   crew.Handle — mirror assertions come from the reply message, not a
   provider call log (the Mock's call log is gone with the engine).
4. bus.History(ch,0) excludes threaded rows.
5. requestTurn must call crew.Handle SYNCHRONOUSLY.
6. Policy rules are ROOT-RELATIVE (ADR-0010); glamor renders H2 `## `.
7. macOS /var→/private/var EvalSymlinks.
8. g-chords are editor-owned; WorkspaceEdit bottom-up; LSP flows
   guard on client.
9. Seatbelt deny-default profiles need the system allows (/System,
   /usr/lib, dyld caches, mach-lookup) or wrapped processes die
   cryptically; network stays policy-engine territory. M8 adds
   per-CLI StateRoots to the rw set — same system-allow list applies.
10. sandbox.go's Sandbox interface (Name/Wrap) is load-bearing —
    never redesign it casually; adapters implement it as-is.
11. runtime guards deny-all by policy default: Guard.Exec tests need
    an explicit exec allow in policy_json.
12. fuzzy.Match and Index.Rank share matchRunes so scores can't drift.
13. Gates that start work from a keypress MUST queue through TakeCmd.
14. `go run` of internal packages from /tmp fails ("use of internal
    package not allowed"); drive via a transient file INSIDE the
    repo, delete after. `go build ./cmd/dhi` drops a `dhi` binary in
    cwd — remember to delete it.
15. Settings layer semantics: zero values in a fileLayer mean UNSET
    (bools needing explicit-false use *bool); strict load rejects
    unknown keys per-layer before merge.
16. doctor must stay runnable on broken installs: use
    settings.LoadBestEffort anywhere diagnostics read configs.
17. runtime.New REQUIRES Config.Sandbox; test harnesses inject
    sandbox.Noop{} explicitly.
18. lipgloss multi-line Render re-pads lines to the longest — style
    multi-line content line-by-line or goldens break (theme.Faint).
19. `theme.Motion` is a variable, not a function (F-012).
20. Manifest Parse takes id from the filename stem; strict decode
    rejects undecoded keys — new manifest keys must land in the
    file struct + validation + round-trip test together.
21. sandbox.Sandbox.Wrap's contract is BINARY-FIRST: argv[0] is the
    wrapped program and the return value is the COMPLETE command
    line (`[wrapper…, --, argv…]`). Never prepend the CLI path after
    wrapping — the session-20 agent bug was exactly that (wrapper
    bits became claude's prompt args → "malformed final line").
    recordingSandbox.lastArg asserts the invariant.
22. runtime.extendSandboxForRoster merges each rostered CLI's
    StateRoots + binary tree (dir, resolved-symlink dir + parent) via
    sandbox.RootExtender BEFORE guards are built, in New and live
    Reload — claude lives under ~/.local and writes ~/.claude, the
    workspace jail alone denies its exec (exit 71, silent).
23. Seatbelt reads are broad by design (bun/node CLIs touch fonts/
    tz/certs; per-CLI enumeration aborts cryptically, SIGABRT no
    stderr): `(allow file-read*)` + explicit credential denies
    (~/.ssh, ~/.gnupg, ~/.aws, ~/.kube, gcloud, azure, .netrc — deny
    wins in SBPL). Writes + exec stay deny-default jailed. Tightening
    = deliberate future ADR, never casual.
24. Live agent verification: `DHI_SMOKE_CLAUDE=1 go test
    ./internal/agentkit/runtime/ -run TestLiveClaudeSeatbeltSmoke`
    (real claude 2.1.177 through the real seatbelt; expect a PONG
    result event). Gate-style like DHI_SMOKE_GIT/DHI_SMOKE_NET.

## Just finished (session 25 — planning re-base + M14 P4)

- Full design session (grilling) locked the "virtual workspace" north
  star and produced: ADR-0019–0022, F-030–F-035, ROADMAP "North star" +
  M15–M20, product.md vision/principles update.
- M14 P4 shipped (F-029): `internal/gitcore/identity.go`,
  `Manager.GitIdentityEnv`, `tasks.Store.SetIdentity`, editor
  `WithIdentity`, review PR-body/bullet changes, doctor `identity` row,
  and tests across gitcore/tasks/doctor/review/editor/reviewer.
- M15 P0 (engine inversion) landed the same session: manifest schema 3
  + engine seam, settings `engine` default, runtime resolution, doctor.
- `make verify` green (the CLI-stub e2e flaked once under load, passed
  isolated and on rerun — known).
- Next: M15 P1 (the IDE tool catalog).

## Just finished (session 24 — M14 P3 complete)

- Commits: M14 P0 58ab4b1, P1 fc75c76, P2 2ea8efc (all pushed to
  local main, ahead of origin). P3 (this session) is in the working
  tree, uncommitted: `internal/mcp/server.go`, `internal/agentkit/
  dhitools/`, runtime serving + doctor row + ADR-0018 + F-028/ROADMAP/
  STATE updates.
- `make verify` green (yes — the race suite runs).
- Next: M14 P4 (F-029 user identity), then the deferred backlog below.

## Open questions for user

- Resolved 2026-09-26: work with the CLIs detected on the machine
  (claude/codex/opencode); cursor/copilot/gemini can be installed during
  implementation. An adapter is selectable as an engine only when it is
  both installed and MCP-verified; until then manifests naming it refuse
  by name (no fixture-first shipping).

## Next up

1. **Optional follow-ons**: provision `dlv` (see "Where we are"); then the
   Deferred lists in F-039/F-040/F-041.
2. **Engine kinds**: `cli:<name>` only (ADR-0024 dropped the `api:`
   path). Reinstating a direct-API engine would be a fresh ADR + spec.
3. **(Deferred, F-026/F-017/F-027/F-020/M11)** — the older, unspecified
   backlog; pick and spec one when wanted.

## Session 19 gotchas (M12)

- **HintBar clips, never wraps**: the keymap segment goes through
  ansi.Clip against the width left by the status segment; compose the
  row from self-contained segments (each with its own chrome bg) or
  the flash's SGR reset kills the bg mid-row.
- **kit.Rail foot sits at the LAST row** (h-1) — at h-2 it overwrote
  the last nav row when content exactly filled Height.
- **Column count strings**: Columns.View returns header+Height rows;
  board lanesH budgets must subtract 1 for the header or the detail
  tail clips under the HintBar.
- **Settings pane geometry**: panel inner = h-2 rows; content pads to
  h-3 + HintBar = h-2 exactly (the old code under-filled by 2 rows).
- **kit.List.Inset renders padding INSIDE the style** (RailDim rows:
  bg+fg one render) — padTo outside the render leaves raw spaces on
  the default background; badge segments carry their own bg style.
- **Color SGR assertions don't work in tests** — lipgloss's test color
  profile may degrade to Ascii; assert geometry + stripped content,
  never escape sequences (faint `\x1b[2m` is the exception).
- **Statusline is per-frame** (`buildStatus()` in compose); the old
  per-switch `a.status` reset is gone. Surfaces opt in via
  StatusContext/StatusHints assertions — nil-safe degradation.
- **Workspace section budgets**: mainPane gives sections h-3 (panel
  inner h-2 minus the HintBar) and the full inner width (w-4, was
  w-6) — activeSectionFor no longer subtracts its own margins.
- **Replay/modal geometry**: activeSectionFor checks `m.replay` FIRST
  (board/channels cases would paint over the modal).

## Session 18 gotchas (M11)

- **kit.Form.Cur() is exported for tests** — the field cursor is
  unexported; typeDialog-style helpers tab until `Cur() == i`.
- **CloseDialog before building flash strings**: `dtarget` is zeroed
  by closeDialog, so capture `target := m.dtarget` first (the team
  delete flash was "team  deleted" until fixed).
- **Board cursors are per-lane** (`boardActive` + `boardCur[4]`);
  flat task indexes are wrong. `s` re-finds the card after SetStatus
  so focus follows it into the new lane; inbox run-jumps select the
  card inside its lane.
- **The board renders lanes even without a task store** (rows all
  empty + the unavailable note) — the early-return version broke the
  "board reads as a board" assertion.
- **activeSectionFor must check `m.replay != nil` first** — the
  explicit secBoard case bypassed the modal replay and the board
  painted over it.
- **Empty lanes get NO placeholder row appended by the board** —
  kit.Columns renders EmptyRow itself; appending one inflates the
  lane header counts.
- **Slack floor geometry**: transW = width − railW − ctxW − 2 (the
  two separator columns); rail/context cells are veil-padded via
  padToANSI (measures ansi.Strip); transcript rows padToANSI'd.
- **Thread-pane wrap width must budget the author prefix** (`width-12`)
  — the prefix is prepended after wrapWords, so wrap-then-prefix
  overflowed and ansi.Clip corrupted a style sequence mid-escape
  (clipPlain cut raw runes; use ansi.Clip everywhere).
- **chatPane keys are width-aware via `lastWidth`** (set per render);
  tests must render once before pressing tab (rail focus is
  width-gated at slackCtxMin).
- **Rail rows render as ONE styled string** — concatenating two
  rendered segments under an outer bg loses the row bg after the
  first segment's SGR reset.
- **Settings autoNext/autoResult use the injectable `m.now`** — the
  autopilots golden is wall-clock dependent otherwise.
- **Confirm dialogs route enter → submitConfirmDialog** — forgetting
  that branch silently closed the dialog without acting.
- **Workspace Init semantics preserved exactly** (goroutine pumps,
  pane resubscribe, armAutopilots; NO direct catchUpAutopilots call —
  launch catch-up rides the due-now tick; adding one double-runs).
- **kit.Modal carries title+lines only for workspace forms** —
  modalLines already render busy/error rows; setting box.Busy/Error
  duplicates them.

## Session 17 gotchas (F-017 / M9)

- **`unread.File` is `.dhi/unread.json`** (full relative path, the
  pack-provenance precedent). An early version used bare `unread.json`
  and wrote `<root>/unread.json`; the doctor suite caught it only
  because its fixture wrote `.dhi/unread.json` directly — keep the
  store and doctor on the ONE constant.
- **Doctor's unread row must stay read-only**: `unread.Open` SEEDS
  (writes) on a missing file. Doctor reads raw bytes + `unread.Decode`;
  the store's Open is the only writer. A read-only diagnostic that
  creates state would mask "fresh install" from "corrupted".
- **`signal()` must hold the mutex** while iterating `subs` — MarkRead
  unlocks BEFORE signaling, so an unlocked iteration raced with
  Subscribe's cancel delete (-race caught it in TestSubscribeFiresOnWrite).
- **Scan's thread rule**: a top-level message whose thread scope
  (`<channel>#<rootID>`) carries a watermark counts as read (max of the
  two limits). Without this, the inbox mention jump (which marks the
  THREAD scope) could never clear a top-level mention row.
- **Snooze keys are (channel, messageID)** — agent messages only.
  Approval/run_failed/in_review items refuse `z` with a named hint
  (snoozing them would need a different keying; noted as a scope cut).
- **`gotoInbox` in tests loops `for m.sec != secInbox`** — a fixed `]`
  count breaks when the test is ALREADY at inbox (form submit leaves
  you there; 8 more `]` lands on autopilots).
- **Snoozed rows stay dim even under the cursor** (parked ≠ urgent);
  the word-wrapped "snoozed until HH:MM" suffix can split across lines —
  assert "snoozed until" and the time separately.
- Editor chat shares the store via `editor.WithUnread` in main; the
  workspace Deps `Unread` field takes precedence, falling back to
  opening its own (tests) — one read state, two surfaces.

P4 (F-016 inbox) landed: `internal/inbox` is a pure aggregation
(`Build(apprs, bus, tasks)`, no state) that lists approvals, unreplied
@you mentions, failed runs on open tasks, and in-review tasks in
severity-then-age order. The INBOX 9th pane is a launcher: `enter`/`o`
jumps to the owning surface (editor chat approvals, CHANNELS thread,
run-replay, Reviewer) via narrow injected seams that degrade to a named
hint when absent. The `!N` statusline segment is recomputed per frame.

## Session 16 gotchas (F-016 / P4)

- **Inbox is pure + per-frame**: `m.inboxItems()` recomputes
  `inbox.Build` on every call (view + `AttentionCount`), so a row
  disappears the frame its home surface resolves it — no read-marks, no
  cache, nothing to invalidate. The `!N` statusline reads the same
  `AttentionCount()` via an interface assertion in `App.compose()`, so it
  clears in lockstep. Keep `Build` side-effect free (it is the
  table-tested contract).
- **Mention thread rule**: "replied" means a later `Author == bus.Human`
  message in the SAME thread — `repliedByYou(thread, i)` scans
  `thread[i+1:]`. A top-level DM message IS its own thread
  (`bus.ThreadOf` = own id), so a plain new top-level message does NOT
  close it; only a threaded reply (`Thread: dm.ID`) does. Tests assert
  both the close-by-threaded-reply and the not-closed-by-top-level cases.
- **Jump seams are injected closures**, not surface refs: workspace
  `Deps` carries `OpenChat func() bool` + `OpenReview func(id) bool`
  (main wires them to `app.FocusEditorChat()` / `app.SelectReviewer(id)`
  which assert `FocusChat()` / `SelectReview(string) bool` on the editor /
  reviewer surfaces). A nil/false seam degrades to a named `m.inboxHint`
  rendered via `theme.WarningText()` — visible, never silent. Mention +
  run jumps are internal (chatpane.openAt / openReplay), no seam needed.
- **INBOX is the 9th pane (secInbox)**; `TestSectionCyclingWraps` was
  updated so `[` from the first wraps to inbox and 8 `]` reach it.
  Inbox rows word-wrap at the pane width (`wordWrap` in view.go: break at
  spaces, hard-break overlong tokens); the kind glyph (◆ approve / ✗
  run_failed / ✓ in_review / @ mention) + cursor are prefixed per-line.
- `chatPane` must be built from the bus BEFORE the mention jump test
  asserts `openAt` — `newChatPane` starts with an empty channel rail;
  `refreshPaneRail()` populates it. Without that, `openAt` returns false.
- App `compose()` builds a LOCAL copy of the statusline (`status :=
  *a.status`, copies `Left`) before prepending the `!N` segment — never
  mutate `a.status.Left` in place or it re-prepends every frame.

## Session 15 gotchas (F-015 / P3)

- Autopilot **execution is a bus post**, not a direct agent call: run
  now / catch-up / ticks all post `bus.Message{Channel:"dm:<agent>",
  Author: bus.Human, Text:"[autopilot <slug>] <prompt>"}` then
  `rt.Handle(ctx,msg)` in a goroutine. Success = `MarkRan(slug, now)`
  ONLY after the turn returns, so a crash mid-turn never marks ran and
  catch-up re-fires exactly once (persist-before-visibility).
  `bus.Post` is synchronous and stamps `m.At = time.Now()` itself — tests
  observe the recorded posts (no goroutine sleeps).
- **Dangling agent** (not in Store.ids): run_autopilot_now refuses with
  `"agent <x> not on roster (recheck autopilot card or roster)"` and is
  NOT marked ran — the named fix is the ADR-0011 no-guess rule on the
  UI surface too. Catch-up skips (never refuses) dangling cards.
- `NextArm` is the ONLY arming input: interval → `now + every` (never
  ran → now), daily/weekly → next weekday instant since last mark ran,
  paused card → never arms. Ticks re-arm via `autopilotTickMsg`
  (armSeq guard = one chain). Paused/absent store → `nil` cmd = no
  chain. In-session ticks run ONLY while Workspace is the active surface
  (App routes async msgs to Active); catch-up covers boot.
- Launch catch-up = Workspace `Init()`, not "after gate release" — the
  gate may not exist at all (gate only on block/offer/bootstrap), and
  App.Init runs every surface's Init at boot. Catch-up runs the due set
  in slug order, exactly once (posts are synchronous, so slug-order is
  testable without sleeps).
- AUTOPILOTS is the 8th pane (secAutopilots, after secInspect); `[`
  from the first section wraps to it. Columns: name/agent/schedule/
  next-due/last-result; next-due shows "due" when due-last-checked,
  else `Next` formatted (interval "in 10m", daily "today 09:00",
  weekly "Fri 17:00"), last-result = newest agent run status else
  "ran HH:MM" (LastRun) else "-". Widths: 20/12/28/16 — keep content
  under them or pads collapse (golden `workspace_autopilots`).

## Session 14 gotchas (F-014 / P2)

- `tasks.Run.Runtime` is now stored prefixed (`cli:claude`); run decode
  is strict — a hand-edited card with a bad `[[run]]` status refuses the
  whole card (F-011 strict-data spirit) AND gets a line-precise warning
  from doctor `runs/store` via `tasks.CheckRuns` (which re-parses raw
  lines — validateRun messages map to the offending field's line).
- Rollup cost math: `HasCost` is the declared `cost:false` marker; older
  cards written before the field decode as cost-less → sums are marked
  "partial" rather than pretending to know the cost (ADR-0011: never
  guess). `-1` token runs never leak zeroes: `TokPartial` flags them.
- Replay pane is modal on `workspace.sectionKey` AFTER `[`/`]` handling
  so section switching still works; j/k/g/G scroll (G = bottom), esc
  closes; all other keys are swallowed so card state can't mutate
  behind the pane. Replay re-renders/wraps on geometry change
  (`width/height` cache on `runReplay`).
- `flashErr` messages are only visible while a modal is open (form.kind
  fNone = invisible) — test the `m.form.err` value, not the rendered
  output, for refused-key assertions.
- Golden gotcha: the missing-transcript golden embeds an absolute
  `t.TempDir()` path; it's stable because Go seeds temp dir names per
  test identity — regenerate goldens rather than hand-editing.

## Session 13 gotchas (wave 3)

1. All three wave-3 contracts are DOCUMENTED, not live-verified —
   cursor-agent's stream-json (system/assistant/tool_call/result),
   copilot's session JSONL envelope (data.content/toolRequests,
   tool.execution_end.result), gemini's stream-json timeline
   (init/message/tool_use/tool_result/error/result). Each adapter
   carries its live-verify checklist; the terminal event always gets
   `last_message` stitched on because none of the three put the final
   summary text on their terminal result event.
2. copilot's JSONL nests name/result under `data` (tool.execution_end
   has `data:{name,result}`), not top-level — reading top-level fields
   silently matched nothing.
3. Doctor + goldens needed no changes with 6 adapters: doctor iterates
   the registry generically and the golden surfaces never render the
   full runtime set.

## Session 12 gotchas (wave 2)

1. The `CLI` adapter is a struct of function fields (claude.go), not an
   interface — new adapters like codex.go must follow the struct shape
   exactly (`ParseStream func(io.Reader) <-chan StreamEvent`, `Finalize
   func(string) (string, Usage, error)`), and register in `allAdapters()`
   (declared once, in claude.go).
2. codex never puts the final-text and usage on one line:
   `turn.completed` has usage but no text, the last assistant reply is a
   separate `agent_message`. Adapters must stitch the summary onto the
   terminal event themselves (a normalized payload with `last_message`)
   so `Finalize` gets both (same for opencode's stop `step_finish`).
3. codex `item.started` AND `item.completed` both carry the same
   `command_execution` — emitting both would double the transcript
   rows, so the codex parser shows commands on `started` and only
   surfaces failures on `completed`.
4. opencode emits `tool_use` (not `tool`): `part.type == "tool"`,
   fields `part.tool`, `part.state.metadata.exit`. exit != 0 or
   status error ⇒ EventError.
5. codex reports no cost (HasCost=false); opencode reports cost only
   when the provider emits it (0 when unconfigured) → HasCost = cost > 0.
6. Retry state lives in a package var `cliRetryBackoff` (default 30s);
   runtime tests set it to 1ms + restore. The retry notice posted to the
   thread is prefix-matched in tests, not equality-matched (it embeds
   the backoff duration).
7. `rt.Handle` dispatches async goroutines; `rt.Turn` is the synchronous
   error-returning path — retry tests assert transcript files/history
   after `Turn` returns, not via Handle.
8. The "unknown runtime" manifest-test fixture previously used
   `runtime = "codex"` as its invalid value — every adapter addition
   turns a former negative fixture valid. Grep for the CLINames when
   adding adapters.

## Session 11 gotchas (engine removal)

1. `/bin/sh` echo is xpg_echo on macOS: `echo "a\nb"` emits a literal
   `\n`. Fixture stubs must use `printf '%s\n'` (and for any JSON line
   built from the prompt, build it in Go or awk-escape — never `$2`
   raw, or embedded newlines in the prompt produce invalid JSONL).
2. BSD sed (macOS) does not accept `:a;N;$!ba`. Use awk for
   newline-joining (or keep stub JSON single-line via Go-side
   escaping in `stubcli.FixedReply`).
3. A fixture `claude` needs system dirs in PATH (`/usr/bin:/bin`) for
   its own helpers (base64/awk) to resolve — a PATH-only CLIEnv makes
   the stub hang.
4. `Approvals.remove()` had a genuine missing-unlock bug (lock never
   released) revealed when the rewritten turn tests exercised cancel;
   fixed with `defer`. `wait` is now exported as `Ask`.
5. Roster/org/pack/workspace-surface fixtures all construct manifests
   in Go — every one needs `Runtime: "claude"` (or `runtime =`
   "claude" in TOML) or strict-parse/marshal self-check fails.
6. Editor/reviewer e2e tests were rebuilt from `provider.Mock` to the
   real runtime + `stubcli.FixedReply` stub — F-005 acceptance flow
   survives unchanged on a fake PATH (the reviewer/chat seams didn't
   move).

## Session 10 gotchas (P0 research)

1. Headless contracts VERIFIED on this machine (2026-09-08):
   claude 2.1.177 (`-p --output-format stream-json --verbose`,
   terminal `result` carries `total_cost_usd`+`usage`), codex-cli
   0.147.0 (`exec --json -C <dir> --sandbox danger-full-access
   --dangerously-bypass-approvals-and-sandbox` — that flag is
   documented as "for environments that are externally sandboxed",
   i.e. made for our seatbelt wrap), opencode 1.18.25 (`run
   --format json --dir <dir> --title <slug>`).
2. gemini/cursor-agent/copilot are NOT installed here — wave 3
   adapters are fixture-first; their live-verify checklists (version,
   flags, stream shape, cost location) must be filled in the adapter
   file before the doctor row may report OK.
3. DHI has no LICENSE file (all-rights-reserved) — flagged to the
   user in the plan discussion, no decision recorded yet; do not
   publish DHI code snippets as reusable upstream prior art until
   that's settled.
4. Workspace view panes: secMembers secOrg secPacks secStandards
   secChannels secTasks secInspect (view.go sectionID) — F-015 adds
   secAutopilots (8th), F-016 adds secInbox (9th); rail counts +
   sectionSwitcher tests iterate 0..secCount, so every insertion
   shifts nothing (append at the end) but label()/count cases grow.
5. Task card = internal/tasks (Task struct, ChangeSet,
   RecordChangeSet, AttachFn/DetachFn, Subscribe) — `[[run]]`
   records extend the card TOML there; the runs dir is
   `.dhi/agents/<id>/runs/` next to memory journals.
6. (void, ADR-0013) runtime.Config had a Providers map + Turn branch —
   the provider layer is deleted; Turn is now a thin CLI dispatcher.
7. (void, ADR-0013) provider.Event had no usage field — there is no
   provider.Event anymore; claude's terminal `result` carries
   `total_cost_usd` + `usage`, and the `[[run]]` schema is
   `cli:<name>` only (F-014).

## Gotchas carried (still load-bearing)

1. go-git Push needs a REGISTERED remote; fixtures use bare local origins.
2. Test fakes must fully implement seams; event pumps must NOT re-arm.
3. Read form fields BEFORE closeForm(); waitReply before
   crew.Handle — mirror assertions come from the reply message, not a
   provider call log (the Mock's call log is gone with the engine).
4. bus.History(ch,0) excludes threaded rows.
5. requestTurn must call crew.Handle SYNCHRONOUSLY.
6. Policy rules are ROOT-RELATIVE (ADR-0010); glamor renders H2 `## `.
7. macOS /var→/private/var EvalSymlinks.
8. g-chords are editor-owned; WorkspaceEdit bottom-up; LSP flows
   guard on client.
9. Seatbelt deny-default profiles need the system allows (/System,
   /usr/lib, dyld caches, mach-lookup) or wrapped processes die
   cryptically; network stays policy-engine territory. M8 adds
   per-CLI StateRoots to the rw set — same system-allow list applies.
10. sandbox.go's Sandbox interface (Name/Wrap) is load-bearing —
    never redesign it casually; adapters implement it as-is.
11. runtime guards deny-all by policy default: Guard.Exec tests need
    an explicit exec allow in policy_json.
12. fuzzy.Match and Index.Rank share matchRunes so scores can't drift.
13. Gates that start work from a keypress MUST queue through TakeCmd.
14. `go run` of internal packages from /tmp fails ("use of internal
    package not allowed"); drive via a transient file INSIDE the
    repo, delete after. `go build ./cmd/dhi` drops a `dhi` binary in
    cwd — remember to delete it.
15. Settings layer semantics: zero values in a fileLayer mean UNSET
    (bools needing explicit-false use *bool); strict load rejects
    unknown keys per-layer before merge.
16. doctor must stay runnable on broken installs: use
    settings.LoadBestEffort anywhere diagnostics read configs.
17. runtime.New REQUIRES Config.Sandbox; test harnesses inject
    sandbox.Noop{} explicitly.
18. lipgloss multi-line Render re-pads lines to the longest — style
    multi-line content line-by-line or goldens break (theme.Faint).
19. `theme.Motion` is a variable, not a function (F-012).
20. Manifest Parse takes id from the filename stem; strict decode
    rejects undecoded keys — new manifest keys must land in the
    file struct + validation + round-trip test together.
21. sandbox.Sandbox.Wrap's contract is BINARY-FIRST: argv[0] is the
    wrapped program and the return value is the COMPLETE command
    line (`[wrapper…, --, argv…]`). Never prepend the CLI path after
    wrapping — the session-20 agent bug was exactly that (wrapper
    bits became claude's prompt args → "malformed final line").
    recordingSandbox.lastArg asserts the invariant.
22. runtime.extendSandboxForRoster merges each rostered CLI's
    StateRoots + binary tree (dir, resolved-symlink dir + parent) via
    sandbox.RootExtender BEFORE guards are built, in New and live
    Reload — claude lives under ~/.local and writes ~/.claude, the
    workspace jail alone denies its exec (exit 71, silent).
23. Seatbelt reads are broad by design (bun/node CLIs touch fonts/
    tz/certs; per-CLI enumeration aborts cryptically, SIGABRT no
    stderr): `(allow file-read*)` + explicit credential denies
    (~/.ssh, ~/.gnupg, ~/.aws, ~/.kube, gcloud, azure, .netrc — deny
    wins in SBPL). Writes + exec stay deny-default jailed. Tightening
    = deliberate future ADR, never casual.
24. Live agent verification: `DHI_SMOKE_CLAUDE=1 go test
    ./internal/agentkit/runtime/ -run TestLiveClaudeSeatbeltSmoke`
    (real claude 2.1.177 through the real seatbelt; expect a PONG
    result event). Gate-style like DHI_SMOKE_GIT/DHI_SMOKE_NET.

## Just finished (session 21 — agent connection fix + hint dedup)

- **Agent "unable to connect" FIXED** (commits a2216c8, 10971b2):
  cliSpawnOnce now wraps binary-first argv (bug 1), and
  runtime.extendSandboxForRoots admits rostered CLI state+binary roots
  via sandbox.RootExtender before guards build (bug 2 — seatbelt had
  never actually engaged for agent spawns; tests masked it via Noop).
  Live-verified: real claude through the real seatbelt returns PONG +
  usage. Hint-dedup from M12 feedback landed: StatusHints removed
  everywhere, channels hints render once via chatPane.hints().
- Working tree clean; M11+M12+this fix all committed. Next actions in
  "Next up" below.

## Just finished (M12 — coherent UX, complete)

- kit: HintBar (chrome bottom row: status + clipped keymap, exact
  width), Rail (shared nav sidebar: inset rows, counts/badges,
  cursor, foot), breakpoints WCompact/WDock/WWide, Column.Accent,
  List.Inset.
- theme: BgChrome (dark #262F3E / light #E6E0D0) + ChromeBar/
  ChromeStatus/RailDim/RailMuted.
- Settings: left-rail IA; workspace/ideator/reviewer rails on the
  shared primitive; all top-of-body keymap rows deleted; chrome
  HintBar pins status+keys at every pane foot.
- Statusline contextual: kit.ModeChip + StatusContext/StatusHints
  interface assertions on all five surfaces; rebuilt per frame in
  app.buildStatus.
- Responsive: full-width stacks 60–83 cols; board detail side-by-side
  at >=120; sections use the full panel inner width.
- Goldens regenerated deliberately across kit/app/settings/workspace/
  ideator/reviewer/editor.

## Session 17 gotchas (M10)

- **`runtime.Reload` had zero callers** — crew changes never went live.
  The fix is ONE injected seam (`reloadRoster` closure in main →
  `LoadRoster` → `Reload`), wired into Settings CRUD, the ORG pane
  crew ops, and the import flow. Runtime tests prove the contract
  (manifest on disk → @mention routes without restart).
- **Settings row math**: the panel inner height is h−2; strip(1) +
  blank(1) + content + blank(1) + foot(1) → pad content to h−6 or the
  foot clips. `SetContent` REPLACES content — one call only.
- **Panel width clips long lines** (no wrap) — assert errors on the
  model state + a short visible marker, never the full message.
- **`stubcli.FixedReply` must single-quote the JSON** — double-quoted
  sh mangles backticks (command substitution) in any reply carrying
  markdown fences, and backslash-escapes pass through literally in
  single quotes, so no escaping beyond the `'\''` dance.
- **Toolbridge design**: the neutral `StreamEvent` has no structured
  tool args and run-to-completion CLIs can't receive mid-turn results —
  so actions parse from the FINAL message (` ```dhi-action ` blocks,
  the suggestion-block pattern) and results post to the thread for the
  next turn. One code path for all six adapters.
- **Every bridge action goes through `Approvals.Ask`** — tests MUST
  resolve (poll `List()` → `Resolve(id, true)`) or the turn goroutine
  blocks forever and the 5s waits flake. Full-suite CLI-stub runs can
  still flake TestDetect/TestDM under load — rerun in isolation.

## Open questions for user

- LICENSE: decided 2026-09-09 — **MIT** (LICENSE file + README; the
  go.mod `license` directive is dropped — this toolchain rejects it).
  No longer blocking upstream sharing.
- Wave-3 CLIs (cursor-agent, copilot, gemini) aren't installed on the
  dev machine — do you have accounts/installs for live verification,
  or should wave 3 stay fixture-only until you install them?

## Next up

1. **Wave-3 live verify** (needs installs): once cursor-agent/copilot/
   gemini are on the machine, run a real task per adapter, fill each
   adapter's live-verify checklist + set `Tested`, then doctor reports
   OK. Until then the adapters stay fixture-first and doctor marks a
   detected version untested (FAIL), never a guess.
2. **(Deferred, F-017)** snooze-expiry push notifications, per-message
   read granularity, multi-human read states, bulk "mark all read";
   inbox items from autopilot completions / doctor regressions.
3. **(Deferred, F-020)** MCP-style third-party tool registries;
   per-agent env/secrets editing in Settings; a curated remote agent
   registry for F-019 discovery.
4. **(Deferred, M11)** per-agent env/secrets editing rides the AGENTS
   profile; board drag-free reordering (move-card between lanes beyond
   `s` cycling); doctor rows for the new settings sections; the F-024
   `clip()` note — all truncation now goes through ansi.Clip.
