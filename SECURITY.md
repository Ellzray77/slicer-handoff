# Security

Please report security problems privately through GitHub's
**Security > Report a vulnerability** on this repository rather than in a
public issue. I'll respond as soon as I can.

## What Slicer Handoff touches

- **Reads** the `.3mf` you open, but only `Metadata/project_settings.config`
  or `Metadata/Slic3r_PE.config` inside it (capped at 8 MB), plus the first
  64 KB of `3D/3dmodel.model` to find which app saved it. The model geometry
  is never parsed.
- **Reads** Windows' list of installed apps (the standard Uninstall registry
  keys) to find installed slicers.
- **Writes** registry keys under `HKEY_CURRENT_USER\Software\Classes` when you
  register it, and removes them when you unregister. Nothing system-wide, no
  admin rights.
- **The installer** (`SlicerHandoff-Setup.exe`, an NSIS installer built from
  `installer/SlicerHandoff.nsi`) copies the program to the folder you choose,
  optionally adds a Start menu shortcut and registers for `.3mf` files, and
  lists itself under `HKEY_CURRENT_USER` so it can be uninstalled from
  Settings. It runs as your user and never asks for admin rights.
- **Writes** `%APPDATA%\SlicerHandoff\config.json` when you click Save in the
  settings window.
- **Starts** the slicer your rules choose, with the file you opened. Only
  programs you listed (or that were found in their standard install folders)
  can be started, and each must be an existing `.exe`.
- **No network access, no telemetry, no background process.** When opening a
  file it exits as soon as the slicer starts. It runs as your user and never
  asks for admin rights.

## Verifying a download

Release builds are made by GitHub Actions from the tagged source, with no
manual steps. Each release includes `SHA256SUMS.txt` and a signed build
provenance attestation. To confirm a download was built from this
repository:

```
gh attestation verify SlicerHandoff-Setup.exe --repo Ellzray77/slicer-handoff
gh attestation verify SlicerHandoff.exe --repo Ellzray77/slicer-handoff
```

Builds are reproducible: building the same tag with the same Go version, the
same `rsvg-convert` version (it renders the icon) and the commands in the
README produces a byte-identical exe.

Release builds are not code-signed yet, so Windows SmartScreen may warn the
first time you run one: click **More info**, then **Run anyway**. Signing
through the SignPath Foundation is set up in the build; see the
[code signing policy](CODE_SIGNING_POLICY.md). Once releases are signed, the
reproducible part is the unsigned build: a signed exe differs from it only by
the signature added after building (and the header fields that point to it), and the attestation and
`SHA256SUMS.txt` cover the signed files that are published.
