# Changelog

All notable changes to Slicer Handoff are listed here. Versions follow
[Semantic Versioning](https://semver.org/).

Each release's notes on GitHub are taken from its section below, so add a
`## [x.y.z] - YYYY-MM-DD` section before pushing the `vx.y.z` tag.

## [1.1.0] - 2026-12-05

### Added
- **Installer.** `SlicerHandoff-Setup.exe` installs for your Windows user only,
  with no admin prompt. It can add a Start menu shortcut and register for
  `.3mf` files, and it uninstalls cleanly from **Settings > Apps > Installed
  apps** (optionally deleting your settings too). The portable
  `SlicerHandoff.exe` is still available.
- **Saving-slicer rules.** A rule can now match the app that saved the file
  (from the model's `Application` tag, for example `BambuStudio-02.09.02.62`),
  so a project goes back to the slicer that made it. This also covers files
  with no printer saved and slicers like UltiMaker Cura that store printers
  differently. Matching ignores case, spaces and punctuation, so
  `Snapmaker Orca` matches `Snapmaker_Orca-2.4.2`. Files OrcaSlicer saves for
  Bambu printers are recognized as OrcaSlicer's.
- **More slicers detected**, from their default folders or Windows' list of
  installed apps: Bambu Studio, OrcaSlicer, Snapmaker Orca, Creality Print,
  Anycubic Slicer Next, ElegooSlicer, QIDI Studio, Flash Studio Desktop
  (formerly Orca-Flashforge), PrusaSlicer, SuperSlicer and UltiMaker Cura.
- **Find installed** now offers to add a rule for each new slicer it finds.
- **Test a file...** shows the file's saving slicer as well as its printer.
- `--install` and `--uninstall` accept `--quiet` to skip the success popup
  (errors still show).
- Each release includes a provenance attestation for the installer as well
  as the exe.

### Changed
- A fresh setup puts saving-slicer rules first, then printer rules, and makes
  OrcaSlicer the default slicer when it's installed (otherwise the first
  installed slicer alphabetically).
- Flash Studio Desktop labels its files as OrcaSlicer's, so its rule is
  "printer contains Flashforge" and is always placed at the top of the list.
- Settings window polish: clearer hints, header tagline, and an error
  message instead of a silent exit if something goes wrong in the window.

## [1.0.0] - 2026-12-05

First release.

- Takes the `.3mf` file association and opens each file in the right slicer,
  using rules you set in a settings window: *when the* **printer** or
  **file name** *contains* some words, *open in* a slicer. The first matching
  rule wins; otherwise the default slicer is used.
- Reads only the small printer-settings entry inside the `.3mf`, never the
  model. Custom printer profiles match by the vendor profile they inherit from.
- Finds Bambu Studio, Snapmaker Orca, PrusaSlicer and OrcaSlicer automatically;
  **Browse...** adds any other slicer.
- **Test a file...** and `SlicerHandoff.exe --which FILE` show where a file
  would go and why.
- Register and unregister from the settings window or with `--install` and
  `--uninstall`. Everything is per user under `HKEY_CURRENT_USER`; no admin
  rights.
- Reproducible builds from GitHub Actions with `SHA256SUMS.txt` and a signed
  build provenance attestation.

[1.1.0]: https://github.com/Ellzray77/slicer-handoff/compare/v1.0.0...v1.1.0
[1.0.0]: https://github.com/Ellzray77/slicer-handoff/releases/tag/v1.0.0
