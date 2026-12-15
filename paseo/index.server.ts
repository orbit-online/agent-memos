import type { PluginServerContext } from "@getpaseo/plugin/server";
import { addMemoServer } from "./server/memo";

export default function contribute(server: PluginServerContext) {
  server.addHook("agent.open.before", addMemoServer);
  return () => {};
}
