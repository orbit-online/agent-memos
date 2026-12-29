"""Usage: pack.py VERSION OUT NAME=PATH...

Packs memo.mcpb with the files that PLATFORMS names, each from the PATH given
for its NAME or else from this directory."""

import json
import sys
import zipfile
from pathlib import Path

# For each platform of the MCPB manifest: the command the client starts and
# the files under server/ that it needs. The manifest selects by operating
# system only, so on Linux and Windows a front picks the binary of the
# architecture.
PLATFORMS = {
    "darwin": ("memo", ["memo"]),
    "linux": ("memo.linux", ["memo.linux", "memo.linux-x86_64", "memo.linux-aarch64"]),
    "win32": ("memo.cmd", ["memo.cmd", "memo.windows-x86_64.exe", "memo.windows-aarch64.exe"]),
}

here = Path(__file__).parent
version, out, *pairs = sys.argv[1:]
given = dict(p.split("=", 1) for p in pairs)
files = list(dict.fromkeys(f for _, fs in PLATFORMS.values() for f in fs))
sources = {f: Path(given.pop(f, here / f)) for f in files}
if given:
    sys.exit(f"pack.py: no platform takes {', '.join(given)}")
missing = [str(p) for p in sources.values() if not p.is_file()]
if missing:
    sys.exit(f"pack.py: missing {', '.join(missing)}")

manifest = json.loads((here / "manifest.json").read_text())
manifest["version"] = version.removeprefix("v")
manifest["compatibility"]["platforms"] = list(PLATFORMS)
default = PLATFORMS["darwin"][0]
server = manifest["server"]
server["entry_point"] = f"server/{default}"
server["mcp_config"]["command"] = f"${{__dirname}}/server/{default}"
server["mcp_config"]["platform_overrides"] = {
    p: {"command": f"${{__dirname}}/server/{entry}"} for p, (entry, _) in PLATFORMS.items() if entry != default
}


def add(z, name, data, mode):
    info = zipfile.ZipInfo(name, date_time=(1980, 1, 1, 0, 0, 0))
    info.compress_type = zipfile.ZIP_DEFLATED
    info.create_system = 3  # Unix, so external_attr holds the file mode
    info.external_attr = (0o100000 | mode) << 16
    z.writestr(info, data)


Path(out).parent.mkdir(parents=True, exist_ok=True)
with zipfile.ZipFile(out, "w") as z:
    add(z, "manifest.json", json.dumps(manifest, indent=2) + "\n", 0o644)
    add(z, manifest["icon"], (here.parent / "plugin/assets/icon.png").read_bytes(), 0o644)
    for name, path in sources.items():
        add(z, f"server/{name}", path.read_bytes(), 0o755)
