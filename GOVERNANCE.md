# Governance

DHI is maintained by [@drjzlyan](https://github.com/drjzlyan), who has the
final say on what is merged and released.

## Decisions

- Bugs and small improvements are decided in their issue or pull request.
- Larger changes start as an issue. The outcome is written down as a feature
  spec (`docs/features/`) or a decision record (`docs/adr/`). Decision records
  are never rewritten; a new one replaces an old one.

## What gets merged

- Everything reaches `main` through a pull request with all required checks
  green: tests on macOS and Linux, lint and build.
- A maintainer reviews every pull request from someone else before it is merged.
- Changes to the sandbox, approvals, credentials, the installer or the release
  workflow need a maintainer's explicit approval of that part.

## Releases

A maintainer tags a version on a green `main`. The release workflow tests it,
builds it, signs the checksums and publishes it. Nobody uploads a build by hand.

## Becoming a maintainer

People who contribute good changes and reviews over time may be invited. A new
maintainer is announced in a pull request that adds them here and to
`.github/CODEOWNERS`.
