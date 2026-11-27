{ lib, buildGo126Module }:
buildGo126Module {
  name = "memo";
  meta.mainProgram = "memo";
  # The Go module, the stores it embeds, and the conformance cases its
  # tests read.
  src = lib.fileset.toSource {
    root = ../.;
    fileset = lib.fileset.unions [
      ../go.mod
      ../go.sum
      ../embedded.go
      ../spec/core.memo
      ../stores
      ../cmd
      ../internal
      ../lsp
      ../output
      ../ql
      ../store
      ../transport
      ../txtar
      ../web
      ../conformance
    ];
  };
  # go generate's tool, run from a checkout.
  excludedPackages = [ "internal/docgen" ];
  vendorHash = "sha256-LT81fUTv512y9gUd0u/Ggt4q40iO9TRsWzB8zwOPNC4=";
  env.CGO_ENABLED = 0;
  ldflags = [ "-s" "-w" ];
}
