{
  description = "memo: instructions selected by what the work is about";
  inputs = {
    systems.url = "github:nix-systems/default";
    nixpkgs.url = "github:NixOS/nixpkgs/nixos-26.11";
    flake-parts.url = "github:hercules-ci/flake-parts";
  };
  outputs =
    { systems, flake-parts, ... }@inputs:
    flake-parts.lib.mkFlake { inherit inputs; } ({ self, ... }: {
      systems = import systems;
      flake.homeModules.default = import ./nix/home self;
      perSystem =
        { pkgs, lib, self', ... }:
        let
          docs-config = pkgs.callPackage ./nix/docs { };
        in
        {
          packages = {
            default = pkgs.callPackage ./nix/package.nix { };
            inherit docs-config;
            docs = pkgs.runCommand "agent-memos-site" { nativeBuildInputs = [ pkgs.mkdocs ]; } ''
              mkdocs build --strict --config-file ${docs-config} --site-dir "$out"
            '';
          };
          apps.mkdocs = {
            type = "app";
            program = lib.getExe (
              pkgs.writeShellApplication {
                name = "mkdocs";
                text = ''
                  ln -sfn ${docs-config} mkdocs.yml
                  exec ${lib.getExe pkgs.mkdocs} "$@"
                '';
              }
            );
          };
          checks = {
            # The package's build runs the Go tests.
            default = self'.packages.default;
            inherit (self'.packages) docs;
          };
          devShells.default = pkgs.mkShell {
            inputsFrom = [ self'.packages.default ];
            packages = with pkgs; [
              gcc # go test -race
              go-tools # staticcheck
              alloy6
              jq
              nodejs
              actionlint
              shellcheck
              # Through nix run, so the docs follow edits made after the shell
              # started.
              (writeShellScriptBin "mkdocs" ''
                cd "$(git rev-parse --show-toplevel)"
                exec nix run .#mkdocs -- "$@"
              '')
            ];
          };
        };
    });
}
