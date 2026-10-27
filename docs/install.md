# Installing

`memo` is a single binary with the embedded stores built in. Put it on `PATH`,
since agents and editors run it by name.

## Nix

The flake of the repository has `memo` as its default package. Add it to your
profile:

```console
$ nix profile add github:orbit-online/agent-memos
```

Or run it once without installing it:

```console
$ nix run github:orbit-online/agent-memos -- get -- 'topic=memo'
```

In a NixOS or Home Manager config, add the flake as an input and its package
to your packages:

```nix
inputs.agent-memos.url = "github:orbit-online/agent-memos";
```

```nix
home.packages = [ inputs.agent-memos.packages.${pkgs.stdenv.hostPlatform.system}.default ];
```

## Go

Build a static binary from a checkout with Go 1.26.8 or later:

```console
$ git clone https://github.com/orbit-online/agent-memos
$ cd agent-memos
$ CGO_ENABLED=0 go build ./cmd/memo
```

This writes `memo` to the checkout. Move it to a directory on `PATH`, such as
`~/.local/bin`.

## Checking the install

`memo check` loads the configured stores and prints their problems. Without a
config file it loads the [embedded stores](stores.md), which have none:

```console
$ memo check
$ echo $?
0
```
