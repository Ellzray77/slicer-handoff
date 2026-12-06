#!/usr/bin/env python3
"""Build the Windows resources for Slicer Handoff.

Writes rsrc_windows_amd64.syso, which the Go linker embeds automatically:

  - Icon: rendered from assets/icon-small.svg (16-32 px) and
    assets/icon-full.svg (48-256 px) with rsvg-convert.
  - Version info: what File Explorer shows under Properties > Details.
  - Manifest: modern-looking controls, DPI awareness, and "run as the
    current user" (no admin prompt).

Also writes dist/SlicerHandoff.ico, the icon as a standalone file.

The .syso is a build output (it's in .gitignore); CI regenerates it on every
build so the repository contains no opaque binaries.

Requires Python 3.8+ and rsvg-convert (Debian/Ubuntu: apt install librsvg2-bin).
Run from the repository root:

  python3 tools/make_resources.py --version 1.2.3
"""
import argparse
import os
import re
import struct
import subprocess
import tempfile

SMALL = [16, 24, 32]
LARGE = [48, 64, 128, 256]
SIZES = SMALL + LARGE

RT_ICON, RT_GROUP_ICON, RT_VERSION, RT_MANIFEST = 3, 14, 16, 24
LANG_EN_US = 0x0409
IMAGE_FILE_MACHINE_AMD64 = 0x8664
IMAGE_REL_AMD64_ADDR32NB = 3
SECTION_FLAGS = 0x40000040  # IMAGE_SCN_CNT_INITIALIZED_DATA | IMAGE_SCN_MEM_READ


def render_pngs():
    pngs = []
    with tempfile.TemporaryDirectory() as tmp:
        for s in SIZES:
            svg = "assets/icon-small.svg" if s in SMALL else "assets/icon-full.svg"
            out = os.path.join(tmp, f"{s}.png")
            subprocess.run(["rsvg-convert", "-w", str(s), "-h", str(s), svg, "-o", out], check=True)
            with open(out, "rb") as f:
                pngs.append(f.read())
    return pngs


def dim(size):
    """Icon headers store 256 as 0."""
    return size % 256


def ico_file(pngs):
    """ICONDIR + ICONDIRENTRY[] + PNG data (Windows Vista+ accepts PNG frames)."""
    header = struct.pack("<HHH", 0, 1, len(pngs))
    offset = len(header) + 16 * len(pngs)
    entries, body = b"", b""
    for s, data in zip(SIZES, pngs):
        entries += struct.pack("<BBBBHHII", dim(s), dim(s), 0, 0, 1, 32, len(data), offset + len(body))
        body += data
    return header + entries + body


def group_icon(pngs):
    """RT_GROUP_ICON: like an .ico header, but each entry ends with the RT_ICON id."""
    out = struct.pack("<HHH", 0, 1, len(pngs))
    for i, (s, data) in enumerate(zip(SIZES, pngs)):
        out += struct.pack("<BBBBHHIH", dim(s), dim(s), 0, 0, 1, 32, len(data), i + 1)
    return out


def align8(n):
    return (n + 7) & ~7


# ---- version info (VS_VERSIONINFO) -------------------------------------------
# Each block is: wLength, wValueLength, wType, key (UTF-16, NUL-terminated),
# padding to 4 bytes, value, padding to 4 bytes, then child blocks (each
# starting on a 4-byte boundary). wLength covers the whole block.

def pad4(b):
    return b + b"\0" * (-len(b) % 4)


def block(key, value=b"", value_len=0, text=False, children=()):
    body = pad4(struct.pack("<HHH", 0, value_len, 1 if text else 0) + (key + "\0").encode("utf-16-le"))
    body += value
    for child in children:
        body = pad4(body) + child
    return struct.pack("<H", len(body)) + body[2:]


def string(key, value):
    data = (value + "\0").encode("utf-16-le")
    return block(key, data, len(data) // 2, text=True)


def version_info(version, strings):
    nums = [int(n) for n in re.findall(r"\d+", version)[:4]]
    nums += [0] * (4 - len(nums))
    ms, ls = (nums[0] << 16) | nums[1], (nums[2] << 16) | nums[3]
    fixed = struct.pack("<13I",
                        0xFEEF04BD, 0x00010000,   # signature, struct version
                        ms, ls, ms, ls,           # file version, product version
                        0x3F, 0,                  # flags mask, flags
                        0x00040004, 1, 0,         # VOS_NT_WINDOWS32, VFT_APP, no subtype
                        0, 0)                     # date
    table = block("040904B0", text=True, children=[string(k, v) for k, v in strings])  # US English, Unicode
    string_info = block("StringFileInfo", text=True, children=[table])
    var_info = block("VarFileInfo", text=True, children=[
        block("Translation", struct.pack("<HH", 0x0409, 0x04B0), 4)])
    return block("VS_VERSION_INFO", pad4(fixed), len(fixed), children=[string_info, var_info])


def manifest(version):
    nums = (re.findall(r"\d+", version) + ["0"] * 4)[:4]
    return f"""<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<assembly xmlns="urn:schemas-microsoft-com:asm.v1" manifestVersion="1.0">
  <assemblyIdentity type="win32" name="SlicerHandoff" version="{'.'.join(nums)}" processorArchitecture="amd64"/>
  <dependency>
    <dependentAssembly>
      <assemblyIdentity type="win32" name="Microsoft.Windows.Common-Controls" version="6.0.0.0"
        processorArchitecture="*" publicKeyToken="6595b64144ccf1df" language="*"/>
    </dependentAssembly>
  </dependency>
  <trustInfo xmlns="urn:schemas-microsoft-com:asm.v3">
    <security>
      <requestedPrivileges>
        <requestedExecutionLevel level="asInvoker" uiAccess="false"/>
      </requestedPrivileges>
    </security>
  </trustInfo>
  <application xmlns="urn:schemas-microsoft-com:asm.v3">
    <windowsSettings>
      <dpiAware xmlns="http://schemas.microsoft.com/SMI/2005/WindowsSettings">true</dpiAware>
    </windowsSettings>
  </application>
  <compatibility xmlns="urn:schemas-microsoft-com:compatibility.v1">
    <application>
      <supportedOS Id="{{8e0f7a12-bfb3-4fe8-b9a5-48fd50a15a9a}}"/>
    </application>
  </compatibility>
</assembly>
""".encode("utf-8")


def resource_section(resources):
    """Build a .rsrc section: a Type -> Name -> Language directory tree.

    resources is [(type_id, [(name_id, data), ...]), ...] sorted by id.
    Returns (section_bytes, offsets_needing_relocation).
    """
    def directory(count):
        # Characteristics, TimeDateStamp, Major/MinorVersion, named entries, id entries
        return struct.pack("<IIHHHH", 0, 0, 0, 0, 0, count)

    leaves = [data for _, items in resources for _, data in items]

    # Lay out every table first so entries can point at each other.
    pos = 16 + 8 * len(resources)
    type_dirs = []
    for _, items in resources:
        type_dirs.append(pos)
        pos += 16 + 8 * len(items)
    lang_dirs = []
    for _ in leaves:
        lang_dirs.append(pos)
        pos += 16 + 8
    data_entries = []
    for _ in leaves:
        data_entries.append(pos)
        pos += 16
    data_offsets = []
    pos = align8(pos)
    for data in leaves:
        data_offsets.append(pos)
        pos = align8(pos + len(data))

    SUBDIR = 0x80000000
    out = bytearray(directory(len(resources)))
    for (type_id, _), off in zip(resources, type_dirs):
        out += struct.pack("<II", type_id, SUBDIR | off)
    leaf = 0
    for _, items in resources:
        out += directory(len(items))
        for name_id, _ in items:
            out += struct.pack("<II", name_id, SUBDIR | lang_dirs[leaf])
            leaf += 1
    for i in range(len(leaves)):
        out += directory(1) + struct.pack("<II", LANG_EN_US, data_entries[i])

    # Data entries hold section-relative addresses; the linker fixes them up
    # via the relocations returned alongside.
    relocs = []
    for off, data in zip(data_offsets, leaves):
        relocs.append(len(out))
        out += struct.pack("<IIII", off, len(data), 0, 0)
    for off, data in zip(data_offsets, leaves):
        out += b"\0" * (off - len(out)) + data
    out += b"\0" * (align8(len(out)) - len(out))
    return bytes(out), relocs


def coff_object(section, relocs):
    """Wrap a .rsrc section in a minimal COFF object file the Go linker accepts."""
    raw_ptr = 20 + 40
    reloc_ptr = raw_ptr + len(section)
    sym_ptr = reloc_ptr + 10 * len(relocs)
    file_header = struct.pack("<HHIIIHH", IMAGE_FILE_MACHINE_AMD64, 1, 0, sym_ptr, 1, 0, 0)
    section_header = struct.pack("<8sIIIIIIHHI", b".rsrc", 0, 0, len(section), raw_ptr,
                                 reloc_ptr, 0, len(relocs), 0, SECTION_FLAGS)
    relocations = b"".join(struct.pack("<IIH", r, 0, IMAGE_REL_AMD64_ADDR32NB) for r in relocs)
    # One static symbol for the section, then an empty string table (just its size field).
    symbol = struct.pack("<8sIhHBB", b".rsrc", 0, 1, 0, 3, 0)
    return file_header + section_header + section + relocations + symbol + struct.pack("<I", 4)


def main():
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("--version", default="0.0.0", help="version shown in Properties > Details, e.g. 1.2.3")
    ap.add_argument("--copyright", default="Copyright (c) 2026 Ellzray77. MIT License.")
    args = ap.parse_args()

    pngs = render_pngs()
    details = [
        ("FileDescription", "Slicer Handoff"),
        ("FileVersion", args.version),
        ("InternalName", "SlicerHandoff"),
        ("LegalCopyright", args.copyright),
        ("OriginalFilename", "SlicerHandoff.exe"),
        ("ProductName", "Slicer Handoff"),
        ("ProductVersion", args.version),
    ]
    resources = [  # must be sorted by type id
        (RT_ICON, [(i + 1, data) for i, data in enumerate(pngs)]),
        (RT_GROUP_ICON, [(1, group_icon(pngs))]),
        (RT_VERSION, [(1, version_info(args.version, details))]),
        (RT_MANIFEST, [(1, manifest(args.version))]),
    ]
    section, relocs = resource_section(resources)
    with open("rsrc_windows_amd64.syso", "wb") as f:
        f.write(coff_object(section, relocs))
    os.makedirs("dist", exist_ok=True)
    with open("dist/SlicerHandoff.ico", "wb") as f:
        f.write(ico_file(pngs))
    print(f"wrote rsrc_windows_amd64.syso (version {args.version}) and dist/SlicerHandoff.ico")


if __name__ == "__main__":
    main()
