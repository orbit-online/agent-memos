{
  description = "memo: instructions selected by what the work is about";
  inputs = {
    systems.url = "github:nix-systems/default";
    nixpkgs.url = "github:NixOS/nixpkgs/nixos-26.11";
    flake-parts.url = "github:hercules-ci/flake-parts";
    home-manager = {
      url = "github:nix-community/home-manager/release-26.11";
      inputs.nixpkgs.follows = "nixpkgs";
    };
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
            default = pkgs.callPackage ./nix/package.nix {
              # A flake knows no tags. The release commits on the stable branch
              # add nix/version, from which memo reports the tag, as the release
              # binaries do. Elsewhere it reports the date and commit of the
              # source.
              version =
                let
                  d = self.lastModifiedDate;
                  rev = self.shortRev or self.dirtyShortRev or null;
                in
                if builtins.pathExists ./nix/version then
                  "v${lib.fileContents ./nix/version}"
                else
                  "0-unstable-${lib.substring 0 4 d}-${lib.substring 4 2 d}-${lib.substring 6 2 d}"
                  + lib.optionalString (rev != null) "-${rev}";
            };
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
            # The package with the Go tests on; its build leaves them off.
            default = self'.packages.default.overrideAttrs { doCheck = true; };
            inherit (self'.packages) docs;
            home-module =
              (inputs.home-manager.lib.homeManagerConfiguration {
                inherit pkgs;
                modules = [
                  self.homeModules.default
                  {
                    home = {
                      username = "test";
                      homeDirectory = "/home/test";
                      stateVersion = "26.11";
                    };
                    programs.agent-memos = {
                      enable = true;
                      mcp.enable = true;
                    };
                    programs.mcp.enable = true;
                  }
                ];
              }).activationPackage;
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
