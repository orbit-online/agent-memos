# mkdocs.yml for the agent-memos site, as JSON. Its docs_dir is docs/ with
# the specs and the generated reference (generate.py).
{
  lib,
  stdenvNoCC,
  python3,
  writeText,
}:
let
  docsDir = stdenvNoCC.mkDerivation {
    name = "agent-memos-docs";
    src = lib.fileset.toSource {
      root = ../..;
      fileset = lib.fileset.unions [
        ../../docs
        ../../spec/memo.md
        ../../spec/encodings/txtar.md
        ../../transport/config.schema.json
        ./generate.py
      ];
    };
    nativeBuildInputs = [ python3 ];
    dontConfigure = true;
    dontBuild = true;
    installPhase = ''
      runHook preInstall
      python3 -I nix/docs/generate.py . "$out"
      runHook postInstall
    '';
  };
in
writeText "mkdocs.yml" (
  builtins.toJSON {
    site_name = "agent-memos";
    docs_dir = docsDir;
    nav = [
      { "What agent-memos is" = "index.md"; }
      { "Why memos" = "why.md"; }
      { Installing = "install.md"; }
      { "Setting up with an agent" = "setup.md"; }
      { Config = "config.md"; }
      { "Command line" = "cli.md"; }
      { "Embedded stores" = "stores.md"; }
      { "Writing a store" = "writing-stores.md"; }
      { MCP = "mcp.md"; }
      { Editors = "editors.md"; }
      { "Web page" = "web.md"; }
      { Problems = "problems.md"; }
      {
        Specs = [
          { memo = "spec/memo.md"; }
          { "txtar encoding" = "spec/encodings/txtar.md"; }
        ];
      }
    ];
    markdown_extensions = [
      { toc.permalink = true; }
      "footnotes"
    ];
    validation = {
      omitted_files = "warn";
      absolute_links = "warn";
      unrecognized_links = "warn";
      anchors = "warn";
    };
  }
)
