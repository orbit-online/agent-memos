{ lib, buildGo126Module, version }:
buildGo126Module {
  name = "memo";
  meta.mainProgram = "memo";
  # conformance/ and nix/home/default.nix are for the tests the build runs.
  src = lib.fileset.toSource {
    root = ../.;
    fileset = lib.fileset.unions [
      ../go.mod
      ../go.sum
      ../embedded.go
      ../spec/base.memo
      ../stores
      ../cmd
      ../internal
      ../conformance
      ../nix/home/default.nix
    ];
  };
  # The tools of go generate, run from a checkout.
  excludedPackages = [ "internal/docgen" "internal/paseogen" ];
  vendorHash = "sha256-vzaaQYcko4HDSpZNURaBDRtX29wp+A55d4gpRhLee5A=";
  env.CGO_ENABLED = 0;
  ldflags = [ "-s" "-w" "-X main.version=${version}" ];
}
