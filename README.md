<div align="center">

# ◆ DHI

**Your virtual office, in your terminal.**

An IDE where AI agents are your colleagues. You see them at their desks, hand
them work, answer their questions and review what they built.

[![CI](https://github.com/drjzlyan/dhi/actions/workflows/ci.yml/badge.svg)](https://github.com/drjzlyan/dhi/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/drjzlyan/dhi?display_name=tag)](https://github.com/drjzlyan/dhi/releases)
[![Go](https://img.shields.io/github/go-mod/go-version/drjzlyan/dhi)](go.mod)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

<img src="docs/assets/recordings/office.gif" alt="The DHI office: three agents type at their desks with their current file above them. Quill walks to your desk with a question, you press y, and Quill goes back to work. Then you open the conversation" width="100%">

<sub>The real app. The agents here are scripted stand-ins, so the recording is the same every time.</sub>

</div>

## Why DHI

You ask agents for work in one window, review what they did in another, and
track it all somewhere else. DHI puts it in one place, inside the editor you
already work in:

- **An office you can see.** Where a person stands is what they are doing:
  typing at the desk, in a meeting, at the review screen, or at your desk with
  a question. Click anyone to chat, see their tasks or pair with them.
- **Always a next step.** One row follows the work from idea to done, and
  names what needs you now. Press `space` to go there.
- **Colleagues, not a chat box.** Agents have names, roles, a character and a
  memory of your project. Describe what you are building and DHI drafts the
  team for you.
- **You stay in charge.** Agents run in a sandbox. They ask before they use
  the network or push a branch, and suggest tools that you approve.
- **Review that feels like a real review.** Every change lands in its own
  git worktree. You get a three-column diff, word-level highlights, agent
  suggestions you accept or dismiss, and one GitHub review sent as you.
- **Many repos, one workspace.** Navigate, search and replace across every
  member repo at once; changes that span services stay linked.
- **Your keyboard, your rules.** Vim-style editing, a command palette for
  everything, and every key shown where you need it. The mouse works too.
- **Your tools, your config.** DHI uses the git, language servers, ripgrep,
  GitHub CLI and coding agents already on your machine, with your shell
  environment, `~/.gitconfig`, SSH keys and logins, as your terminal does.
  A missing tool is offered with your package manager's exact command, and
  it runs only when you say yes.
- **Fits any window.** Every screen adapts from a narrow split to an
  ultrawide monitor and is tested at each size.

## A look around

Recorded from the real app with [VHS](https://github.com/charmbracelet/vhs) (`make record`).

**Every view.** The office, the board and the channels, then the Editor, the Ideator and the Reviewer's diff.

<img src="docs/assets/recordings/views.gif" alt="A tour of DHI: the office, the board with cards in each lane, the team channel, a file open in the Editor, an Ideator session, and the Reviewer's diff of a feature branch" width="100%">

**First launch.** Pick your repos, then a short checklist: project, git identity, how you work, house rules and a team.

<img src="docs/assets/recordings/onboarding.gif" alt="First launch in a fresh project: DHI creates a workspace from two repos, then works through a setup checklist, one step at a time" width="100%">

**The Editor.** Vim-style editing, split panes, find-a-file and a real terminal, one tab per repo.

<img src="docs/assets/recordings/editor.gif" alt="Editing main.go in insert mode, splitting the pane, opening the README with find-a-file, and running git log in the terminal drawer" width="100%">

**Settings, live.** The theme changes as you cycle it; values save for this workspace or everywhere.

<img src="docs/assets/recordings/settings.gif" alt="Settings: cycling the theme from dhi-dusk through dhi-dawn and high contrast, turning on reduced motion, and typing a new tab width" width="100%">

MP4 versions: [office](docs/assets/recordings/office.mp4) · [onboarding](docs/assets/recordings/onboarding.mp4) · [views](docs/assets/recordings/views.mp4) ·
[editor](docs/assets/recordings/editor.mp4) · [settings](docs/assets/recordings/settings.mp4).

## Install

**Script** (macOS and Linux):

```sh
curl -fsSL https://github.com/drjzlyan/dhi/releases/latest/download/install.sh | sh
```

The installer picks the build for your machine, **verifies its SHA-256** (and
its cosign signature when `cosign` is installed), and puts `dhi` in
`~/.local/bin` without sudo.

- Pin a version: `curl -fsSL …/install.sh | DHI_VERSION=0.2.0 sh`.
- Choose the folder: `… | DHI_INSTALL_DIR=/your/bin sh`.

**Homebrew** (macOS and Linux):

```sh
brew install drjzlyan/tap/dhi
```

The formula installs the same checksummed binary from the GitHub release.
Use one method, not both: a copy in `~/.local/bin` earlier on your `PATH`
hides the Homebrew one (`rm ~/.local/bin/dhi` if you switch to Homebrew).

**Platforms:** macOS (Apple silicon and Intel, macOS 12+) and Linux
(x86_64 and arm64). Others are refused at install time with the reason.

<details>
<summary>Build from source</summary>

```sh
git clone https://github.com/drjzlyan/dhi && cd dhi
go run ./cmd/dhi      # Go 1.26+
make verify           # fmt + vet + race tests
```
</details>

### Updating

```sh
# installed with the script: re-run it (it replaces the binary in place)
curl -fsSL https://github.com/drjzlyan/dhi/releases/latest/download/install.sh | sh

# installed with Homebrew
brew update && brew upgrade dhi

dhi version   # check what you have
```

Updating never touches your settings (`~/.config/dhi`) or workspaces. Restart any running `dhi` to pick up the new
version. To go back to an older release, re-run the script with
`DHI_VERSION=<version>`.

## First run

```sh
cd your-project && dhi
```

1. **Your tools.** DHI reads your login shell's environment, so tools from
   Homebrew, nvm, asdf or mise are found. Nothing is downloaded at launch.
   When a feature needs a missing tool (a language server, ripgrep), a card
   shows the command, for example `brew install gopls`. Press `y` and it
   runs in a terminal tab you can watch. Earlier versions kept a toolchain
   in `~/.local/share/dhi/toolchain`; DHI offers to delete it, and does so
   only on yes.
2. **Setup.** A short wizard covers:
   - the workspace;
   - your git identity;
   - team conventions (commit format, branch names, co-author);
   - which coding agent to use;
   - a starter team;
   - the services your agents work in (Atlassian, Slack, Zoom, Linear, Notion, GitHub and more, each the
     company's own integration).

   Skip anything. Change any step later from the start page or
   Settings → SETUP; each step opens with what you have now.
3. **Learn by doing.** `ctrl+p` → *Tutorial* runs short lessons under the
   live UI; each step waits for you to do the real action.

Agents run on the coding CLI you already use: **Claude Code**, **Codex**,
**Cursor Agent**, **GitHub Copilot CLI**, **opencode** or **Antigravity**.
DHI detects it, offers your package manager's command for one you don't
have, and keeps every agent inside the workspace's tools, scopes and approvals.

## What DHI changes on your machine

DHI reads your environment and configuration like your terminal does and
changes nothing outside its own folders and your workspace without a yes:

- **Read, never written:** your shell environment, `~/.gitconfig`, ssh keys
  (through your ssh-agent and ssh config), git credential helpers and your
  `gh` login. Clone, fetch and push run your own `git`.
- **Written by DHI:** `~/.config/dhi` (settings, credentials you add, grants)
  and the workspace's `.dhi/` folder. That includes `.dhi/checkpoints/`: snapshots
  of your repos around an agent's chat turn, kept in a separate git directory so
  `:undo-turn` can put the files back. Your repos' own `.git` is never touched.
- **Only after you say yes:**
  - installing a tool (the exact `brew`/`apt`/`npm` command runs in a terminal you watch);
  - your git identity (`~/.gitconfig`, or only this workspace's repos);
  - deleting DHI's old toolchain folder from earlier versions;
  - an agent pushing a branch (DHI pushes for it with your git);
  - the one line Cursor Agent needs in a repo's `.git/info/exclude`, and, on Linux, the loose copy
    of a packed default branch that lets the sandbox keep agents off it.
- **Agents** run inside the OS sandbox (Seatbelt on macOS, bubblewrap on
  Linux):
  - They write the workspace, their own CLI state and the standard package
    caches (`~/.npm`, `~/go/pkg/mod`, `~/.cache`, …).
  - Any other write, program folder or network access raises a card.
  - They never read `~/.ssh`, `~/.aws`, `~/.config/gh` or similar credential folders.
- **On Linux, agents need bubblewrap.** Without it the IDE works; an agent
  turn waits, the editor shows the install card, and the turn continues once
  it is installed.

## Skills and integrations

DHI uses the formats every coding agent reads, so nothing is DHI-only:

- **Skills** are [Agent Skills](https://agentskills.io) (`<name>/SKILL.md`). Install one from a
  GitHub URL, `owner/repo`, any git URL or a folder in Settings → SKILLS; skills you already have
  in `~/.agents/skills` or a repo's `.claude/skills` show up too.
- **MCP servers** use the standard `mcpServers` JSON (`.dhi/mcp.json`). Add the vendors' official
  plugins from Settings → INTEGRATIONS, a server by URL, or paste a config snippet.
  Claude and Codex agents use only the servers you add in DHI, so every call follows your approval rules;
  servers and apps from your own Codex setup are left out.
- **Many MCP tools stay cheap**: when connected servers list a lot of tools, agents get a search tool and a
  script tool instead of every definition. Each call a script makes follows the same approval rules as a
  direct one. In `/plan`, `/review` and `/ask` every MCP tool asks until you allow it for those turns.
- **Sign in, nothing else.** For servers that use OAuth (Atlassian, Slack, Linear, Notion, …) DHI
  opens the vendor's login page the first time a bot needs it. No app to register, no API key.
- **Who gets what.** Every install ends by choosing the bots: DHI recommends the ones whose role
  fits (and says why), or give it to all bots, including ones you add later.
- Installs pin the commit and show every script and command first; the scripts of a skill DHI
  installs stay off until you allow them.

## Keys

| Key | Does |
|---|---|
| `1`–`5`, `tab` | switch views: Workspace (the office) · Editor · Ideator · Reviewer · Settings; `1` again leads back to the office |
| `alt+1`–`5` (`⌥1`–`5`) | switch views from anywhere, even while typing |
| `[` `]` | switch sections inside a view |
| `space` (office) | go to the next step: someone who asks, a review, a card without an owner |
| `ctrl+p` | command palette: search every action |
| `?` | help for where you are; `/` searches it |
| `n` | new task / session / review, depending on the view |
| `s`, `ctrl+r` | search the workspace; toggle regex |
| `ctrl+w v` / `s` | split the editor side by side / stacked (up to 4 panes); `h j k l` focus, `w` cycle, `c` close, `o` only |
| `ctrl+s`, `:w` | save (DHI refuses to overwrite a file changed outside it: `:e!` reloads, `:w!` overwrites) |
| `ctrl+k` | ask an agent to change the selection; the answer comes back as a diff you accept hunk by hunk |
| `gd`, `gR`, `]d` | go to definition, list references, next problem |
| `a`, `r`, `d` (file tree) | new file or folder, rename/move, delete to `.dhi/tmp/trash` |
| `@file`, `@selection`, `@problems` | in the chat: attach what you're looking at |
| `ctrl+x` (chat) | stop the agent's turn |
| `ctrl+t` | terminal drawer — vim, htop and friends run full screen |
| `cmd+v` / `ctrl+shift+v` | paste into the focused field, buffer or terminal (secret fields stay masked) |
| `y` (buffer), `Y` (chat, trace) | copy to the system clipboard |
| `alt+←/→`, `ctrl+w`, `ctrl+u` | move by word, delete a word, clear to the start, in any text field |
| `ctrl+c`, `ctrl+q` | quit — DHI asks first when a file is unsaved; `ctrl+q` also quits from a focused terminal |

On a Mac, turn on **Option as Meta** in your terminal for every `alt` key (Terminal.app: Settings →
Profiles → Keyboard; iTerm2: Profiles → Keys → Left Option key: Esc+). Without it, `⌥1`–`⌥5` still
switch views. To select text with the mouse, `ctrl+p` → *Select text with the mouse*.

Remap any key in `config.toml` (`[keys] "ctrl+o" = "ctrl+p"`); hints and help follow your keys.
`dhi version` prints the build; `dhi doctor` diagnoses an install.

## Docs

| | |
|---|---|
| [Product overview](docs/product.md) | vision, personas, the five views |
| [Architecture](docs/architecture.md) | modules and dependency rules |
| [Testing](docs/testing.md) | test pyramid, golden snapshots, the layout contract |
| [Decisions](docs/adr/) | architecture decision records |
| [Features](docs/features/) | one spec per feature, with acceptance criteria |
| [Roadmap](ROADMAP.md) | milestones, done and planned |

## Contributing

Bug reports, ideas and pull requests are welcome. See
[CONTRIBUTING.md](CONTRIBUTING.md) to get set up (`make verify` is the bar),
and please read the [Code of Conduct](CODE_OF_CONDUCT.md). To report a
security issue privately, follow [SECURITY.md](SECURITY.md).

## License

[MIT](LICENSE)
