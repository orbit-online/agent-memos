import type { PluginHookPayload, PluginHookResult } from "@getpaseo/plugin/server";

export const MCP_SERVER = "memo";

export async function addMemoServer({
  request,
}: PluginHookPayload<"agent.open.before">): Promise<PluginHookResult<"agent.open.before">> {
  if (request.purpose !== "interactive" || MCP_SERVER in request.mcpServers) return;
  return {
    ...request,
    mcpServers: { ...request.mcpServers, [MCP_SERVER]: { type: "stdio", command: "memo", args: ["mcp"] } },
  };
}
