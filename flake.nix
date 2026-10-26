{
  description = "memo: instructions selected by what the work is about";
  inputs = {
    systems.url = "github:nix-systems/default";
    nixpkgs.url = "github:NixOS/nixpkgs/nixos-26.05";
    flake-parts.url = "github:hercules-ci/flake-parts";
  };
  outputs =
    { systems, flake-parts, ... }@inputs:
    flake-parts.lib.mkFlake { inherit inputs; } {
      systems = import systems;
      perSystem =
        { pkgs, self', ... }:
        {
          packages.default = pkgs.callPackage ./nix/package.nix { };
          # The package's build runs the Go tests.
          checks.default = self'.packages.default;
          devShells.default = pkgs.mkShell {
            inputsFrom = [ self'.packages.default ];
            packages = with pkgs; [
              gcc # go test -race
              go-tools # staticcheck
              alloy6 # models/check, models/instances/export
              jq
              nodejs # editors/vscode
              actionlint
              shellcheck
            ];
          };
        };
    };
}
