# Contributing to Sona

Thanks for taking the time to contribute. Everyone taking part follows the [Code of Conduct](CODE_OF_CONDUCT.md).

## Contents

- [Quick start](#quick-start)
- [Issues](#issues)
- [Pull requests](#pull-requests)
- [Style guides](#style-guides)
- [AI tools](#ai-tools)
- [Further reading](#further-reading)
- [Licence](#licence)

## Quick start

On Linux and macOS you need [Nix](https://nixos.org/download) and [devenv](https://devenv.sh) 2.4 or newer. [direnv](https://direnv.net) is optional.

```sh
git clone https://git.coredev.uk/coredev/sona-go.git
cd sona-go
devenv shell        # the first run downloads the toolchain
dev                 # build and run Sona, rebuilding on every change
check               # lint (vet included), type-check, formatting
tests               # go test -race
```

Outside the shell, run any of these as `devenv shell -- <command>`. Everything runs in devenv's pinned toolchain.

On Windows, where Nix doesn't run, install [just](https://just.systems) (`winget install Casey.Just`) and the tools in [On Windows](https://sona.coredev.uk/contributing/setup/#on-windows), then run the same commands in PowerShell as `just dev`, `just check`, `just tests`. Each command has one definition, in the `justfile`, which devenv's scripts run too.

Development tools: **Inspect** is in every item's right-click menu and shows the item's IDs, artwork, what Apple sent (from Go's cache) and what an add-on receives for it (see [Debug the UI](https://sona.coredev.uk/contributing/build-and-run/#debug-the-ui)). A development build (`dev` makes one) always has it; a release build has it while Settings → Diagnostics → Developer tools is on. `SONA_INSPECTOR=1 dev` opens MyGo's element inspector, which release builds never carry.

## Issues

Use the matching [issue form](https://git.coredev.uk/coredev/sona-go/issues/new/choose):

- **Bug report.** Say your platform, how you installed Sona and the closest area, and paste the diagnostics bundle.
- **Feature request.** For anything larger than a fix, open an issue before writing code, so the design can be agreed first.
- **Questions and ideas.** Use [Discussions](https://github.com/coredev-uk/sona-go/discussions): [Q&A](https://github.com/coredev-uk/sona-go/discussions/categories/q-a) for how-to questions, [Ideas](https://github.com/coredev-uk/sona-go/discussions/categories/ideas) when it isn't yet a feature request.
- **Security problems.** Report them privately through [SECURITY.md](SECURITY.md), never in a public issue.

[Report a problem](https://sona.coredev.uk/contributing/pull-requests/#report-a-problem) explains the form, and [Labels](https://sona.coredev.uk/contributing/pull-requests/#labels) lists the labels you will see.

## Pull requests

One change per branch and pull request. Each step links to its page on the site.

1. [Set up](https://sona.coredev.uk/contributing/setup/)
   - [Get the code](https://sona.coredev.uk/contributing/setup/#get-the-code)
   - [Enter the environment](https://sona.coredev.uk/contributing/setup/#enter-the-environment)
   - [Add your token](https://sona.coredev.uk/contributing/setup/#add-your-token)
2. [Branch in a worktree](https://sona.coredev.uk/contributing/setup/#get-the-code): `git worktree add ../sona-go-<slug> -b <type>/<slug> origin/main`
3. [Build and run](https://sona.coredev.uk/contributing/build-and-run/)
   - [Run with live reload](https://sona.coredev.uk/contributing/build-and-run/#run-with-live-reload)
   - [Play without an account](https://sona.coredev.uk/contributing/build-and-run/#play-without-an-account)
   - [Use private mode](https://sona.coredev.uk/contributing/build-and-run/#use-private-mode)
4. [Make the change](https://sona.coredev.uk/contributing/architecture/), with its tests and docs in the same pull request
   - [Architecture overview](https://sona.coredev.uk/contributing/architecture/)
   - [Add a feature](https://sona.coredev.uk/contributing/add-a-feature/)
   - [Translations](https://sona.coredev.uk/contributing/translations/)
5. [Test](https://sona.coredev.uk/contributing/test/)
   - [Run the checks](https://sona.coredev.uk/contributing/test/#run-the-checks)
   - [Run the tests](https://sona.coredev.uk/contributing/test/#run-the-tests)
   - [Update golden images](https://sona.coredev.uk/contributing/test/#update-golden-images)
6. [Write the commit message](https://sona.coredev.uk/contributing/pull-requests/#write-the-title)
7. [Open the pull request](https://sona.coredev.uk/contributing/pull-requests/#open-a-pull-request)
   - [Fill in the template](https://sona.coredev.uk/contributing/pull-requests/#fill-in-the-template)
8. [Review and merge](https://sona.coredev.uk/contributing/pull-requests/#get-it-merged): the maintainer merges it through the review bot once CI is green. Don't merge it yourself.

## Style guides

- **Go.** Format with `fmt` (gofumpt); `check` fails on any tracked Go file `fmt` would change. `check` also runs golangci-lint on the whole tree, which must pass clean.
- **UI.** [UI conventions](https://sona.coredev.uk/contributing/ui-conventions/): modules, kit, tokens, performance and accessibility.
- **Accessibility.** [Accessibility Rules](https://sona.coredev.uk/contributing/accessibility/): the keyboard and assistive-technology rules, and how they are checked.
- **Docs.** [Writing docs](https://sona.coredev.uk/contributing/documentation/): add a page only where the next reader would otherwise guess wrong; short sections, lists and tables; no history, dated captures or issue narratives; evidence goes in the PR; fix or delete a doc your change makes wrong. Pages for users and contributors live in `site/src/content/docs/`; `docs/` is for agents and maintainers.
- **Commits.** [Conventional Commits](https://www.conventionalcommits.org) for every commit and pull request title: `feat`, `fix`, `perf`, `refactor`, `docs`, `test`, `ci`, `build`, `chore` or `revert`.

## AI tools

You may use AI tools. A human reviews every change and can explain it, and you own what you submit. Agents follow the rules in [AGENTS.md](AGENTS.md), which apply to people too.

## Further reading

| Read | For |
| --- | --- |
| [docs/architecture.md](docs/architecture.md) | How Sona is built, and why |
| [docs/ui-architecture.md](docs/ui-architecture.md) | The UI's modules, store, kit and tokens |
| [docs/design.md](docs/design.md) | The visual direction |
| [Contributor guides](https://sona.coredev.uk/contributing/setup/) | Setup, commands, tests, platforms, translations, performance (in `site/src/content/docs/contributing/`) |
| [Add-on reference](https://sona.coredev.uk/reference/addons/) | The add-on protocol and manifest (`site/src/content/docs/reference/addons.md`) |
| [docs/auth.md](docs/auth.md) | Sign-in |
| [docs/apple-music-reference.md](docs/apple-music-reference.md) | The Apple Music endpoints Sona uses |
| [docs/security-review.md](docs/security-review.md) | The threat model |
| [docs/maintainers/](docs/maintainers/) | How the project is run: the merge bot, CI, releases, branch protection, dependencies |

## Licence

By contributing you agree your contribution is licensed under the AGPL-3.0 (`LICENSE`). Code copied from elsewhere must carry a compatible licence and its notice, and gets a row in `THIRD_PARTY_NOTICES.md`; the vendored Chromium CDM headers keep theirs (`internal/playback/widevine/LICENSE.chromium`, BSD-3-Clause).
