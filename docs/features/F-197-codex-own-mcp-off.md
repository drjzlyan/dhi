# F-197 — Codex runs with DHI's MCP servers only

Status: done (session 75) · clirun, runtime · builds on F-028, F-034, F-196 · ADR-0011, ADR-0044

## Problem
Codex loads MCP servers from the user's config, from a repo's `.codex/config.toml` and from its plugins, plus
ChatGPT apps. Their tools skipped DHI's allowlist, scopes and approval cards in every turn, `/plan` included.
A cloned repo could bring its own: `codex exec` trusts a folder it has not seen and starts them. In a
full-access run a skill could also add servers to the user's global config without asking.

## Behaviour
- Before each run DHI asks codex which servers it would load there (`codex mcp list --json`, about 25 ms) and
  switches each off for that run. DHI's own server is the only one left. Nothing is written to the user's
  config by this.
- A url server of the user's or a repo's named `dhi` is replaced by DHI's. A command server with that name makes
  codex refuse to start ("url is not supported for stdio in `mcp_servers.dhi`"), as before this change.
- Apps and the automatic install of a skill's servers are off for the run.
- Everything else in the user's codex config still applies: model, provider, plugins' skills.
- The listing runs with no network. Codex contacts url servers while listing, with the headers their entry
  asks for: a cloned repo's entry could read an API key from the environment that way.
- Claude gets `--strict-mcp-config` on every run. One-shot runs without DHI's tools (naming, suggestions,
  reflection) used to go without it and loaded the user's own servers.
- If DHI cannot read the list, the run does not start and says why.
- To use one of those servers, add it in Settings → INTEGRATIONS.

## Why not
- `--ignore-user-config`: it also drops the user's model provider.
- `features.plugins=false`: it also drops the plugins' skills.

## Not covered
- The other CLIs. opencode keeps the user's global servers visible (seen on 1.18.25). cursor-agent and copilot
  have not been checked. None of them has read-only turns; in normal turns such servers skip DHI's approvals.
- Raw eval runs (`evals.RunRaw`) keep the CLI as its user would run it, on purpose.

## Acceptance
- [x] The installed codex offers a fake model every server without the override and only DHI's with it: new
      repo, subfolder, worktree, worktree subfolder, resumed, a repo server named `dhi`; plugin skills stay
      (`TestCodexOffersOnlyDHIsServers`, opt-in, codex 0.167.0, no tokens)
- [x] Claude is strict with and without DHI's tools (`TestClaudeIsAlwaysStrictAboutMCP`)
- [x] The listing has no network and a stopped turn says it was stopped; every kind of run carries the override; an unreadable, failed or unknown list stops it
      (`TestCodexRunsWithoutItsOwnMCPServers`)
- [x] Quoting, order and the parent folders (`TestCodexOwnMCPOffIsATableCodexCanMerge`,
      `TestCodexListTrustsTheFolderAndItsParents`)
