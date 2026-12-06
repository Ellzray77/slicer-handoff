# Code signing policy

Free code signing provided by [SignPath.io](https://about.signpath.io),
certificate by [SignPath Foundation](https://signpath.org).

## What gets signed

Only files built from this repository's source are signed:

- `SlicerHandoff.exe`, the program (also the portable download)
- `SlicerHandoff-Setup.exe`, the installer, which contains the signed
  `SlicerHandoff.exe`

Both are built by GitHub Actions on GitHub-hosted runners, from a version tag,
using [`.github/workflows/build.yml`](.github/workflows/build.yml). Nothing is
built or signed on a personal computer. Slicer Handoff has no third-party Go
packages; the installer is made with [NSIS](https://nsis.sourceforge.io),
whose small installer stub is part of `SlicerHandoff-Setup.exe`.

Each release also comes with `SHA256SUMS.txt` and a GitHub build provenance
attestation. See [Verifying a download](SECURITY.md#verifying-a-download).

## Team roles

Slicer Handoff is maintained by one person.

| Role | Members |
|------|---------|
| Committers and reviewers | [Ellzray77](https://github.com/Ellzray77) (owner of this repository) |
| Approvers | [Ellzray77](https://github.com/Ellzray77) |

- **Committers** can push to this repository. Only the repository owner has
  this access.
- **Reviewers** review every change from anyone else (pull requests from
  contributors) before it is merged.
- **Approvers** approve each signing request by hand in SignPath before
  anything is signed. Only release builds from a version tag are submitted.

All team members use multi-factor authentication for GitHub and SignPath.

## Privacy policy

This program will not transfer any information to other networked systems
unless specifically requested by the user or the person installing or
operating it.

Slicer Handoff makes no network connections at all. It reads the `.3mf` file
you open, starts the slicer your rules choose, and exits. See
[SECURITY.md](SECURITY.md) for everything it reads and writes.

## Reporting a problem

If you think a signed file was not built from this source, or the signature
is being misused, report it privately through **Security > Report a
vulnerability** on this repository, as described in [SECURITY.md](SECURITY.md).
