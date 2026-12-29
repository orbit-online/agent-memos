set -euo pipefail

stable=$(nix build ./stable#docs-config --no-link --print-out-paths)
main=$(nix build ./main#docs-config --no-link --print-out-paths)

# Use the same theme for both editions, including releases predating it.
build() {
  local branch=$1 config=$2 other=$3 out=$4
  jq --slurpfile style "$main" --slurpfile other "$other" \
    --arg branch "$branch" --arg version "$(cat stable/nix/version)" '
      .theme = $style[0].theme |
      .nav[0] = $style[0].nav[0] |
      .plugins = $style[0].plugins |
      .extra = {branch: $branch, version: $version, alternate: [$other[0].nav | .. | strings]}
    ' "$config" > "$branch.json"
  nix run ./main#mkdocs -- build --strict -f "$branch.json" -d "$out"
}

build stable "$stable" "$main" site
build main "$main" "$stable" site/main
