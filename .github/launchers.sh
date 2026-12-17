#!/usr/bin/env bash
# Decides for test.yaml whether a run builds and starts the launchers, and
# prints the answer as lines for GITHUB_OUTPUT:
#   build=true|false   build the launchers and run launcher/test
#   start=true|false   start memo through the launchers on every runner
#   from=fresh|stable  which launchers the start uses and the release ships
#   stable=SHA         the commit of stable that holds the launchers
#
# launchers.sh release
#   For a release at HEAD: reuse the launchers on stable when launcher/ at
#   HEAD has the tree that launcher/ on stable has and stable holds all
#   five launchers; build otherwise. The start runs either way.
# launchers.sh changed BASE [BRANCH]
#   For a push or pull request: build and start when launcher/, plugin/,
#   test.yaml or this script differ between BASE and HEAD. A BASE of zeros,
#   as GitHub sends for the first push of a branch, compares with BRANCH
#   instead; without a BRANCH, or when BASE cannot be fetched, it builds.
set -euo pipefail

launchers=(memo.linux-x86_64 memo.linux-aarch64 memo.macos-x86_64 memo.macos-aarch64 memo.exe)
paths=(launcher plugin .github/workflows/test.yaml .github/launchers.sh)

# Prints the commit that origin has under $1, a ref or a commit id.
fetch() {
  git fetch -q --no-tags --depth=1 origin "$1" 2>/dev/null && git rev-parse FETCH_HEAD
}

fresh() {
  echo "build=true"
  echo "start=true"
  echo "from=fresh"
  echo "stable="
}

case ${1-} in
release)
  [[ $# == 1 ]] || { echo "usage: $0 release" >&2; exit 2; }
  if ! stable=$(fetch refs/heads/stable); then
    echo "no branch stable; building the launchers" >&2
    fresh
    exit 0
  fi
  here=$(git rev-parse HEAD:launcher)
  there=$(git rev-parse -q --verify "$stable:launcher" || true)
  if [[ $here != "$there" ]]; then
    echo "launcher/ differs from stable $stable; building the launchers" >&2
    fresh
    exit 0
  fi
  for launcher in "${launchers[@]}"; do
    if ! git cat-file -e "$stable:plugin/bin/$launcher" 2>/dev/null; then
      echo "stable $stable has no plugin/bin/$launcher; building the launchers" >&2
      fresh
      exit 0
    fi
  done
  echo "launcher/ is $here on stable $stable too; taking its launchers" >&2
  echo "build=false"
  echo "start=true"
  echo "from=stable"
  echo "stable=$stable"
  ;;
changed)
  [[ $# == 2 || $# == 3 ]] || { echo "usage: $0 changed BASE [BRANCH]" >&2; exit 2; }
  base=$2
  if [[ $base =~ ^0+$ ]]; then
    [[ -n ${3-} ]] || { echo "no commit to compare with; building the launchers" >&2; fresh; exit 0; }
    base=refs/heads/$3
  elif git cat-file -e "$base^{commit}" 2>/dev/null; then
    commit=$base
  fi
  if [[ -z ${commit-} ]] && ! commit=$(fetch "$base"); then
    echo "cannot fetch $base; building the launchers" >&2
    fresh
    exit 0
  fi
  if git diff --quiet "$commit" HEAD -- "${paths[@]}"; then
    echo "no change to ${paths[*]} since $commit; skipping the launchers" >&2
    echo "build=false"
    echo "start=false"
    echo "from=fresh"
    echo "stable="
  else
    echo "changes to ${paths[*]} since $commit; building the launchers" >&2
    fresh
  fi
  ;;
*)
  echo "usage: $0 release | changed BASE [BRANCH]" >&2
  exit 2
  ;;
esac
