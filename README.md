# Slicer Handoff

[![Buy me a coffee on Ko-fi](https://img.shields.io/badge/Ko--fi-Buy%20me%20a%20coffee-FF5E5B?logo=ko-fi&logoColor=white)](https://ko-fi.com/ellzray77)

Double-click a `.3mf` and it opens in the slicer it was set up for.

Windows only lets one program own a file type. If you use more than one slicer
(say **Bambu Studio** and **Snapmaker Orca**, or **PrusaSlicer** and
**UltiMaker Cura**), one of them always opens the other's projects. Slicer Handoff takes the `.3mf` association and passes each
file to the right slicer. It finds your installed slicers automatically, and
you can customize the rules that decide where each file goes (by printer,
saving slicer or file name) in its settings window.

![Double-clicking two .3mf files in Explorer: one saved in Bambu Studio opens in Bambu Studio, the other saved in Snapmaker Orca opens in Snapmaker Orca](docs/demo.gif)

> **AI disclosure:** This project was written with AI assistance (Anthropic's
> Claude). I directed it and tested it on my own Windows PC with Bambu
> Studio, OrcaSlicer, Snapmaker Orca, Creality Print, Anycubic Slicer Next,
> ElegooSlicer, QIDI Studio, Flash Studio Desktop, PrusaSlicer and UltiMaker
> Cura installed. Issues and pull requests are welcome.

## Install

Download from [Releases](../../releases/latest):

- **`SlicerHandoff-Setup.exe`** (recommended) installs for your Windows user
  only, with no admin prompt. You choose the folder (default
  `%LOCALAPPDATA%\Programs\SlicerHandoff`), and it can add a Start menu
  shortcut and register for `.3mf` files. It's listed under **Settings > Apps
  > Installed apps** so it uninstalls cleanly.
- **`SlicerHandoff.exe`** is the portable version: put it somewhere permanent
  and run it.

Then:

1. Open Slicer Handoff (the installer offers to at the end). The settings
   window lists your installed slicers with a starting set of rules.
2. Click **Save**, then **Register** if the installer didn't already.
3. Right-click any `.3mf` > **Open with** > **Choose another app** >
   **Slicer Handoff** > **Always**. Windows doesn't let programs do this step
   themselves. The status line in the settings window confirms when it's done.

**"Windows protected your PC"?** The downloads aren't code-signed yet, so
Windows SmartScreen may warn that they're from an unknown publisher. Click
**More info**, then **Run anyway**. See
[Verifying a download](SECURITY.md#verifying-a-download) to check a file was
built from this source, and the [code signing policy](CODE_SIGNING_POLICY.md)
for how releases will be signed.

## Rules

Each rule says: *when the* **printer**, **saving slicer** or **file name**
*contains* some words, *open in* a slicer. Rules are checked from the top and
the first match wins. If none match, the default slicer is used.

- **Printer** is the printer saved in the project. Bambu Studio and the
  OrcaSlicer family store it in `Metadata/project_settings.config`;
  PrusaSlicer and SuperSlicer in `Metadata/Slic3r_PE.config`. Custom printer
  profiles still match because they record the vendor profile they inherit
  from.
- **Saving slicer** is the app that saved the file, from the model's
  `Application` tag (for example `BambuStudio-02.09.02.62` or
  `Snapmaker_Orca-2.4.2`). It catches projects with no printer saved and
  slicers like Cura that store printers differently. OrcaSlicer labels files
  it saves for Bambu printers as Bambu Studio files, but also adds its own
  tag; Slicer Handoff reads that, so they show as `OrcaSlicer-2.5.3`.
- **File name** rules are for your own naming conventions, for example
  "file name contains U1 → Snapmaker Orca".

Printer and file name rules match whole words, ignoring case: `U1` matches
"Votive - U1 0.4.3mf" but not "Bracket U10.3mf", and `A1 mini` matches
"Bambu Lab A1 mini". Saving-slicer rules also ignore spaces and punctuation,
since slicers write their names inconsistently: `Snapmaker Orca` matches
`Snapmaker_Orca-2.4.2`.

A fresh setup adds rules for whichever slicers are installed, and makes
OrcaSlicer the default if it's installed (it's open source and supports most
printer brands); otherwise the first installed slicer alphabetically. Saving-slicer
rules come first, so a project goes back to the slicer that saved it; printer
rules then catch files from slicers you don't have. For example:

| When the       | contains       | open in        |
|----------------|----------------|----------------|
| saving slicer  | Bambu Studio   | Bambu Studio   |
| saving slicer  | OrcaSlicer     | OrcaSlicer     |
| saving slicer  | UltiMaker Cura | UltiMaker Cura |
| printer        | Bambu          | Bambu Studio   |
| printer        | Creality       | Creality Print |

One exception: Flash Studio Desktop (Flashforge) labels its files as
OrcaSlicer's, so its rule is "printer contains Flashforge" and always goes at
the top of the list, including when Find installed adds it later.

**Test a file...** in the settings window shows a file's printer and saving
slicer, and where it would go and why (including unsaved changes). From a
command prompt, `SlicerHandoff.exe --which "file.3mf"` does the same with the
saved settings.

You can select several `.3mf` files and open them together. Windows starts
one Slicer Handoff per file, so each goes to its own slicer.

## Slicers

Found automatically when installed, in their default folders or through
Windows' list of installed apps:

- Bambu Studio, OrcaSlicer, Snapmaker Orca, Creality Print, Anycubic Slicer
  Next, ElegooSlicer, QIDI Studio, Flash Studio Desktop (formerly
  Orca-Flashforge), PrusaSlicer, SuperSlicer and UltiMaker Cura

Slicers that save projects in their own formats instead of `.3mf` (such as
Snapmaker Luban, ideaMaker, CHITUBOX and Lychee) aren't detected, since their
projects never arrive as `.3mf`. You can still add any of them with
**Browse...**.

**Find installed** looks again, and offers to add a rule for each new slicer
it finds (at the bottom of the list, or the top for Flashforge's slicer).
**Browse...** adds a slicer that wasn't found or is installed somewhere
unusual.

Settings are saved to `%APPDATA%\SlicerHandoff\config.json`. Every slicer
path must be an existing `.exe`; the settings window won't save until
everything checks out.

## Uninstall

If you used the installer: **Settings > Apps > Installed apps > Slicer
Handoff > Uninstall**. It removes the `.3mf` registration, the shortcut and
the program, and asks whether to delete your settings too.

Portable version: click **Unregister** in the settings window (or run
`SlicerHandoff.exe --uninstall`), then delete the exe and
`%APPDATA%\SlicerHandoff`.

Either way, Windows asks which app to use the next time you open a `.3mf`.

Registry entries Slicer Handoff creates, all under `HKEY_CURRENT_USER`:

- `Software\Classes\SlicerHandoff.3mf` (open command and icon)
- `Software\Classes\.3mf\OpenWithProgids`, value `SlicerHandoff.3mf`
- `Software\Classes\Applications\SlicerHandoff.exe` (name shown in "Open with")
- Installer only: `Software\SlicerHandoff` (install folder) and
  `Software\Microsoft\Windows\CurrentVersion\Uninstall\SlicerHandoff`

See [SECURITY.md](SECURITY.md) for everything it reads and writes.

## Limitations

- Windows only.
- Not code-signed yet (see [Code signing policy](CODE_SIGNING_POLICY.md)).

## Building

Requires Go (version in `go.mod`), Python 3 with Pillow, `rsvg-convert` and
NSIS (`apt install librsvg2-bin nsis python3-pil`). No third-party Go
packages.

```
go test ./...
python3 tools/make_resources.py --version 1.1.0
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-H=windowsgui -s -w -buildid= -X main.version=1.1.0" -o dist/SlicerHandoff.exe .
python3 tools/make_installer_art.py
makensis -DVERSION=1.1.0 -DVERSION4=1.1.0.0 installer/SlicerHandoff.nsi
```

The last step builds `dist/SlicerHandoff-Setup.exe` from
`installer/SlicerHandoff.nsi`.

`make_resources.py` writes `rsrc_windows_amd64.syso`, which the Go linker
embeds: the icon (from `assets/*.svg`), the version info shown under
Properties > Details, and the application manifest (modern controls, DPI
awareness, no admin prompt). It's generated, not committed.

On Windows without `rsvg-convert` you can skip that step. The exe still works,
but without an icon, version info, or modern-styled controls:

```
$env:GOOS="windows"; go build -trimpath -ldflags "-H=windowsgui -s -w -buildid=" -o dist\SlicerHandoff.exe .
```

### Layout

| File                     | Purpose                                                  |
|--------------------------|----------------------------------------------------------|
| `route.go`               | Reads the printer and saving slicer from a `.3mf` and applies the rules (tested) |
| `config.go`              | Known slicers, detection, defaults, validation, saving (tested) |
| `main_windows.go`        | Entry point, opening files, register/unregister          |
| `gui_windows.go`         | The settings window                                      |
| `winapi_windows.go`      | Win32 declarations used by the window and popups         |
| `registry_windows.go`    | Small registry reader/writer; finds installed slicers    |
| `main_other.go`          | Stub so tests run on Linux/macOS                         |
| `tools/make_resources.py`| Builds the icon, version info and manifest resource      |
| `installer/SlicerHandoff.nsi` | The installer (NSIS script)                         |
| `tools/make_installer_art.py` | Builds the installer's sidebar and header images    |
| `docs/demo.html`, `tools/make_demo_gif.js` | The animated illustration at the top of this README (`node tools/make_demo_gif.js` rebuilds `docs/demo.gif`; needs Playwright and ffmpeg) |

## Support

Slicer Handoff is free and always will be. If it saves you some clicking
and you'd like to say thanks, you can
[buy me a coffee on Ko-fi](https://ko-fi.com/ellzray77). It's completely
optional, and bug reports and ideas in [Issues](../../issues) help just as much.

## Code signing policy

Release builds are set up to be signed through the SignPath Foundation, with
free code signing provided by [SignPath.io](https://about.signpath.io),
certificate by [SignPath Foundation](https://signpath.org). See the
[code signing policy](CODE_SIGNING_POLICY.md) for who can sign, what gets
signed and the privacy policy.

## License

MIT. See [LICENSE](LICENSE).
