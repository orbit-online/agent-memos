import type { PluginServerContext } from "@getpaseo/plugin/server";
import { addMemoServer } from "./server/memo";
import { CHECKSUMS, VERSION } from "./server/pin";
import { WRAPPER } from "./server/wrapper";

export default function contribute(server: PluginServerContext) {
  server.addHook(
    "agent.open.before",
    addMemoServer({ version: VERSION, checksums: CHECKSUMS }, WRAPPER, { env: process.env, platform: process.platform }),
  );
  return () => {};
}
