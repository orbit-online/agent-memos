# Run from the repository root with bash nix/docs/icons.sh.
set -euo pipefail

mark=nix/docs/theme/mark.svg
rsvg-convert -w 256 -h 256 "$mark" -o assets/icon.png
rsvg-convert -w 512 -h 512 "$mark" -o plugin/assets/icon.png
cp plugin/assets/icon.png editors/vscode/icon.png
cp plugin/assets/icon.png paseo/assets/icon.png

# The MCP server sends this one inline on every connection.
rsvg-convert -w 64 -h 64 "$mark" -o internal/transport/icon.png
