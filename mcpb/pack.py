"""Packs memo.mcpb, the MCP Bundle Claude Desktop installs with a click.

Run by GoReleaser's universal binary hook, once every binary is built:
pack.py DARWIN_UNIVERSAL WINDOWS_AMD64_EXE VERSION OUT. The bundle holds
manifest.json with VERSION, and the two binaries under server/.
"""

import json
import sys
import zipfile
from pathlib import Path

darwin, windows, version, out = sys.argv[1:]
manifest = json.loads((Path(__file__).parent / "manifest.json").read_text())
manifest["version"] = version.removeprefix("v")


def add(z, name, data, mode):
    info = zipfile.ZipInfo(name, date_time=(1980, 1, 1, 0, 0, 0))
    info.compress_type = zipfile.ZIP_DEFLATED
    info.create_system = 3  # Unix, so external_attr holds the file mode
    info.external_attr = (0o100000 | mode) << 16
    z.writestr(info, data)


Path(out).parent.mkdir(parents=True, exist_ok=True)
with zipfile.ZipFile(out, "w") as z:
    add(z, "manifest.json", json.dumps(manifest, indent=2) + "\n", 0o644)
    add(z, "server/memo", Path(darwin).read_bytes(), 0o755)
    add(z, "server/memo.exe", Path(windows).read_bytes(), 0o755)
