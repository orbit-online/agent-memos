#!/bin/sh
# usage: manifest.sh VERSION CHECKSUMS: writes memo.manifest.json to stdout; needs jq.
# Fails unless CHECKSUMS lists all six archives that memo ships.
set -eu
version=$1
releases=https://github.com/orbit-online/agent-memos/releases/download
payloads='{}'
for p in linux-x86_64:linux_amd64:tar.gz:memo linux-aarch64:linux_arm64:tar.gz:memo \
  macos-x86_64:darwin_amd64:tar.gz:memo macos-aarch64:darwin_arm64:tar.gz:memo \
  windows-x86_64:windows_amd64:zip:memo.exe windows-aarch64:windows_arm64:zip:memo.exe; do
  IFS=: read -r platform asset format file <<P
$p
P
  archive=agent-memos_${version}_$asset.$format
  sum=$(awk -v f="$archive" '$2 == f { print $1 }' "$2")
  [ -n "$sum" ] || { echo "no SHA-256 for $archive in $2" >&2; exit 1; }
  payloads=$(jq -c --arg p "$platform" --arg format "$format" --arg sha256 "$sum" --arg file "$file" \
    --arg url "$releases/v$version/$archive" '.[$p] = {$format, $sha256, $file, $url}' <<J
$payloads
J
)
done
jq -n --arg releases "$releases" --arg version "$version" --argjson payloads "$payloads" '{
  "launcher-manifest": 1,
  name: "agent-memos",
  $version,
  mirror: {env: "MEMO_PLUGIN_RELEASES", prefix: $releases},
  payloads: $payloads
}'
