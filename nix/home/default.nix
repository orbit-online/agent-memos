# Home Manager module: memo on PATH, its config file, checked against the
# config schema at build time, and optionally its MCP server. Other modules
# add their stores to settings.stores; the embedded ones go first.
self:
{
  config,
  lib,
  pkgs,
  ...
}:
let
  cfg = config.programs.agent-memos;
  yaml = pkgs.formats.yaml { };
in
{
  options.programs.agent-memos = {
    enable = lib.mkEnableOption "memo, instructions selected by what the work is about";
    package = lib.mkOption {
      type = lib.types.package;
      default = self.packages.${pkgs.stdenv.hostPlatform.system}.default;
      defaultText = lib.literalExpression "agent-memos.packages.\${system}.default";
      description = "The memo package.";
    };
    mcp.enable = lib.mkEnableOption "`memo mcp` in `programs.mcp.servers`, for the agents that read it";
    embeds = lib.mkOption {
      type = lib.types.listOf lib.types.str;
      # transport.Shipped
      default = [
        "base"
        "agent"
        "session"
        "facets"
        "usage"
        "memos"
        "conventions"
        "docs"
      ];
      description = "The embedded stores to load, by name, put first in `settings.stores` (`mkBefore`). The default is every store memo ships, as in its built-in config.";
    };
    settings = lib.mkOption {
      inherit (yaml) type;
      default = { };
      example = lib.literalExpression ''{ stores = [ "~/.config/agent-memos/team.memo" ]; }'';
      description = "Written to `$XDG_CONFIG_HOME/agent-memos/config.yaml`, after `embeds`. Modules add their stores to `stores` with `mkOrder` between 500 (`mkBefore`, where `embeds` are) and 1500 (`mkAfter`).";
    };
    configFile = lib.mkOption {
      type = lib.types.path;
      readOnly = true;
      description = "The config file built from `settings`, for mounting it elsewhere (a sandbox).";
    };
  };
  config = lib.mkIf cfg.enable {
    programs.agent-memos.settings.stores = lib.mkBefore (map (s: "embed:${s}") cfg.embeds);
    programs.agent-memos.configFile =
      pkgs.runCommand "agent-memos-config.yaml"
        {
          nativeBuildInputs = [ pkgs.check-jsonschema ];
          src = yaml.generate "config.yaml" cfg.settings;
        }
        ''
          check-jsonschema --schemafile ${../../transport/config.schema.json} "$src"
          cp "$src" "$out"
        '';
    home.packages = [ cfg.package ];
    programs.mcp.servers.memo = lib.mkIf cfg.mcp.enable {
      command = lib.getExe cfg.package;
      args = [ "mcp" ];
    };
    xdg.configFile."agent-memos/config.yaml".source = cfg.configFile;
  };
}
