import type { PluginServerContext } from "@getpaseo/plugin/server";
import { download } from "./server/download";
import { addMemoServer } from "./server/memo";
import { CHECKSUMS, VERSION } from "./server/pin";
import { downloadSettings, installRpc, stateRpc } from "./shared/download";

export default function contribute(server: PluginServerContext) {
  const pin = { version: VERSION, checksums: CHECKSUMS };
  const host = { env: process.env, platform: process.platform, arch: process.arch };
  const memo = download({
    pin,
    host,
    settings: server.registerSettings(downloadSettings),
    notify: (input) => server.notifications.send(input),
    fetch: (url, init) => fetch(url, init),
  });
  server.handle(stateRpc, () => memo.state());
  server.handle(installRpc, () => memo.install());
  server.addHook("agent.open.before", addMemoServer(pin, host, memo.memo));
  return memo.dispose;
}
