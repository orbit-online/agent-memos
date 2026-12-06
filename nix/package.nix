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
      ../lsp
      ../output
      ../ql
      ../store
      ../transport
      ../txtar
      ../conformance
      ../nix/home/default.nix
    ];
  };
  # go generate's tool, run from a checkout.
  excludedPackages = [ "internal/docgen" ];
  vendorHash = "sha256-adG8cO62clSzm3e745LEiyEHOlsNNvMh2If4ZjBhsYw=";
  env.CGO_ENABLED = 0;
  ldflags = [ "-s" "-w" "-X main.version=${version}" ];
}
