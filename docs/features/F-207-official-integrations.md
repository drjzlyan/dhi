# F-207 — Default integrations come from the companies themselves

Status: done (session 76) · install, settings, wizard · builds on F-105, F-106, ADR-0043

## Problem
DHI called every entry of the default catalog "official". Of its 316 plugins only some come from the company they are
named after, and nothing checked the ones setup offers: a change in the catalog could have swapped one.

## Behaviour
- `install.Vendors` lists 14 companies with the repository each plugin comes from and the only hosts its servers may use:
  Atlassian, Slack, Zoom, Linear, Notion, GitHub, GitLab, Figma, Sentry, Stripe, Vercel, Cloudflare, PostHog, Neon.
- Setup installs only those. A plugin from another repository, with a server on another host, or one that runs a program
  on this machine is refused by name and nothing is written.
- Settings → INTEGRATIONS, `+` lists the official ones. The others are behind one row, marked "not checked by DHI".
- The install card says "official: published by …" or warns. Agents see the same in `skill_search`.
- You can still add any server or plugin yourself.

## Rules
- The name in a catalog is no evidence; the source repository and the server hosts are.
- Linear, GitHub and GitLab are packaged by Anthropic in the default catalog for those companies; the servers are the
  companies' own.
- Asana was dropped from the featured list: its plugin had no server file to check.

## Acceptance
- [x] Forks, look-alike hosts and other folders are not official (`TestVendorIsWhereAPluginComesFrom`)
- [x] A foreign host or a local program is refused (`TestVendorServersMustBeItsOwn`)
- [x] The picker hides unchecked plugins until asked (`TestAddPickerShowsOfficialFirst`)
- [x] Every listed vendor fetched and checked over the network (`DHI_LIVE_VENDORS=1`, 2026-12-25)
