#!/usr/bin/env bash
# build.sh TARGET OUT builds the launcher for the Rust target TARGET and
# copies it to OUT. The release reuses the launchers on stable while this
# directory stays the same, so a change meant for the launchers belongs
# here. zig and cargo-zigbuild from the root flake.lock and the toolchains
# of the macOS and Windows runners shape the bytes of a build too, but a
# change to them alone builds nothing. Targets on Linux build with cargo
# zigbuild, which needs zig and cargo-zigbuild on PATH; the others build
# with cargo on a system of their own.
set -euo pipefail

[[ $# == 2 ]] || { echo "usage: $0 TARGET OUT" >&2; exit 2; }
target=$1
out=$2
here=$(dirname "$0")

export SOURCE_DATE_EPOCH=1
# aws-lc-sys builds its own copy of AWS-LC instead of linking one it finds.
export AWS_LC_SYS_USE_SYSTEM=0
# The binary holds paths of crates under CARGO_HOME, which differs between
# runners.
export RUSTFLAGS="--remap-path-prefix=${CARGO_HOME:-$HOME/.cargo}=/cargo"

# cargo reads rust-toolchain.toml from the directory it runs in.
(
  cd "$here"
  case $target in
  *-linux-musl) cargo zigbuild --locked --release --target "$target" ;;
  *) cargo build --locked --release --target "$target" ;;
  esac
)

built=${CARGO_TARGET_DIR:-$here/target}/$target/release/launcher
[[ -f $built ]] || built=$built.exe
cp "$built" "$out"
