# DHI ROADMAP

Status legend: `[ ]` planned · `[~]` in progress · `[x]` done.
Update this file **and** [STATE.md](STATE.md) at the end of every session.

## Product shape — five views

```
1 Workspace (boot) › 2 Editor › 3 Ideator › 4 Reviewer › 5 Settings
```

Feature specs: [F-003](docs/features/F-003-workspace.md) Workspace ·
[F-002](docs/features/F-002-editor.md) Editor ·
[F-004](docs/features/F-004-ideator.md) Ideator ·
[F-005](docs/features/F-005-reviewer.md) Reviewer ·
[F-006](docs/features/F-006-settings.md) Settings

---

## M0 — Skeleton & design system ✅ (2026-08-23)

- [x] Repo scaffold `github.com/drjzlyan/dhi`, Go 1.26, Bubble Tea/Lip Gloss v2 (`charm.land`)
- [x] Theme token system (`internal/tui/theme`) + raw-color lint enforcement test
- [x] Kit primitives: Panel, Tabs, StatusLine, List, Center (`internal/tui/kit`)
- [x] App shell: surface registry, router, global keys, help overlay
- [x] Golden-file snapshot harness (`internal/testutil/golden`, ANSI-stripped)
- [x] CI (vet + race tests + golangci-lint), Makefile, docs/ADRs 0001–0007
- [x] Five-view IA alignment: Workspace boot view w/ centered brand hero
      (`internal/tui/branding`), placeholders for all views; Home removed

## M1 — Hermetic toolchain & workspace domain *(foundation for every view)*

- [x] `toolchain.Manager`: resolve → download → sha256 verify → extract → activate → lockfile
- [x] Registry manifest embedded in binary; production pins for ripgrep 15.2.0,
      uv 0.12.5, node 24.19.0 LTS (darwin/arm64 + linux/amd64); git excluded
      per ADR-0008 (go-git). Live-artifact smoke test behind DHI_SMOKE_NET=1
- [x] XDG-isolated prefix `~/.local/share/dhi`; shim links + `Manager.Env()`
      PATH seam for child processes only
- [x] Animated Bootstrap surface (event-driven, deterministic in tests,
      reuses `branding`) + shell gate wiring on first run (`app.SetGate`)
- [x] `dhi doctor [--json]` check suite shared with in-app health panel
      (`internal/doctor`; human + JSON output wired in `cmd/dhi`)
- [x] Path-jail sandbox + permission policy engine (`internal/sandbox`) + OS-sandbox seam
- [x] Workspace domain: multi-repo model, `.dhi/workspace.toml`, VPath resolver;
      `.dhi/` dir-schema reservation for agents/memory/knowledge/channels/tasks
- [x] Tests: httptest fixture server, tamper cases, doctor JSON assertions

## M2 — **Editor core** (F-002) + Settings skeleton (F-006)

Status: complete (2026-08-23). Deferred to later milestones: syntax
highlighting, multi-tab terminal extras, worktree ops (M5), rich LSP
features (M7).
- [x] Multi-repo nav tree grouped by member repo; fuzzy find; ripgrep
      fan-out search (`surfaces/editor`, `internal/fuzzy`, `internal/search`;
      rg runs from the hermetic shim, no host fallback)
- [x] Modal editor MVP: normal/insert/visual/command, motions, d/c/y,
      `:w :q :wq :e` (`internal/textbuf`, TUI-free) + multi-buffer tabs
      with :bn/:bp/:b switching and a tab strip
- [x] PTY terminal drawer: one cwd-pinned tab per member repo (+ alt+n
      extra tabs), DHI toolchain PATH via Manager.Env; ANSI-stripped
      scrollback MVP (full VT emulation deferred to M7 polish)
- [x] Markdown preview (GitHub-style via glamour; ctrl+g on .md buffers,
      live re-render on edit)
- [x] Git view MVP (go-git, ADR-0008): status/stage/unstage/commit +
      log in a ctrl+j bottom panel; per-buffer repo selection
- [x] LSP foundation: minimal stdio JSON-RPC client (`internal/lsp`),
  servers resolved via toolchain shims; didOpen/didChange, diagnostics
  in gutter + title chip, ctrl+space completion popup. Go pinned in the
  registry (go1.27.0, digests cross-checked vs go.dev/dl) and gopls
  builds hermetically from source through it (`BuildInstall`, live
  smoke `DHI_SMOKE_BUILD=1`) since upstream ships no binaries
  (golang/go#79066); bootstrap auto-build + richer features track later
- [x] Settings skeleton: typed TOML schema, defaults<user<workspace
      precedence, unknown-key doctor warnings, live theme switch
      (`internal/settings`, real Settings view); keybinding overrides +
      remaining sections track later milestones

## M3 — Agent runtime → chat sidebar in Editor

Status: complete (2026-08-24). Deferred to later milestones: marketplace
pack installs + org UI (M4), embedding retrieval (ADR-0007 seam), richer
streaming render in sidebar (M7 polish).

- [x] `agentkit` manifest spec + validation; Provider iface (Anthropic
      SSE adapter, hand-rolled, httptest-verified + scripted Mock sharing
      one conformance suite) (`internal/agentkit/manifest`,
      `internal/agentkit/provider`)
      — package removed wholesale by ADR-0013 (2026-09-09); turns run
      through host CLIs via `internal/agentkit/clirun`.
- [x] Namespaced VPath tools behind path-jail policies (read/write/list/
      search; Ask decisions park in an approvals queue consumed by the
      sidebar); MCP client stdio+http bridged into the same guarded
      registry as `mcp__<server>__<tool>` (`internal/agentkit/tools`,
      `internal/mcp`)
      — tool registry removed (ADR-0013); approvals queue + `internal/mcp`
      retained (IDE-tool bridge is the forward path).
- [x] Message bus (channels/DMs/threads, mention-triggered turns via the
      turn engine, JSONL persistence + replay) (`internal/agentkit/bus`,
      `internal/jsonl`, `internal/agentkit/runtime`)
- [x] Per-agent memory (journal.jsonl + notes.md) + shared KB w/ rg
      retrieval behind `KnowledgeStore`, review/auto contribution policy
      (`internal/agentkit/memory`, `internal/agentkit/knowledge`)
- [x] Editor chat sidebar: ctrl+a right panel, roster channels (#general +
      per-agent DMs), apply-suggestion→buffer (^f), keyboard approvals
      y/n (`surfaces/editor/chat.go`); doctor roster/env checks

## M4 — **Workspace full** (F-003) ✅ (2026-08-25)

Phased delivery; each phase landed on green `make verify`. Design
decisions: ADR-0009 (hermetic minimal git for worktrees), layered
coding standards (guidance-only, defaults→team→agent, injected at
prompt assembly). Deferred to M7: unread markers, richer transcript
rendering, Settings-section integration of standards editing.

### P0 — Hermetic git spike ✅ (2026-08-24)

- [x] ADR-0009: supersedes ADR-0008's git exclusion for worktree ops;
      go-git keeps clone/fetch/status/commit; CLI owns worktree lifecycle
- [x] `toolchain.Manager.GitEnv/GitBin/EnsureGitConfig`: shim-first PATH +
      hardening (`GIT_CONFIG_NOSYSTEM=1`, `GIT_TERMINAL_PROMPT=0`, managed
      global config w/ empty hooks dir); user terminals unaffected
- [x] `gitcore.Runner`: exec seam — Version, WorktreeAdd/List/Remove/
      Prune over porcelain; 2-min per-invocation timeout; no host fallback
- [x] Live smoke `DHI_SMOKE_GIT=1` round-trip validated on darwin/arm64
      against real git 2.55.0 built via `scripts/build-hermetic-git.sh`
      (4.2 MB binary, OS-provided libs only)
- [x] Doctor git suite (shim/version-pin agreement) wired into `Run()`
- [x] `.github/workflows/release-git.yml`: builds artifacts from pinned
      upstream source (NO_CURL NO_EXPAT NO_GETTEXT NO_PERL NO_TCLTK)
- [x] Fully automated pin pipeline: GPG-verified build (kernel.org
      detached sig vs pinned release-key fingerprint) → release publish
      → auto-PR re-hashing uploads into `registry/manifest.json`
      (`scripts/pin-git-manifest.py`, sidecar-checked, other tools
      untouched) — human work reduced to dispatch + merge
- [x] **Done:** `release-git` for v2.55.0 dispatched, pin PR merged,
      shim locked (`dhi doctor` reports hermetic git v2.55.0)

### P1 — Member management ✅ (2026-08-24)

- [x] `internal/workspace`: roster guarded by RWMutex (`Members()`
      snapshot), atomic `Save` (relative paths preserved under root),
      `AddMember`/`RemoveMember`/`RenameMember` persisting before
      visibility; last-member invariant; change events via `Subscribe`
- [x] Live re-resolution: editor watches roster changes — tree roots,
      search roots, fuzzy index rebuild; buffers/terminal sessions of
      removed members close; no restart
- [x] Workspace view: members pane (`a` add local-path-or-git-URL,
      `r` rename, `d` remove-with-confirm; working trees never deleted);
      add-by-URL clones async via go-git into `<root>/<name>` with
      half-clone cleanup; remaining sections render as dim roadmap rows
- [x] `gitcore.Clone` (in-process, ADR-0008/0009: network stays go-git)

### P2 — Org + marketplace + coding standards *(services landed; UI next)*

- [x] F-008 spec (`docs/features/F-008-marketplace.md`)
- [x] `.dhi/org.toml` sidecar registry (teams, leads; strict decode;
      atomic persist-before-commit; change subscriptions)
      — `internal/agentkit/org`
- [x] Agent CRUD: manifest Marshal/WriteFile validate-on-write round-trip;
      archive = move to `.dhi/agents/.archived/` (LoadDir skips dirs);
      restore; `internal/agentkit/org` crew ops + tests
- [x] `Runtime.Reload(roster)` — rebuild entries then swap under lock,
      in-flight turns finish on old entries; `Changes()` ping; editor
      chat sidebar refreshes channels on reload
- [x] Marketplace packs: pack.toml v1 (strict), local-path + git installs
      (go-git clone → temp → validate-all-then-install), same-pack
      idempotent update, cross-pack conflict refusal, provenance in
      `.dhi/marketplace.json`, uninstall-exactly-recorded
      — `internal/agentkit/pack`
- [x] Coding standards: built-ins → workspace → team(s) → agent layers
      (extend|replace), fresh-per-turn resolution, injected after
      grounding in `runtime.prompt()` behind Config.Standards+Org,
      write API validates slugs, doctor suite warns on parse failures +
      dangling team/agent refs — `internal/agentkit/standards`
- [x] UI (Workspace view): `[`/`]` section switcher over MEMBERS · ORG ·
      PACKS · STANDARDS; team create/edit/delete modals (lead, CSV
      membership); agent create form + archive confirm + restore;
      pack install modal (async, path|git) with uninstall confirm and
      provenance listing; standards editors per layer (CSV rules,
      extend/replace toggle via ←/→) with effective-block preview
      (`v`) resolving builtins+layers for any agent id
      — Settings-section integration deferred (single-host surface is
      the Workspace view; revisit if a second consumer appears)

### P3 — Channels UI (Slack floor) ✅ (2026-08-25)

- [x] CHANNELS section on the Workspace view (fifth `[`/`]` pane):
      rail = #general seeded + `#<team>` channels from the org registry
      + sorted DMs per rostered agent; selection survives rail rebuilds
- [x] Transcript with message cursor, word-wrap, thread drill-down
      (`t` opens root+replies view, `c` back; bus keeps threaded rows
      out of the top-level channel by design)
- [x] Composer (`i` focus, esc blur) posting as "you"; mentions/DMs
      route through a narrow `turnHandler` seam satisfied by
      *runtime.Runtime — posting works crew-less too (bus now created
      for every workspace in cmd/dhi, shared with the runtime)
- [x] Task-card refs: deferred to P4 where cards exist; transcript tags
      threaded replies with ↳ today

### P4 — Tasks ↔ ChangeSets + kanban ✅ (2026-08-25)

- [x] `internal/tasks`: per-card TOML under reserved `.dhi/tasks/<slug>.toml`
      (title/status backlog|active|in-review|done/assignee/team/thread
      binding/[[changeset]] records); strict decode, atomic persist-
      before-commit, Subscribe pings, malformed cards → store warnings
- [x] Worktree binding behind an injectable AttachFn/DetachFn seam:
      cmd/dhi wires gitcore.Runner (worktree add at
      `.dhi/tasks/<slug>/<member>` on `task/<slug>` branches, safe
      remove + prune); pre-registry-flip installs degrade with a visible
      "seam unavailable" error; card removal never deletes worktrees
- [x] TASKS section UI (sixth pane): grouped flow-order list with
      selected-card detail line (changesets, thread ref), n new / s
      cycle status / a assign / w attach / t bind-thread / x remove
- [x] Doctor tasks suite: malformed cards + dangling assignee/team/
      member refs warned by name

### P5 — Inspection + attach-points ✅ (2026-08-25)

- [x] `internal/agentkit/profile`: per-agent aggregation over
      independent sources (roster manifest, org teams, task store,
      bus activity timeline newest-first, memory journal+notes,
      KB contributions via new Store.ContributionsBy, layered
      standards block); every source degrades independently
- [x] INSPECT section (seventh pane): roster list with one-line
      summaries; enter/v expands the profile — identity+current work,
      model/tools/system, teams, activity, memory, KB, standards
- [x] Attach-point seams: `profile.Roster` (AgentIDs+Manifest) and
      wsview `turnHandler` both satisfied by *runtime.Runtime;
      editor chat + channels floor consume only these narrow
      interfaces, so M5 Reviewer / M6 Ideator plug in without churn

## M5 — **Reviewer full** (F-005) ✅ (2026-08-26)

Phased delivery P1–P6; each phase landed on green `make verify`.
Design decisions: PR objects fetched via go-git (`refs/pull/N/head` →
`refs/dhi/pr/N`) while metadata/diff/posting ride the host `gh` CLI
(doctor warns when absent); every review gets a dedicated worktree at
`.dhi/reviews/<id>/<member>` on a `review/<id>` branch so reviewing
never dirties working copies.

- [x] Diff engine (`internal/gitdiff`): unified-diff parser →
      GitHub-style file/hunk/line model + side-by-side pairing;
      golden fixtures; live-git round-trip validated
- [x] Review domain (`internal/review`): targets branch|worktree|pr,
      injectable worktree seam (gitcore wiring in cmd), gh seam,
      go-git Fetch/RemoteURL/Branches additions, TOML cards under
      `.dhi/reviews/` (threads, comments, viewed marks, pending batch,
      bus-thread correlation), orchestration service with raw-patch +
      parsed-diff production
- [x] Reviewer surface replacing the placeholder: REVIEWS · FILES ·
      DIFF panes, BOTH layouts (unified/side-by-side toggle `\`,
      auto-stacked columns, tab-expanded width math), hunk/file jumps,
      viewed marks, new-review modal (branch/worktree/PR)
- [x] Comments UI: line/hunk/file-level composer (`c`), thread
      drill-down (`t`) with reply/edit/delete/resolve, pending batch
      submit (`s`); drafts mutable, submitted immutable
- [x] Agent participation: @mentions dispatch through bus+runtime and
      replies mirror into threads live (MockProvider e2e per F-005);
      complete-agent-review mode (`A`) posts the diff to the review
      channel for a full pass; unmatched replies become file-level
      threads authored by the agent
- [x] Completion flows: post to PR via gh with agent attribution (`P`),
      dispatch fixer task bound to the SAME review worktree via new
      tasks.RecordChangeSet (`F`), open-in-editor handoff
      (`editor.OpenPaths` + `app.OpenInEditor`, key `e`); doctor gh check

### M5.x — PR round-trip addendum ✅ (2026-08-26)

- [x] Push + PR creation (`gitcore.Push/IsDirty`, `GH.CreatePR`,
      `Service.CreatePRForBranch/CreatePR`): pushes the worktree branch
      (go-git network path; `gh auth token` → BasicAuth) and opens a PR,
      refusing visibly on dirty trees; review cards link back
      (`Kind=pr`, `PRNumber`, `PRURL`) which lights up diff view, invites
      and posting. Reviewer key `C`; task cards gain `p` with additive
      `pr_number`/`pr_url` fields shown in card detail
- [x] Comment import + sync (`GH.ReviewComments/IssueComments`,
      `Service.ImportComments`): reply-chains map to threads anchored by
      file/line/side (outdated positions → `(remote)` file-level);
      append-only merge keyed by new `Comment.RemoteID` /
      `Thread.RemoteRoot` — local drafts never touched. Auto-import on
      opening a PR-backed review + manual `R`; FILES header badge shows
      `N remote · synced HH:MM`

### M5.x — agent-work-on-PR addendum (R1–R4) ✅ (2026-08-28)

- [x] R1 — git tools for agents (`git_commit`/`git_push` with GitRunner
      seam, write-gated approvals, manifest BuiltinTools allowlist)
- [x] R2 — manual commit/push on task cards (`c` message prompt, `u` push
      confirm; `tasks.Store.Commit/PushBranch`; fTaskCommit/fTaskPush modals)
- [x] R3 — fixer binds PR head branch (`Target.HeadBranch` persisted;
      dispatchFixer uses the PR head branch for PR-backed reviews so the
      fixing agent edits the branch that feeds the PR)
- [x] R4 — ownership-split posting (`GH.PostReviewComment`;
      `Service.PublishThreads`): own PRs (head branch exists locally) →
      real threaded review comments, line-anchored (`side`/`line`) with
      `in_reply_to` replies; external PRs → one consolidated issue
      comment containing only unresolved/actionable threads, pending
      drafts skipped and `_DHI agent @_` attribution stripped — nothing
      reveals agent identity on others' PRs (gh posts as the user).
      `Comment` gained `Side`/`Line`; `Posted` marked after publish

## M6 — **Ideator full** (F-004) ✅ (2026-09-01)

Design decisions: ADR-0010 (reserved `.dhi` vpath pseudo-member jailed
like member roots so agents `write` artifacts under
`.dhi/sessions/<slug>/` through manifest policies; per-session implicit
bus channels; content-hash-keyed artifact statuses so a fresh revision
flips back to draft). Deferred to M7: diagram/SVG preview, export to
repo paths / MCP issue trackers.

- [x] Sessions: invited agent set + implicit session channel +
      artifact folder — `internal/ideation` TOML cards under
      `.dhi/sessions/` (strict decode, malformed-card warnings,
      Subscribe pings; `.dhi/sessions` reserved in the workspace schema)
- [x] Read-only artifact tree + preview (markdown first via
      `internal/preview`, raw fallback; memoized renders) with
      draft→reviewed→approved/rejected statuses persisted per artifact
- [x] Rejection→revision loop back to the authoring agent (notes modal
      → session channel post @author → crew dispatch; authorship
      claimed from agent chatter); CHAT section with @mention dispatch;
      doctor `sessions/store` suite

## M7 — Hardening & polish ✅ (2026-09-08)

- [x] Rich LSP features (F-009, 2026-09-02): hover (`K`), rename (`gr`
      prompt → server WorkspaceEdit), code actions (`ga`, quickfix
      popup off cursor-line diagnostics), `workspace/applyEdit`
      routing into open buffers (bottom-up, one undo group), and the
      M2 diagnostics-clear gap fixed (publishes carry their path).
      Deferred: prepareRename validation, references/definition nav,
      auto-open-and-apply for closed files, hover markdown styling
- [x] Hardening + perf (F-010, 2026-09-02): OS-sandbox adapters on by
      default (seatbelt on darwin, bubblewrap on linux)
      behind `sandbox.Select`, injected into every agent guard from
      cmd/dhi via `runtime.Config.Sandbox`; `security.sandbox`
      setting (auto|off) is the escape hatch; doctor `sandbox/adapter`
      check. Perf: pre-lowered fuzzy index (20 017 → 16 allocs per
      keystroke at 20k paths), early-exit scoring, benchmarks for the
      editor hot paths, tab-strip overflow elision. Deferred: MCP
      stdio spawn wrapping (awaits first MCP consumer), ro-root
      policy differentiation
- [x] No silent fallbacks (F-011, 2026-09-02; ADR-0011): strict boot
      audit (`internal/boot` decision matrix: sandbox helper /
      workspace config / settings / lockfile are hard requirements),
      bootgate surface (block screen never releases; confirm-first
      install delegates to bootstrap + gopls source-build), settings
      strict (sanitize deleted; unknown keys/values refuse naming
      file+key), `term.Start` never leaks the host env, refused
      capabilities surface at use (search.Refused, drawer refusal,
      one-time LSP notice), standards refuse turns on malformed docs,
      tasks/sessions   malformed cards + gh shim + sandbox doctor rows
      now Fail. gh hermetic: `review.GHCLI` shim-bound + pin-gh.yml /
      pin-gh-manifest.py pipeline — **done (PR #3, gh v2.100.0,
      shim locked)**: digests CI-computed and cross-checked locally.
- [x] Animation polish + reduced-motion (F-012, 2026-09-08): `reduced_motion`
      setting (strict, layered, live) → `theme.Motion` switch; bootstrap
      spinner goes static (`GlyphBusy`, clock off) when reduced; view
      transitions fade in (2×100 ms, message-driven) on surface switch
      and gate release, instant when reduced. Goldens unchanged (fade is
      styling-only)

## M8 — Roster any agent *(Multica-inspired)*

Status: complete (P0–P4 landed 2026-09-09; wave-3 live-verify pending
installs).
Design decisions: ADR-0012 (host agent CLIs — user-owned, declared
env, OS sandbox is the boundary, runs not turns; the one named
exception to ADR-0005's hermetic rule), ADR-0013 (in-house engine
removed; CLI runtimes are the ONLY kind — `runtime` required and
CLI-only, approvals queue + manifest tools/policy retained). DHI
keeps its identity: single binary, local-first, hermetic DHI-owned
toolchain, no server/daemon.

- [x] P0 — specs + ADR (F-013…F-016, ADR-0012, 2026-09-08)
- [x] P1 — CLI runtimes (F-013): `internal/agentkit/clirun` registry
      (adapter = argv builder + stream parser + cost extractor +
      declared env pass-through, all fixture-tested); manifest
      `runtime` key (required, strict CLI enum); sandbox-wrapped
      headless spawn in the task worktree; transcript → bus thread;
      `[[run]]` records on task cards; timeout + retry policy;
      doctor `runtime/<cli>` rows.
      Wave 1 (LANDED): claude adapter — in-house engine removed by
      ADR-0013, `runtime=""|"anthropic"` gone, tests script fixture
      CLI stubs, `.dhi/agents/dev.toml` on claude.
      Wave 2 (LANDED 2026-09-09): codex (0.147.0) + opencode (1.18.25)
      adapters live-verified; executor gains retry loop (30s backoff,
      ms-compressed in tests via injected clock) + persisted
      `runs/<run>-<attempt>.jsonl` transcripts (F-013 step 4).
      Wave 3 (LANDED fixture-first 2026-09-09): cursor-agent, copilot,
      gemini adapters + fixtures to the documented contracts; live-verify
      checklists recorded in each adapter file — `Tested` stays empty
      until a real run fills them, so doctor treats a detected version
      as untested (FAIL), never a guess
- [x] P2 — run observability (F-014, 2026-09-09): uniform `cli:<name>`
      run schema (`[[run]]` gains `exit` + declared `cost:` marker,
      strict decode refuses unknown status with the value named);
      `tasks/runs` rollup math (per-task + per-agent: ok/fail/timeout,
      token sums excluding `-1` with a partial marker, cost over costed
      runs only); INSPECT profile RUNS subsection (totals + last 5
      runs); run-replay pane (`r` on a card, `e` on an INSPECT agent —
      transcript jsonl chronological, wrapped, scrollable, named
      "transcript unavailable at <path>" refusal on missing files);
      task-detail runs suffix (`N runs · $cost` / `cost partial`);
      doctor `runs/store` row (line-precise warnings) wired into the
      JSON report; 3 goldens
- [x] P3 — autopilots (F-015): `.dhi/autopilots/` cards (strict),
      due-on-launch catch-up (one missed run, no backfill) +
      in-session interval ticks, AUTOPILOTS pane — landed 2026-09-09:
      8th pane (secAutopilots) with `n` new (schema-validated form),
      `e` arm/pause, `r` run now, `x` remove-with-confirm, `o` last
      transcript; `internal/autopilot` strict store (`ParseSchedule`
      names bad values; duplicate-create refused; unknown-key refusal)
      with pure `Due`/`Next` table-tested math (interval from first
      run, daily weekly-anchor, `weekly` dow wrap); Store keeps
      armSeq roster (`strings.Join(ids)`), cards validated before
      write; docs-only run = readiness probe (not advisory);
      **execution** = `dm:<agent>` post + `[autopilot <slug>] <prompt>`
      tagged bus message through the same runtime seam as @-mentions
      (same timeout/retry/review gate), success-only `MarkRan` (crash
      never double-runs catch-up), dangling agent → named refusal, never
      marked; **ticks**: interval cards arm `tea.Tick(NextArm)` re-arms
      on `autopilotTickMsg`; paused/absent store = nil (no chain);
      catch-up runs due set in slug order at launch (workspace Init);
      doctor `autopilots` row (malformed card → Fail naming slugs,
      dangling agent → Warn, line-precise); 2 goldens
- [x] P4 — inbox (F-016): pure aggregation (approvals / unreplied
      @-mentions / failed runs / in-review tasks), INBOX pane with
      jump-to-owner, `!N` statusline marker — landed 2026-09-09:
      `internal/inbox` pure `Build(apprs, bus, tasks)` (severity
      approval > run_failed > in_review > mention, then oldest-first,
      table-tested; no state written); mention rule = a message @-ing
      the human ("you") with no later "you" message in its bus thread
      (replied → gone next render; unread DM mention stays); INBOX is
      the 9th `[`/`]` pane, `enter`/`o` jumps to the owner (editor
      chat approvals, CHANNELS thread at the mention, run-replay pane,
      Reviewer card) via narrow injected seams that degrade to a named
      visible hint when absent; `!N` statusline segment appears iff
      N > 0 and is recomputed per frame so it clears on resolution;
      3 goldens

## M9 — True unread *(read marks the human can feel)* ✅ (2026-09-09)

Status: complete (P0–P3 landed 2026-09-09). Closes the M4-deferred
unread marker that F-016 only approximated with a stateless mention
rule. User decisions (2026-09-09): Slack-style read watermarks; items
= all unreplied agent messages addressed to me + @you mentions (never
agent-to-agent chatter); scope = CHANNELS rail + editor chat + INBOX;
snooze included.

- [x] P0 — spec (F-017-true-unread.md, 2026-09-09)
- [x] P1 — `internal/unread` store (strict `.dhi/unread.json`,
      monotonic `MarkRead`, fresh-install seeding, subscribe pump) +
      `AddressedToHuman` predicate + `inbox.Build` mention→
      agent_message swap + doctor `unread/store` row — landed
      2026-09-09 (f7bc4e1)
- [x] P2 — read-on-open/post wiring (workspace CHANNELS + editor chat
      shared store) + `●`/`●N` rail markers (both surfaces) — landed
      2026-09-09: one store opened in cmd/dhi, injected into the
      workspace Deps + editor `WithUnread`; chatPane `onRead` seam
      fires on channel switch, thread open (`t`), inbox mention jump
      (`openAt` marks the thread scope) and post; Scan treats a
      top-level message whose thread was opened as read (jump truly
      resolves the row); `●`/`●N` markers on the CHANNELS rail and the
      editor chat header (dot = 1, ●N otherwise, theme danger);
      `unread.Counts` per frame via `syncUnread` in View
- [x] P3 — snooze: `z` preset form, dimmed rows, `!N` exclusion,
      30s tick chain for expiries; goldens — landed 2026-09-09:
      `z` opens a toggle form with presets 15m/1h/4h/tomorrow 09:00
      (pure `parseSnoozePreset`, day-wrap aware, unknown names the
      value); `z` again/`u` unsnoozes; snooze applies to agent messages
      only (the store schema keys on channel+messageID — other kinds
      refuse by name); snoozed rows stay visible dimmed with
      "snoozed until HH:MM" (cross-midnight: "HH:MM Mon d"), enter
      refuses the jump naming the expiry; `AttentionCount` + rail count
      exclude parked items so `!N` clears; single 30s `snoozeTickMsg`
      chain armed in Init/after snooze re-arms while snoozes are
      pending (deterministic via explicit ticks); INBOX golden

## M10 — Agent lifecycle & full IDE parity *(the user's crew goal)* ✅ (2026-09-09)

Status: complete (P0–P3 landed 2026-09-09). User goal: create agents in
Settings, add agents from GitHub, and give agents the IDE tools for
everything — editing, reading files, suggesting changes, chatting in
channels and with the user — to complete work end-to-end. Decisions
(2026-09-09): one GitHub flow (manifest or pack, auto-detected); full
agent CRUD in Settings; full IDE parity via the audited tool seam.

- [x] P0 — specs (F-018/F-019/F-020, 2026-09-09); survey found the
      dead seam: `runtime.Reload` has no callers — roster changes do
      not go live until restart (F-018 Part C fixes it)
- [x] P1 — F-018: Settings AGENTS section (full CRUD via org crew
      ops, strict manifest forms) + the live-reload pump — landed
      2026-09-09: Settings gains `[`/`]` sections (CONFIG · AGENTS);
      create/edit forms validate via the strict `Marshal`→`Parse`
      round-trip (id immutable on edit, unknown tool/runtime named),
      writes go through `org.CreateAgent/UpdateAgent/ArchiveAgent/
      RestoreAgent` + NEW `DeleteAgent` (removes active OR archived
      copy; active `x` archives first — the soft path is the default);
      every successful crew op drives the injected reload seam
      (`LoadRoster` → `runtime.Reload`, atomic, failure keeps the
      previous roster); live-reload contract proven by a runtime test
      (new manifest on disk → @mention routes without restart)
- [x] P2 — F-019: one add-from-source flow (git URL or path;
      pack.toml → pack install, else manifest import; validate-all-
      before-write; named skips) in Settings — landed 2026-09-09:
      `g` on AGENTS opens the source form (busy while in flight, async
      outcome via the surface's event channel); `#sub/path` fragment
      scopes the import; pack.toml delegates to the provenance-tracked
      pack install; bare manifests strict-parse ALL before the first
      write (one bad file refuses the batch naming file + reason);
      duplicate ids skip named (`scout (already exists)`); reload seam
      drives the imported agents live
- [x] P3 — F-020: parity matrix + toolbridge (DHI-namespaced tool
      calls from CLI adapters → tasks/PR actions, allowlist-gated,
      approvals for mutating ops) — landed 2026-09-09: `internal/
      agentkit/toolbridge` executes ```dhi-action blocks from the
      turn's final message (one code path for all six adapters — the
      stream-interception draft was a documented deviation: no
      structured tool args in the neutral event model, no mid-turn
      result channel for run-to-completion CLIs); builtins gain
      task_create/task_status/task_assign/pr_open (strict args, unknown
      keys named); manifest allowlist gates every action; mutating ops
      cross `tools.Approvals.Ask` (the human's y/n); results and
      refusals post to the trigger thread so the agent sees the
      outcome next turn; system prompt carries the block contract
      exactly when the allowlist includes bridge actions; pr_open
      resolves the card's changeset through the review service (gh
      missing refuses by name); runtime tests cover end-to-end
      create/refuse/approve + prompt contract

## M11 — Dashboard floor & Settings management *(IA restructure)* ✅ (2026-09-10)

Status: complete (P0–P5 landed 2026-09-10). User goal: workspace = a
JIRA-like dashboard (board + notifications + team chat + repos);
agent/team management lives in Settings; UI mirrors JIRA/Slack; theme
gets continuous borders, section background shades, working dialogs.
Design decisions: ADR-0014 (workspace IA restructure — four sections,
management in Settings, autopilot execution stays on the boot view).

- [x] P0 — specs (F-021/F-022/F-023/F-024) + ADR-0014, 2026-09-10
- [x] P1 — F-024 foundation: kit Panel top-edge corner fix (every
      titled panel's top row was one column short — 42 goldens
      regenerated deliberately); theme bg tokens (BgInset/BgOverlay +
      InsetBg/OverlayDim/ElevatedBg/Chip/DialogEdge helpers);
      kit.Modal + kit.Overlay (dimmed backdrop, veil-padded, styled
      clip via new ansi.Clip) + kit.Form + kit.Columns
- [x] P2 — F-023: Settings TEAMS · PACKS · STANDARDS · AUTOPILOTS
      sections (kit.Form dialogs over dimmed backdrops; run-now
      through the DM seam with named dangling-agent refusal) + agent
      profile modal in AGENTS; one shared autopilot.Store wired from
      main (execution stays on the workspace)
- [x] P3 — F-021: workspace → INBOX · BOARD · CHANNELS · REPOS
      (section enum 9 → 4, BOARD is the landing section); kanban lanes
      with per-lane cursors + JIRA-style fact pane; focus follows the
      card on status change; `o` jumps the bound thread/assignee DM to
      the floor; INBOX jump seams retargeted; ORG/PACKS/STANDARDS/
      INSPECT/AUTOPILOTS panes deleted
- [x] P4 — F-022: CHANNELS Slack floor — vertical rail (CHANNELS +
      DIRECT MESSAGES groups, unread dots, tab-focus rail nav),
      transcript + composer center, right context pane (thread beside
      the transcript; `v` agent profile via profile.Build); narrow
      (<100 cols) keeps the inline drill-down; openAt/watermark
      contracts preserved
- [x] P5 — F-024 adoption sweep: workspace/settings/ideator/reviewer
      dialogs + the app help overlay all render through kit.Modal +
      kit.Overlay (dimmed backdrop, centered box); the four duplicated
      stackOver/overlayCentered/dimLines implementations deleted;
      rail/sidebar inset shades; final golden regeneration + closeout

## M12 — Coherent UX *(bottom chrome, shaded zones, responsive)* ✅ (2026-09-10)

Status: complete (P0–P6 landed 2026-09-10). User goal: responsive,
consistent UI that uses all available space; keymap instructions at the
BOTTOM on a distinct chrome background (never the focus); different
background shades per zone; best-practice UX across the IDE.
Decisions: F-025 (bottom chrome bar, left-rail Settings, contextual
statusline, full-width narrow stacks).

- [x] P0 — spec (F-025), 2026-09-10
- [x] P1 — kit foundation: theme.BgChrome (dark+light);
      kit.HintBar (status segment + muted keymap, exact-width chrome
      row); kit.Rail (shared nav sidebar); breakpoints WCompact=60/
      WDock=84/WWide=120; kit.Column.Accent lane dots
- [x] P2 — contextual statusline: mode chip (INSERT/VISUAL/FIND/
      CHAT/TERM/GIT/FORM/REPLAY/COMPOSE) + `surface › zone`, recomputed
      per frame via StatusContext/StatusHints interface assertions;
      static NORMAL dies; per-surface key summaries at width >= 110
- [x] P3 — Settings left-rail IA (kit.Rail) + chrome HintBar; the
      horizontal strip and foot keymap line are gone
- [x] P4 — Workspace: all top-of-body keymap rows deleted; chrome
      HintBar on every pane (flash semantics: danger > warning >
      success); board lane status dots + ElevatedBg detail pane at
      >=120; rail through kit.Rail; full-width stacks 60–83
- [x] P5 — Ideator/Reviewer on kit.Rail + HintBar + breakpoints;
      editor files rail rows inset-shaded (kit.List.Inset)
- [x] P6 — full golden regeneration + closeout docs

## M13 — UI beauty, usefulness & interaction *(F-026)* ✅ (2026-09-19)

Status: in progress (P0–P1 landed 2026-09-18). User scope decisions:
syntax highlighting via chroma = IN; terminal ANSI scrollback = IN;
mouse (wheel + click) = IN. Zero new deps in the graph — chroma +
go-runewidth promoted from indirect (ADR-0015).

- [x] P0 — spec (F-026) + ADR-0015 (UI dependency promotions), 2026-09-18
- [x] P1 — theme & kit foundation: theme.Info/AccentDim/Keycap +
      InfoText/AccentDimText/TextStyle, motion knobs (MotionFrames/
      MotionInterval, adopted by app), breakpoints kit→theme; dead
      tokens deleted (base/AppFrame/PanelBorder/RadiusPad/GlyphLogoBG),
      GlyphBranch/Spark adopted; ansi.Width display-cell math
      (go-runewidth) + wide-rune-safe ansi.Clip; kit.Scroller/
      Scrollbar + indicators; List group rows + inline Desc + ellipsis
      + flush-right badges + Cues/Scrollbar; Rail glyph slot + own-row
      foot + overflow scroll + cue on foot; Modal scrollable bodies
      (pinned busy/error + thumb track) + ellipsis + shadow row;
      Panel.SetFooter; HintBar ellipsis; StatusLine overflow rule
      (center dropped → hints dropped from start → clip); Tabs
      width-clip; kit.Form in-value cursor + shift+tab + paste +
      focus-visible fields; kit.Transcript (day dividers, stamps,
      thread tags, shared WrapWords, injected markdown seam) —
      contract tests in kit/f026_test.go + transcript_test.go
- [x] P2 — interaction & mouse foundation: MouseModeCellMotion on the
      shell View; click closes help, row 0 hits the tab bar
      (kit.Tabs.Hit), statusline row inert, else the nil-safe
      Wheel/Click seams (documented in surfaces/surface.go); all five
      surfaces implement Wheel (3 rows/tick through the j/k path,
      guarded against input surfaces)
- [x] P3 — workspace pass: formState wraps kit.Form (in-value cursor,
      paste, shift+tab; field = kit.Field); board width-proportional
      cards via Columns.LaneWidth + lane scroll + `S` backward status +
      `m` lane picker + wrapped detail titles; inbox/repos take real
      pane width with relative stamps + parked-bullet snooze + inset
      repos zone + `e` open-in-editor (OpenEditor seam); channels
      through kit.Transcript (dividers/stamps/thread tags/Tail window
      following the cursor) + always-visible composer + post-failure
      flash + spark empty state + width-gated tab-rail hint; replay
      word-wrapped, [/] close-then-switch; strip flash deduped; INBOX
      rail count tinted danger
- [x] P4 — editor pass: chroma syntax highlighting (ADR-0015 seam,
      theme-mapped kinds, textbuf.Buffer.Seq cache, cursor/visual lines
      plain); LSP popups float as bordered kit.Modal anchored at the
      cursor (extending past short buffers); chat sidebar on
      kit.Transcript (fences via preview.Render, stamps, wrap at the
      real inner width); ex `:s` + `:%s` via Buffer.SubstituteAll
      (one undo group)
- [x] P5 — terminal ANSI scrollback: internal/vt (raw SGR passthrough,
      cursor moves, EL/ED, OSC swallowed, lazy growth + cap); drawer
      renders the tail window with styles intact + live-cell prompt
      marker
- [x] P6 — ideator/reviewer/settings sweep: rail counts everywhere;
      review state chips; diff add/del washes (BgAdd/BgDel) + de-dimmed
      context + violet hunk ranges + diffRows fingerprint cache
      (benchmarked 6× warm); ideator artifacts sorted + CHAT on
      kit.Transcript; settings display dialogs scroll, agent/source
      forms on kit.Form, standards `v` previews the selected row
- [x] P7 — shell coherence: contextual help (helpProvider seam,
      dynamic 1-N, keycaps), statusline keycap hints, flash toasts
      (4s expiry, dedupe), bus injectable Now clock (goldens
      deterministic)
- [x] P8 — closeout: diff-cache bench, goldens reviewed, docs

## M14 — Agent specs v2, IDE tools, user identity *(the user's crew, deepened)*

Status: complete (P0–P4 landed; P4 identity 2026-09-26). User goal:
define an agent entirely in the IDE (role + skills + library), give
every runtime mid-turn access to DHI's own tools, and make the user's
identity the only one that crosses outward. Design decisions: ADR-0016
(agent spec v2 + library format), ADR-0017 (internal tool-serving
substrate), ADR-0018 (loopback serving supersedes the helper process).

- [x] P0 — specs F-027/F-028/F-029 + ADR-0016/0017, 2026-09-19
- [x] P1 — system block on every runtime: persona + grounding + the
      actions contract reach all six adapters (claude keeps
      `--append-system-prompt`; the rest get the shared
      `<dhi-system>` tagged shape via `PromptWithSystem`); oversized
      assembles move to stdin where verified (claude/codex), else
      refuse by name (ADR-0011); memory journal tail + notes + up to
      three rg-scored KB hits ride the block, named on read failure —
      landed 2026-09-19
- [x] P2 — agent spec v2 + behaviour library (F-027): manifest
      `schema=2` adds `role` + `skills` (v1 loads unchanged, strict
      decode intact); `internal/agentkit/library` (roles
      `.dhi/roles/*.toml`, skills `.dhi/skills/*.md`, embedded builtin
      library, local shadow, named malformed warnings, strict writes);
      `internal/agentkit/behavior` the one composer (manifest → role →
      skills, token substitution, empty parts vanish) wired into
      `cliPrompt`; Settings LIBRARY section (grouped listing, preview,
      author/edit/delete) + AGENTS role/skills fields + detection-driven
      runtime picker — landed 2026-09-19
- [x] P3 — IDE tools for agents (F-028, ADR-0017/0018): `internal/mcp`
      gains the inbound handler (initialize / tools/list / tools/call)
      on the kept conn codec + stdio and streamable-HTTP transports;
      `internal/agentkit/dhitools` is the allowlist-gated tool surface
      (task_list/create/status/assign, kb_search/contribute,
      memory_append/read_notes/write_notes, channel_read/post,
      workspace_search), mutating tools crossing the one
      `tools.Approvals` queue; the runtime serves it from the DHI
      process over a per-turn `127.0.0.1` loopback endpoint and hands
      claude the generated `--mcp-config … --strict-mcp-config`; the
      `dhi-action` advertisement is suppressed for MCP-served turns;
      `doctor` gains one `agent-tools` row (ok / warn-with-reason) —
      landed 2026-09-24
- [x] P4 — strict user identity (F-029): one gitcore identity resolver
      (`ResolveIdentity`, refuse by name when unset), task-card +
      editor commits use it, external-PR comments drop agent handles,
      the PR-body DHI footer is dropped, doctor gains an `identity` row
      — landed 2026-09-26

Deferred: MCP wiring for cursor/copilot/antigravity (fixture-first until
their live-verify checklists are filled — claude is first-class today);
file read/write/list as served tools; MCP over HTTP between DHI
instances; skill scripts; remote-only library browsing; removal of the
`dhi-action` fallback once every targeted adapter is MCP-verified.

---

## North star — the virtual workspace

Design decisions locked 2026-09-26 (the planning session); ADR-0019
supersedes ADR-0012/0013. The product: a single user and many agents
work the same IDE on many projects at once. The user chooses a detected
host CLI as the **engine** (globally, or per agent); DHI is the **host**
that declares every tool, authority, workflow, and record. Agents work
only through DHI's IDE tool surface — no free-form shell, network
deny-by-default — so "the crew works inside the IDE" is auditable.
**Containment is best-effort while a CLI is the engine** (a CLI keeps
its native tools); this is stated as such, and there is no second
engine kind (ADR-0024).

Pillars: engine inversion + IDE tool surface · feature workflows ·
cross-project work + dependency graph · ideation round-table + canvas ·
pack registry + MCP install · dashboard/editor/Slack depth + live work
log. See [product.md](docs/product.md) for the vision.

## M15 — Engine inversion & IDE tool surface (F-030)

Status: complete (2026-09-30). ADR-0019 (supersedes ADR-0012/0013) +
ADR-0023 (editor/LSP tool seam) + ADR-0024 (no direct-API engine kind).
The host
CLI becomes the engine; DHI owns the loop, the tools, and the authority.
Adapter selectability follows detection: only CLIs installed on the
machine are selectable; cursor/copilot join once installed +
MCP-verified. Gemini deprecated → Antigravity (`agy`) adapter live-
verified 2026-09-26 on 1.2.11 (replaces the gemini adapter).

- [x] P0 — engine seam `engine = "cli:<name>"` (workspace default +
      per-agent override, strict), manifest schema 3; adapters become
      engine declarations; `dhi-action` removed at parity
      — manifest `ParseEngine`/`EngineString` + schema 3, settings
      `engine`, `runtime.Config.DefaultEngine` + `engineName`, doctor
      resolves the inherited engine; `dhi-action` removal stays at P3
      (parity)
- [x] P1 — IDE tool catalog: fs read/write/patch/list/glob, search, git,
      editor/LSP open/reveal/apply-edit/hover/definition/references/
      rename/code-action, tasks/KB/memory/channels/ideation/board reads,
      allowlisted `run`, `ask_human`
      — landed the filesystem set `read`/`list`/`glob` (read-only) +
      `write`/`patch` (mutating, approval-gated), all VPath-jailed, and
      the git set `git_status`/`git_log`/`git_branch`/`git_diff`
      (read-only) + `git_commit` (mutating, identity, approval-gated),
      ideation reads `ideation_list`/`ideation_read`, `run` (fixed safe
      set, no shell) + `ask_human`, and `editor_open`/`editor_reveal`/`editor_apply_edit`
      and the LSP verbs, all via the ADR-0023 seam, 2026-09-26. Catalog
      complete: per-agent `run` commands land with M16; `git_push`
      dropped in favor of the M16 PR step
- [x] P2 — capability scopes (`read/write/exec/network/git/push/admin` ×
      auto|ask|deny, manifest→team→workspace) + grant-memory approvals;
      every mutation recorded in the run
      — core landed 2026-09-26: scopes package + manifest schema 4
      `[scopes]` + scope-driven dhitools gate + team layering
      (org team scopes) + workspace scopes (settings `[scopes]`);
      doctor `authority` row + grant-memory (`a` allow-always per
      agent+scope); Settings scopes editor landed — P2 complete; `run` network posture landed
      (denied by default, host CLIs keep network)
- [x] P3 — MCP tool serving verified for **all six** adapters; sandbox
      tightened (network deny-by-default, declared origins, exec
      sandboxed); doctor `agent-tools` row with the containment caveat
      — all six wired + live-verified (claude/opencode/codex/cursor/
      copilot 2026-09-26; antigravity `--gemini_dir` mirror 2026-09-30),
      sandbox + doctor row landed (M15 P2/M19 P2); `dhi-action` removed
      at parity — the `pr_open` action is now a served tool (task
      create/status/assign were already served), and the final-message
      parsing path (`toolbridge`) is gone

## M16 — Feature workflows (F-031)

Status: in progress (store + builtin + layering + hard-block gates
landed 2026-09-26; Settings/board surface + review bypass pending).
ADR-0020. Steps bound to seams, layered like standards;
builtin `feature` workflow with hard blocks (worktree-before-commit,
tests-pass-before-PR) and an exception-approval review gate.

- [x] `internal/agentkit/workflow` store: strict decode, layered
      resolve, per-task active workflow, named malformed refusal
      (landed 2026-09-26: P0 store + builtin; P1 resolve
      agent→team→workspace→builtin with manifest schema 5 `workflow`
      and org team `workflow`; per-task active slug recorded)
- [x] Builtin `feature` workflow: worktree → implement (TDD guidance) →
      test → commit → push → open PR → review; hard blocks + recorded
      bypasses. (worktree-before-commit and tests-before-PR enforced at
      the git_commit and pr_open seams on durable task state; the review
      exception-approval routes through the approvals queue and records
      a `Bypass{Step,Reason,At}` on the card.)
- [x] Settings WORKFLOWS section + board active-step display; packs may
      ship workflows; doctor `workflows` row. (Settings browses/authors
      (strict form)/sets the workspace default/previews; the board shows
      the active workflow + next enforced step; packs ship validated,
      provenance-tracked workflows; doctor reports malformed/dangling.)

## M17 — Cross-project work & dependency graph (F-032)

Status: complete (2026-09-26). ADR-0021. All task changesets honored;
declared `[[dependency]]` edges; propagation as an accept/decline
proposal.

- [x] Multi-changeset tasks: worktree per member, commit/push/PR across
      all, per-member failure named
- [x] `workspace.toml` `[[dependency]] from/to/kind` + workspace
      dependency view
- [x] Propagation proposals (accept/decline) on a declared edge; no
      auto-create; doctor dangling-member warning

## M18 — Ideation round-table & canvas (F-033)

Status: complete (2026-09-28). Moderator + turn grants; 1:1/group/breakout;
markdown + mermaid artifacts edited live; agents may propose (not open)
sessions.

- [x] Session model (moderator, participants, mode, parent) + floor
      protocol (ordered, replayable); agents address each other
      — `internal/ideation` schema 2 (schema 1 loads as group, no
      moderator/parent/turns): `Session.Mode/Moderator/Parent/Turns`,
      `CreateSession`/`CreateBreakout`/`SetMode`/`SetModerator`/
      `GrantFloor`/`ReleaseFloor`/`Breakouts`; breakouts refuse an
      orphaned parent removal; proposals registry
      (`Propose`/`PendingProposals`/`Decision`) so an agent may only
      propose; the surface's floor protocol hand-offs are bounded by
      `roundTableMaxTurns`
- [x] Canvas: mermaid/markdown artifacts writable via tools, live
      preview, content-hash status reset
      — `artifact_create`/`artifact_edit` (Write scope, approval-gated,
      VPath-safe, author-claiming) + `session_read` + `propose_session`
      as served tools (`servedSlugs`, manifest `BuiltinTools`, scopes);
      `preview.IsMermaid`/`RenderMermaid` deterministic ASCII outline;
      CANVAS renders the selected artifact live (markdown/mermaid/raw)
      keyed on content hash; `e` opens the artifact through the editor
      seam (ADR-0023 precedent)
- [x] IDEATOR surface: SESSIONS · PARTICIPANTS · CANVAS · TRANSCRIPT,
      floor indicator, nested breakouts; `propose session` request
      — four panes; SESSIONS lists pending proposals (a accept / x
      decline) then sessions with mode chips and nested breakouts (`b`);
      PARTICIPANTS shows the moderator + floor (`f` grant, `m` set
      moderator, `a` invite, `x` remove); TRANSCRIPT stamps each message
      with its bus id and shows the floor/turn count; rail badges count
      proposals

## M19 — Pack registry & MCP install (F-034)

Status: complete (2026-09-28). ADR-0022. Packs ship agents/roles/skills/
standards/workflows/MCP configs; signed git registry; external MCP under
sandbox/scope/keychain/approvals.

- [x] Pack kinds extended, all-before-write, provenance + exact
      uninstall
      — pack schema 2 adds roles/skills/standards/mcp_servers; every kind
      validates before the first write, conflicts refuse by name,
      provenance records all kinds, uninstall removes exactly those
      (standards = workspace-layer lines added by the pack, removed by
      value); `internal/agentkit/mcpserver` is the `.dhi/mcp/<slug>.toml`
      card store (stdio/http, env NAMES only, declared origins)
- [x] Signed git index: digest/signature verify, cache, offline browse;
      Settings MARKETPLACE browse/search/install
      — `internal/agentkit/registry`: a curated `index.toml` pinning a
      SHA-256 content digest per pack, fetched through the hermetic git
      path and cached under `.dhi/registry` (offline browse); install
      recomputes the canonical digest (path+content, `.git` ignored) and
      refuses by name on mismatch; Settings MARKETPLACE browses/searches/
      inspects/installs; doctor `registry` + `packs/provenance` rows.
      Signature verification deferred (digest pinning ships) — closed: Ed25519 index
      signatures shipped as the F-034 follow-on; publisher tool in F-062 (M27)
- [x] Outbound MCP client revived + policy-gated: per-agent allowlist,
      sandbox, declared origins, keychain creds, approval-gated calls;
      doctor registry/provenance/posture rows
      — `internal/agentkit/mcpbridge`: dials installed servers for one
      turn; a tool is exposed only when the manifest allowlists
      `mcp__<server>__<tool>`; stdio children spawn through the OS
      sandbox (network only when origins are declared); credentials
      resolve by name from env/keychain (never `.dhi/`); every call
      crosses the network scope (deny-by-default) and the approvals
      queue; composed into the per-turn loopback served set; doctor
      `mcp/servers` row

## M20 — Depth & cohesion (F-035)

Status: complete (2026-09-29). Board Jira depth (labels/
priority/epic/due/filters/bulk); editor↔agent co-editing with an
active-editing indicator; Slack depth (search/reactions/edits/pins);
live work log in the task thread.

- [x] Board depth + filters/bulk
      — task schema 2 adds labels/priority/epic/due (schema-1 cards load
      unchanged); board keys `L` labels, `P` priority, `E` epic, `D` due,
      `/` free-text filter across title/slug/labels/epic/assignee,
      `space` mark + `M` bulk move + `C` clear, priority glyphs and a
      per-kind metadata line in the card detail
- [x] Editor co-editing via F-030 tools + active-editing indicator
      — agent `editor_apply_edit` lands on the live buffer through
      `Model.ApplyReplace` (one undo step) and stamps the edit; the
      buffer title shows `● agent editing` for a short window, so the
      human sees the applied change and who made it
- [x] Channel search/reactions/edits/per-message actions
      — `internal/agentkit/channelmeta` (`.dhi/channels/meta.json`)
      stores reactions/edits/pins without touching the append-only bus;
      the chat pane gains `/` search, `+` reaction picker, `e` edit of
      own messages, `p` pin (per-message actions), rendered inline with
      `(edited)`/`[+1]`/`pin` markers
- [x] Live work log: a running task streams progress into its thread;
      replay remains the durable record
      (`Runtime.Working` tracks in-flight turns per thread; the board
      shows a `●` working glyph on the bound card and a live detail line,
      alongside the already-streamed progress/command/error events)

## M21 — Real team collaboration (F-036)

Status: complete (2026-10-08). ADR-0025. Audit-driven (session 48): agents
could not hand work to each other and team leads were inert.

- [x] Agent replies + `channel_post` dispatch @mentions under a per-channel
      hop budget; visible notice at the limit
- [x] Bare human post in `#<team>` routes to the lead; no-lead notice
- [x] Board create/assign hand-off (bound thread → team → DM) and
      `task_create` assignee/team/labels/priority

## M22–M24 — planned (from the session-48 gap audit)

- [x] M22 JIRA depth: task comments + activity history, `task_comment` tool (F-037, 2026-10-08)
- [x] M23 Editor: pairing session with diff accept/reject (F-038), DAP
      debugging (F-039; verified against real delve v1.27.2 on macOS; `:debug`
      still refuses until `dlv` is provisioned), test runner, format-on-save, symbols, git gutter
      (F-040) — 2026-10-08. Deferred: hermetic `dlv` provisioning, split
      panes, regex project replace, terminal alt-screen
- [x] M24 UX polish (F-041, 2026-10-08): typing-safe shell (InputCapturer —
      fixes digits/?/tab being stolen while typing), command palette,
      presence chip, welcome card, empty states, WCAG-AA tokens +
      high-contrast theme, rail clicks, inbox stamp alignment. Deferred:
      searchable help, Notice/Loading, list/lane clicks, wide detail pane

## M25 — Install → setup → first-use UX (session 49 programme)

Seven phases, one commit each; push deferred to the end.

- [x] P1 Layered conventions: branch / commit / copyright / PR text (F-042)
- [x] P2 Wizard framework + animation kit, palette-run setup, workspace init, relaunch loop (F-043, ADR-0026)
- [x] P3 Distribution: release pipeline, installer, first-run consent + sizes (F-044); more platforms need manifest pins first
- [x] P4 Employees: starter teams (solo/squad/studio) + personas (F-045)
- [x] P5 Agent CLI onboarding: confirm-gated npm install into a DHI-owned folder, version-drift policy (F-046, ADR-0027)
- [x] P6 Integrations catalog: Jira+Confluence, GitHub, Linear, Notion, Slack; Teams listed as unavailable (F-047, ADR-0028)
- [x] P7 Debugger (`dlv`) provisioned like gopls + interactive tutorials (F-048). Deferred: LSPs for other languages (editor is Go-only), surface-level lesson steps
- [x] P7a Finish F-042: copyright header on new files written through DHI's `write` tool; `pr.title` applied by `pr_open`, `pr.body` by every PR DHI opens (a CLI agent's own file edits get the header as a prompt instruction only)

## M26 — Review screen + deferred M25 items (session 50)

- [x] F-049 Review screen: employees *suggest*, you decide; ONE GitHub review
      goes out as the human (no employee names); syntax + word-level diff
      highlights; expandable context; FILES | DIFF | CONVERSATION at ≥120 cols
- [x] Multi-language editor (F-050, ADR-0029): language table, TS/Python/Bash/YAML/JSON servers via confirm-gated `:lsp install`, capability-gated + external formatters; also fixed LSP never starting in the app and a blank-line crash
- [x] Tutorial steps that watch real actions (F-051): `do:<event>` awaits, `surfaces.Emitter`, review lesson
- [x] Persona authoring in Settings + live reload of conventions/personas/library (F-052): `conventions.Source`/`Live`, `library.Fingerprint`
- [x] Configurable worktree root (F-053)
- [~] darwin/amd64 + linux/arm64: go/rg/uv/node/gh pinned and vendor-checksum-verified (`scripts/pin-platform.py`); hermetic git needs the `release-git` CI run (matrix extended), then add both to `scripts/release-platforms.txt`

## M27 — Public readiness (session 51)

Green CI, a TUI that fits any window, a README people want to read, standard
GitHub setup, a real release, and every deferral either done or specced.

- [x] P0 Deferral inventory: M1 `[~]` items closed by M7/F-050/settings work; MCP stdio
      spawn wrapping and the `dhi-action` fallback already done. Still open (→ P7): full VT
      emulation, pack signature verification, embedding retrieval, keybinding overrides,
      ideation artifact export, ro-root policy
- [x] P1 CI green (2026-10-09; branch protection requires the four checks): 69 lint findings; Linux-only test failures (GNU base64 wrap, antigravity
      mirror failed without `~/.gemini` — a real bug, replay golden carried a temp path)
- [x] P2 Layout contract (F-054): every view fills exactly the terminal at any size; help overlay
      fits and is searchable; compact tab bar; crash fixes (first frame, nil bus)
- [x] P3 Interaction polish (F-055): clicks in lists/lanes/diff/hint bar, Notice/Loading,
      identity accents, theme follows the terminal, wide inbox preview, readable cards and chat,
      editor tab expansion; `scripts/demo` seeds a realistic workspace
- [x] P4 Editor deferrals: regex project replace with preview (F-056), split panes (F-057); found +
      fixed: workspace search never streamed results in the real app (surfaces.CmdSource), search
      results hidden while a file was open, a query starting with `-` parsed as an rg flag
- [x] P5 README with screenshots (`scripts/screenshots.sh` + `scripts/demo`), CONTRIBUTING / CODE_OF_CONDUCT /
      SECURITY, issue + PR templates, Dependabot, CODEOWNERS, release workflows never steal Latest
- [x] P6 Live verifications + release: GitHub review POST (scratch PR #6), 3-column review screen,
      worktrees.root, release-git on macos-15-intel + ubuntu-24.04-arm (macOS `minos 12.0`); pins #7
      merged; four platforms; v0.1.0-rc2 (rc1's verify caught an MCP race) → **v0.1.0** released
      2026-10-09 as Latest; the README one-liner, SHA-256 and cosign keyless verification checked
      against the real release
- [x] P7 Big deferrals, spec first:
  - [x] Key remaps (F-058): `[keys]` in config, shell translates, chrome shows the pressed key
  - [x] Artifact export (F-059): Ideator `X` → repo file, task card, or an agent files it in the tracker
  - [x] Read-only toolchain for agents (F-060): ro-root differentiation, verified under the real sandbox
  - [x] Full-screen programs in the terminal (F-061, ADR-0030): vim/htop/less, ctrl+c to the program
  - [x] Pack signatures: verification already shipped (F-034 follow-on); publisher tool `scripts/registry-sign` (F-062)
  - [x] KB retrieval by shared words (F-063): hashed TF-IDF vectors, honest about not being semantic

## M28 — UI cohesion (session 52, F-064)

- [x] P1 Background integrity: `ansi.Fill` + `kit.PaintRow` everywhere a row is painted;
      dialogs splice into the backdrop (no veil/shadow, borders survive); `golden.BgHoles`
      runs on every raw-ANSI snapshot plus per-surface sweeps (all three themes for workspace)
- [x] P2 Theme: BgHeader/BgRowAlt/BgCursorLine/Rule/Accent3/Accent4, pills, author colors,
      file kinds; contrast tests cover them
- [x] P3 Components: tree, terminal drawer, git panel, editor tabs/mode, board cards, channels,
      ideator cards, reviewer columns, grouped settings, chrome pills
- [x] P4 README: 12 screenshots regenerated (`scripts/screenshots.sh` now hides the real prompt
      and maps SGR 39/49 for freeze)

## M29 — Virtual Employee: a harness that beats raw Claude Code / Codex

Plan: `~/.claude/plans/make-sure-the-agent-jazzy-otter.md`. North star: task → PR unattended,
better every week, a self-running team, lowest cost per outcome. Measured by evals (F-065).

- [x] P1 Context hygiene + failure-aware retry + cache accounting + evals (F-065): thread-scoped
      history with own replies, task card in prompt, stable→volatile system order, compaction on
      overflow, `clirun.Classify` (auth/rate/overflow/timeout/no-final/crash), retry briefs, cache
      tokens (claude/codex) in runs + replay, `internal/evals` + `make eval`; live baseline: both arms 6/6, DHI −4% cost, +86% wall time
- [x] P2 Episodes, verified CLI resume (claude/codex), budgets + spend ledger, max_turns, workflow on
      task turns only, Settings "agents & budgets", doctor resume rows, multi-turn + run-check evals
      (F-066, ADR-0031)
- [x] P3 Goal loop: DHI-provisioned task worktrees, verify → fix rounds with stuck detection, autonomy
      envelope, persisted grants (Settings revoke), stall watchdog, plan_update + board plan/verify/spend,
      hand-off binds cards (F-067, ADR-0032). Live: DHI 8/8 (P2 was 0/8), 11.6% cheaper than raw
- [x] P4 Self-learning: lessons store, reflection on signal (retry/verify/stuck/correction), lesson_record, retrieval, daily consolidation, Settings BRAIN (F-068)
- [x] P5 Tool forge: recipe/script tools via tool_propose, approved in Settings PROPOSALS, served as custom__<name>; repetition hint (F-069, ADR-0034)
- [x] P6 Settings proposals: settings_propose (checked against the layer stack), @you in the Inbox, applied as one key from Settings PROPOSALS (F-070)
- [x] P7 Self-running team: sub-cards with dependencies released by DHI, lead decomposition, structured hand-offs, reviewer loop, Agent HQ record, standup/review rituals (F-071)

## M30 — Teammate-grade collaboration, verify everywhere, durable memory

Plan: `~/.claude/plans/transient-baking-sun.md`. One spec + commit per phase on branch `m30`.

- [x] P1 Chat like Slack: grouped rail without `dm:`, name search + switcher, messages only, live status line, alerts, markdown (F-072)
- [x] P2 Board cards, comments, assignment picker, take-it-yourself, reassign to any agent (F-073)
- [x] P3 Task traces: timestamped transcripts, merged timeline view, export (F-074)
- [x] P4 Naming templates: branch / worktree / commit / PR, user templates in Settings (F-075)
- [x] P5 Verify every top language + managed Rust/JDK/.NET toolchains (F-076, ADR-0036)
- [x] P6 Harder evals exercising fix-and-retry (F-077) — live run pending
- [x] P7 Top-class agent memory: durable stores, bounded growth, token budget, summaries (F-078, ADR-0037)

## M31 — Onboarding that knows you (session 55)

Plan: `~/.claude/plans/what-are-the-planned-partitioned-prism.md`. Branch `m31`, one commit per phase.

- [x] P1 Team by role count: lead/fullstack/frontend/backend/tester/PM/designer/devops, one team per lead (F-079)
- [x] P2 Project brief + how you work, detected from the repo, lead interview via project_update (F-080)
- [x] P3 You: role, writing and reading style shape every employee's voice (F-081)
- [x] P4 Commit/PR style learned from history, the PR template or a pasted example; wizard templates (F-082)
- [x] P5 Git identity: suggest, confirm, change (F-083)
- [x] P6 Settings parity: every setting editable in place, none needs a file (F-084)
- [x] P7 Self-healing: named repairs at launch, setup catch-up (F-085, ADR-0038)
- [x] Live: the lead interview end to end; identity write on a machine without one (session 59)

## M32 — Agents that can ask: permissions, secrets, skills, a global layer (session 56)

Plan: `~/.claude/plans/for-tasks-that-needs-nested-kernighan.md`. Branch `m32` (from `m31`), one commit per phase. ADR-0039.

- [x] P1 Agents can run Bash in the sandbox (private TMPDIR / CLAUDE_CODE_TMPDIR) and commit on their own branch (work_branch, default-branch guard) (F-086)
- [x] P2 permission_request + sandbox denials become cards; grants once / workspace / everywhere; relaunch with access (F-087)
- [x] P3 Secret fences (credentials file, keychain) + redaction everywhere (F-088)
- [x] P4 secret_request: masked card, stored by name, injected into run only (F-089)
- [x] P5 Global layer: per-layer saves, user standards/instructions, wizard "every workspace" (F-090)
- [x] P6 skill_suggest: registry-verified install, workspace or global (F-091)
- [x] P7 Live verification of the yume-forge case and the rest (F-092): 6 live runs, 9 fixes
- [x] Live: skill suggestion from a signed registry; global layer across two workspaces; codex; Linux (Docker, bwrap) — round 2 in F-092
- [x] Live: opencode/cursor/copilot/antigravity under the sandbox (round 3 in F-092)


## M33 — Command deck: a bold UI/UX refresh (session 57)

Plan: `~/.claude/plans/unified-jingling-treasure.md`. Branch `m33-ux` (from `main`), one commit per phase. F-093, ADR-0040.

- [x] P0 Spec, ADR, themed/sized screenshot variants (+ warmup, first-run shots), real-workspace shell golden
- [x] P1–P2 Deck panes (gradient header rule, no boxes), pill tabs, status row owns every hint (HintProvider, whole-hint drop, `? more`, clickable), mode block + attention pill
- [x] P3 Board cards wrap titles, aligned inbox, shared composer, `kit.Count` plurals, no zero counts, `EmptyInline`
- [x] P4 First run: wizard card + connected stepper, font-safe pulse, aligned form fields, SETUP status row for gates, splash keycaps
- [x] P5–P6 Rail/help in the view's hue (AA-tested), 256-color shade ladder test
- [x] Review fixes: status clicks routed by owner (surface vs shell), no in-pane hint copies, service plurals, honest 256-color test
- [x] P8 Delight + the rest: ship toast (shell toaster seam, slide-in, reduced-motion golden), inbox approval buttons (clickable), wizard role grid with −/+, per-tool stage bars on the install screen, grouped Settings rail

## Onboarding hardening (session 58)

- [x] F-094: workspace member picker (nothing preselected), skips no longer leak into later steps or other workspaces, team in catch-up, done step lists skips

## M31 live checks (session 59)

- [x] Live-run fixes (session 59): undo/redo refresh the editor's syntax and gutter caches; proposal dialog wraps long text; no ".." in proposal mentions; Settings hint "h/l cycle"; CLI detection is parallel and cached per setup run; team step wraps the CLI list

## M34 — One identity, Editor first, setup as a checklist (session 60)

Plan: `~/.claude/plans/hidden-cooking-dove.md`. Branch `m34-ux`, one commit per phase. ADR-0041, F-095–F-100.

- [x] P1 Brand identity (dhi-dusk / dhi-dawn / high-contrast), component roles, same colors in every view (F-095)
- [x] P2 kit components: Button, Input, Toggle/Checkbox/Radio, Badge, Card, Checklist; Form/Modal migrate (F-096)
- [x] P3 Editor is view 1, start page, alt+N view switch, welcome card retired (F-097)
- [x] P4 Setup checklist: no wizard gate, per-step runs, `setup N/M` pill (F-098)
- [x] P5 Interactive steps: why + estimate, list editors, live previews, cards (F-098)
- [x] P6 Tagged prompt sections, operating rules, finish contract (eval-gated), `● N working` (F-099)
- [x] P7 Live tmux runs, themes × widths, docs
- [x] P8 VHS recordings of real flows replace README screenshots (F-100)

## M35 — Every keyboard, paste & copy, standard skills + MCP, login-only integrations (session 61)

Plan: `~/.claude/plans/all-the-keys-should-playful-hanrahan.md`. Branch `m35`, one commit per phase. ADR-0042, ADR-0043, F-101–F-108.

- [x] P1 Keys on every keyboard: Option characters, word motion, terminal keeps its keys, remaps after overlays (F-101)
- [x] P2 One line editor for every field; buffer search and insert-mode editing (F-102)
- [x] P3 Paste everywhere (secret field included), copy to the system clipboard, select mode (F-103)
- [x] P4 Secret gaps: workspace lookup for MCP, grant-gated MCP env, setting vs secret, label (F-104)
- [x] P5 Agent Skills, mcpServers JSON, vendor plugins; packs/registry/marketplace removed (F-105)
- [x] P6 Login-only MCP OAuth like Claude Code; Settings → INTEGRATIONS (F-106)
- [x] P7 Assign to recommended bots / all bots (F-107)
- [x] P8 Re-runnable onboarding (F-108)
- [x] P9 Docs, live checks, STATE (open: real sign-ins, skill eval fixture, manual Mac terminal checks)

## M36 — Use the user's system, behind an approval boundary (session 62)

Plan: `~/.claude/plans/all-the-keys-should-playful-hanrahan.md`. Branch `m36`, one commit per phase. ADR-0044, F-109–F-114.

- [x] P1 The user's environment, read once (F-109)
- [x] P2 Host tools and package-manager installs (F-110)
- [x] P3 Remove the hermetic toolchain (F-111)
- [x] P4 Git as the user has it (F-112)
- [x] P5 The approval boundary for agents (F-113)
- [x] P6 Doctor, onboarding, docs (F-114) — Linux live checks open

## M37 — Best-in-class audit and fixes (session 63)

Plan: `~/.claude/plans/i-want-dhi-to-dazzling-sky.md`. Branch `m37`, one commit per phase. ADR-0045, F-115–F-121.

- [x] P0 Data safety, crashes, background delivery (F-115) — released as v0.5.1
- [x] P1 Editor correctness: search jump, completion, UTF-16, gd/gR, problems, live settings, robustness (F-116)
- [x] P2 Agent chat loop: safe approvals, default routing, stop, progress, per-hunk suggestions, notices (F-117)
- [x] P3 First run and discoverability (F-118)
- [x] P4 Editor table stakes: tree file ops, :e/:w path, go to line, smart indent, V, >/<, ., search marks, recent (F-119)
- [x] P5 Agent context, inline edit, fix with agent, undo a turn (F-120)
- [x] P6 Git and terminal depth (F-121)
- [x] Live with a signed-in claude: default routing, progress line, ctrl+x, :undo-turn (found and fixed: hidden thread replies, stop reported as timeout)
- [ ] LSP gd/rename live with gopls installed
- [ ] Later (audit tier S3): AI ghost text / next edit, multi-cursor, folding, block visual, comment toggle,
      breadcrumbs, inlay hints, workspace symbols, >2 splits, DAP/test runner beyond Go, gated plan mode,
      inline blame for every line, line-level staging, conflict tools
- [ ] Audit S2 items not built in M37: per-chat cost and context display, model picker per chat, "new
      conversation" in a DM, LSP signature help, didClose/didSave, a large-file size warning, the git gutter
      past 2000 lines, regex in buffer `:s`, word wrap, `f`/`t`/`%`, block visual (ctrl+v), an OSC 9 setting
- [x] README GIFs re-recorded for M37

## M38 — Gap closure vs Claude Code, opencode, VS Code (session 64)

Tracker: `docs/gaps.md` (one checkbox per gap; that file is the source of truth). One spec per gap, worked one at a time.

- [x] P1 Trust and prompt safety (G-A1, G-C1, G-A2, G-A3, G-A4)
- [x] P2 Context and memory (G-B1…B8)
- [x] P3 Agent loop (G-C2, G-C4, G-C7, G-C11, G-C8, G-LSP-live)
- [x] P4 Editor S2 items (G-E1…E8)
- [x] P5 Editor depth (G-E9…E22)
- [x] P6 Reliability, git, terminal, tasks (G-R*, G-T1, G-G*, G-M*, G-S1)
- [x] P7 ADR-gated and research — G-X1 F-177, G-X3 F-178, G-C3 F-179, G-C5 F-180, G-X2 F-181 done; G-C6 and G-C10 dropped (ADR-0049/0050 rejected) (G-C3, G-C5, G-C6, G-C10, G-X*)
- [x] Session 71: conventions review fixes + F-182 your own branch/commit/PR formats with `{ai:…}` parts (ADR-0052), F-183 onboarding CLI detection (gh copilot dir, tolerant version probe)
- [x] Session 72: F-184 slow work off the UI thread (setup CLI detection, Settings identity/skill install, Reviewer plan, board attach, editor git/stash/undo-turn/:task/:sym/:calls); Ideator turn-context fix

## M39 — A clearer agentic floor (session 74)

- [x] F-185 a crew that cannot start says why and opens the step that fixes it
- [x] F-186 dialogs own the keys; a task starts from its title
- [x] F-187 search as you type, over the editor
- [x] F-188 channels follow the newest message, docked composer, help and status row order

## M40 — The place you come back to (session 75)

- [x] F-189 the crew, live
- [x] F-190 describe a team, review it, hire it
- [x] F-191 skills for this project
- [x] F-192 agents recall what matters
- [x] F-193 many MCP tools, two tool definitions (ADR-0053)
- [x] F-194 what got done, and what to do next
- [x] F-195 one look for selection, dialogs and paths
- [x] F-196 read-only turns ask before MCP tools
- [x] F-197 codex runs with DHI's MCP servers only
- [x] F-198 what a real run with Claude and Codex broke
- [x] F-199 codex's config stays the user's; servers left running are named
- [x] F-200 opencode runs with DHI's MCP servers only
- [x] F-201 copilot runs with DHI's MCP servers only; setup keeps the user file's other steps
- [x] F-202 cursor-agent runs with DHI's MCP servers only; a repo's `.cursor/mcp.json` is left alone
- [x] F-203 plugin hooks run in read-only turns; an oversized claude prompt keeps DHI's tools
- [x] F-204 live Linux run: one pane holds the keyboard; /ask, /plan and /review are read-only in the crew sidebar; a never-run CLI names the fix
- [x] F-205 agents' git identity under bubblewrap; .dhi/cache writable in the sandbox; opencode keeps DHI's tools after a move into a worktree
- [x] F-206 a run whose CLI never loaded DHI's tools says so in its thread
- [x] F-207 default integrations come from the companies themselves, and DHI checks it
- [x] F-208 CREW is an office: animated people at work, every spot opens its feature
- [x] F-209 describing your project proposes the team and its integrations
- [x] F-210 initiative: the team tests, reviews and plans on its own, read-only
- [x] F-211 DHI opens on the office once there is a team (ADR-0055)
- [x] F-212 personality and self-knowledge: distinct voices, humour in chat only, a track record from the cards
- [x] F-213 memory that sticks: "remember that…" is kept at once, for everyone; finished work is not forgotten
- [x] F-217 agents suggest tools to install (host tools, official integrations), with your yes
- [x] F-218 "your virtual office": README, tagline and recordings
- [x] F-219 the office is view 1, a workflow row with the next step, smoother motion
- [x] F-214 the sandbox hides agents' memory and run logs; DHI's file tools no longer follow links out (ADR-0056)
- [x] F-215 git settings are yours: agents cannot plant hooks or settings that run outside the sandbox (ADR-0057)
- [x] F-216 your chat with one agent is private to it; group chats stay open to all (ADR-0058)
