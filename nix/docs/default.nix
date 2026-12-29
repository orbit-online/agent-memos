# mkdocs.yml, written as JSON, which YAML reads.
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
        ../../internal/transport/config.schema.json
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
      { "Overview" = "index.md"; }
      {
        "Getting started" = [
          { "Install memo" = "install.md"; }
          { "Set up memo with your agent" = "start.md"; }
          { "Write your first memo by hand" = "first-memo.md"; }
        ];
      }
      {
        "Working with memos" = [
          { "Change a rule" = "rules.md"; }
          { "Share and maintain a team store" = "sharing.md"; }
          { "Find a missing or unexpected instruction" = "troubleshooting.md"; }
          { "Adapt memo to your projects" = "customise.md"; }
          { "How memo chooses instructions" = "matching.md"; }
        ];
      }
      {
        "Integrations" = [
          { "Edit memo stores" = "editors.md"; }
          { "Check stores in GitHub Actions" = "action.md"; }
          { "Connect a custom client" = "client.md"; }
        ];
      }
      {
        "For agents" = [
          { "Setting up memo" = "setup.md"; }
          { "Consulting memo" = "consult.md"; }
        ];
      }
      {
        "Reference" = [
          { "Command line" = "cli.md"; }
          { "MCP tools" = "mcp.md"; }
          { "Configuration" = "config.md"; }
          { "Built-in stores" = "stores.md"; }
          { "Store file format" = "format.md"; }
          { "Filters and lookups" = "filters.md"; }
          { "Injectors" = "injectors.md"; }
          { "Problems and warnings" = "problems.md"; }
        ];
      }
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
