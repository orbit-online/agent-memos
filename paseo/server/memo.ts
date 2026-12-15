import { randomUUID } from "node:crypto";
import { chmod, mkdir, readFile, rename, rm, stat, writeFile } from "node:fs/promises";
import { dirname, join } from "node:path";
import type { PluginHookPayload, PluginHookResult } from "@getpaseo/plugin/server";

export const MCP_SERVER = "memo";

export interface Pin {
  version: string;
  checksums: string;
}

export interface Host {
  env: Record<string, string | undefined>;
  platform: string;
}

type Hook = (payload: PluginHookPayload<"agent.open.before">) => Promise<PluginHookResult<"agent.open.before">>;

export function addMemoServer(pin: Pin, wrapper: string, host: Host): Hook {
  return async ({ request }) => {
    if (request.purpose !== "interactive" || MCP_SERVER in request.mcpServers) return;
    const command = await memoCommand(pin, wrapper, host);
    return {
      ...request,
      mcpServers: { ...request.mcpServers, [MCP_SERVER]: { type: "stdio", command, args: ["mcp"] } },
    };
  };
}

export async function memoCommand(pin: Pin, wrapper: string, host: Host): Promise<string> {
  if (!pin.version || host.platform === "win32") return "memo";
  try {
    // A directory per release: the files of one never change, so a wrapper
    // that is running across an update of the plugin reads one pin.
    const dir = join(cacheDir(host.env), "agent-memos", "paseo", pin.version);
    const bin = join(dir, "bin", "memo");
    await ensure(join(dir, "version"), pin.version, 0o600);
    await ensure(join(dir, "checksums.txt"), pin.checksums, 0o600);
    await ensure(bin, wrapper, 0o700);
    return bin;
  } catch (err) {
    console.error(`memo plugin: registering memo from the PATH, as writing the wrapper failed: ${err}`);
    return "memo";
  }
}

function cacheDir(env: Host["env"]): string {
  if (env.XDG_CACHE_HOME?.startsWith("/")) return env.XDG_CACHE_HOME;
  if (env.HOME?.startsWith("/")) return join(env.HOME, ".cache");
  throw new Error("neither XDG_CACHE_HOME nor HOME is an absolute path");
}

// A rename, so that opens at once and a wrapper that is running never see
// half a file.
async function ensure(path: string, text: string, mode: number) {
  const have = await readFile(path, "utf8").catch(() => undefined);
  if (have === text && ((await stat(path)).mode & 0o777) === mode) return;
  await mkdir(dirname(path), { recursive: true, mode: 0o700 });
  const tmp = join(dirname(path), `.write.${randomUUID()}`);
  try {
    await writeFile(tmp, text, { flag: "wx", mode });
    await chmod(tmp, mode);
    await rename(tmp, path);
  } finally {
    await rm(tmp, { force: true });
  }
}
