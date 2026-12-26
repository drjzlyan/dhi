# Contributing to DHI

Thanks for helping. Bug reports, ideas, docs fixes and pull requests are all
welcome.

## Before you start

- **Bugs and ideas:** open an [issue](https://github.com/drjzlyan/dhi/issues/new/choose)
  using a template. Include the output of `dhi version` and `dhi doctor` for
  bugs.
- **Larger changes:** open an issue first, so we can agree on the approach
  before you write the code.
- **Security problems:** do not open a public issue. See
  [SECURITY.md](SECURITY.md).

## Set up

DHI builds with plain Go. Nothing else is needed for the code and the tests.

```sh
git clone https://github.com/drjzlyan/dhi && cd dhi
go run ./cmd/dhi          # run it (Go 1.26+)
make test                 # all tests
make verify               # what CI checks: gofmt, vet, build, race tests
make lint                 # golangci-lint (same version as CI)
```

[AGENTS.md](AGENTS.md) explains where things live and the rules every change
follows. These are the ones that matter most:

- **Tests are the contract.** Every change comes with tests. A visual change
  regenerates the golden snapshots on purpose
  (`DHI_UPDATE_GOLDENS=1 make test`); review the diff like code.
- **Every screen fits every window.** The layout contract
  (`internal/tui/layoutcontract`) renders each view from 40 to 200 columns.
- **Colours live in the theme.** Never use a raw `lipgloss.Color` outside
  `internal/tui/theme`; a test enforces it.
- **The user's system is read-only.** DHI uses the tools already on the
  machine. It never downloads a binary or writes outside its own folders and
  the workspace without an approval card (ADR-0044).
- **No silent fallbacks.** When something cannot work, say what and why
  (ADR-0011).
- **Features get a spec.** A new feature has a `docs/features/F-###-*.md`
  with acceptance criteria. A design decision gets an ADR in `docs/adr/`.

## Recordings

`make record` rebuilds the README recordings from a seeded demo workspace
(`scripts/demo`); `scripts/record.sh office` makes one. Run it when a change
affects what the README shows. It needs [VHS](https://github.com/charmbracelet/vhs)
and `tmux`. `scripts/screenshots.sh` takes stills for a review.

## Pull requests

- Keep each PR to one topic, and explain the why in the description.
- `make verify` and `make lint` must pass; CI runs the same on macOS and
  Linux.
- Update the feature spec when your change moves it. `STATE.md` and
  `ROADMAP.md` are the maintainers' working notes; you can leave them alone.
- A maintainer reviews every pull request. [GOVERNANCE.md](GOVERNANCE.md)
  says how decisions and releases are made.
- AI-assisted changes are welcome. You are responsible for them: read the
  diff, run the checks, and say in the PR what you tested yourself.

## Adding an integration

DHI only offers integrations published by the company itself. Add it to
`internal/agentkit/install/vendor.go` with its repository and server hosts,
and link the company's own documentation in the PR. Then run:

```sh
DHI_LIVE_VENDORS=1 go test -run TestLiveVendors ./internal/agentkit/install
```

By contributing you agree that your work is licensed under the
[MIT License](LICENSE) and that you follow the
[Code of Conduct](CODE_OF_CONDUCT.md).
