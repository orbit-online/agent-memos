import { constants } from "node:fs";
import { access, lstat, readdir, rm, stat, utimes } from "node:fs/promises";
import { posix, win32 } from "node:path";
import type { PluginHookPayload, PluginHookResult } from "@getpaseo/plugin/server";

export const MCP_SERVER = "memo";
export const RELEASES = "https://github.com/orbit-online/agent-memos/releases/download";
export const MAX_AGE_MS = 30 * 24 * 3600 * 1000;

export interface Pin {
  version: string;
  checksums: string;
}

export interface Host {
  env: Record<string, string | undefined>;
  platform: string;
  arch: string;
}

export const WAIT_MS = 10_000;

export interface Memo {
  automatic(): Promise<boolean>;
  missing(): void;
  fetch(): Promise<boolean>;
  unready(failed: boolean): void;
}

type Hook = (payload: PluginHookPayload<"agent.open.before">) => Promise<PluginHookResult<"agent.open.before">>;

export type Missing = { reason: "off" | "downloading" | "failed" } | { reason: "place"; problem: string };

export function addMemoServer(pin: Pin, host: Host, memo: Memo, wait = WAIT_MS): Hook {
  return async ({ request }) => {
    if (request.purpose !== "interactive" || MCP_SERVER in request.mcpServers) return;
    const command = await memoCommand(pin, host, memo, wait);
    if (!command) return;
    if (typeof command !== "string") {
      return { ...request, appendSystemPrompt: [...(request.appendSystemPrompt ?? []), missingText(pin.version, command)] };
    }
    return {
      ...request,
      mcpServers: { ...request.mcpServers, [MCP_SERVER]: { type: "stdio", command, args: ["mcp"] } },
    };
  };
}

export function missingText(version: string, missing: Missing): string {
  const why = {
    off: `memo ${version} is not downloaded, and the switch "Download memo automatically" in the settings of the memo plugin (Settings, Plugins) is off. Switching it on downloads memo.`,
    downloading: `the download of memo ${version} was still running when this session started. The settings of the memo plugin (Settings, Plugins) show the download, under the switch "Download memo automatically".`,
    failed: `the download of memo ${version} failed. The settings of the memo plugin (Settings, Plugins) show the error and a button that downloads memo again, under the switch "Download memo automatically".`,
    place: `the plugin has no place to keep memo ${version}. ${missing.reason === "place" ? missing.problem : ""}`,
  }[missing.reason];
  return `The memo MCP server is missing in this session: ${why} An agent gets memo only when it starts, so this session has none until it starts again. Tell the user this in your first reply, briefly and once.`;
}

const OS: Record<string, string> = { linux: "linux", darwin: "darwin", win32: "windows" };
const ARCH: Record<string, string> = { x64: "amd64", arm64: "arm64" };

export function supported(host: Host): boolean {
  return host.platform in OS && host.arch in ARCH;
}

export function downloads(pin: Pin, host: Host): boolean {
  return pin.version !== "" && supported(host);
}

export function asset(pin: Pin, host: Host) {
  const windows = host.platform === "win32";
  return {
    archive: `agent-memos_${pin.version}_${OS[host.platform]}_${ARCH[host.arch]}.${windows ? "zip" : "tar.gz"}`,
    format: windows ? ("zip" as const) : ("tar.gz" as const),
    entry: windows ? "memo.exe" : "memo",
  };
}

export async function memoCommand(pin: Pin, host: Host, memo: Memo, wait = WAIT_MS): Promise<string | Missing | undefined> {
  if (!downloads(pin, host)) return undefined;
  let binary: string;
  try {
    binary = binaryPath(pin, host);
  } catch (err) {
    const problem = err instanceof Error ? err.message : String(err);
    console.error(`memo plugin: ${problem}`);
    memo.unready(true);
    return { reason: "place", problem };
  }
  if (!(await isCopy(binary))) {
    if (!(await memo.automatic())) {
      memo.missing();
      return { reason: "off" };
    }
    let timer: ReturnType<typeof setTimeout> | undefined;
    const failed = await Promise.race([
      memo.fetch().then((ok) => !ok),
      new Promise<false>((resolve) => {
        timer = setTimeout(() => resolve(false), wait);
      }),
    ]);
    clearTimeout(timer);
    if (!(await isCopy(binary))) {
      memo.unready(failed);
      return { reason: failed ? "failed" : "downloading" };
    }
  }
  await utimes(binary, new Date(), new Date()).catch(() => {});
  await sweep(host, binary);
  return binary;
}

function absoluteWindows(path: string): boolean {
  return /^[a-zA-Z]:[\\/]|^\\\\/.test(path);
}

export async function isCopy(file: string): Promise<boolean> {
  try {
    await access(file, constants.X_OK);
    return (await stat(file)).isFile();
  } catch {
    return false;
  }
}

export function binaryPath(pin: Pin, host: Host): string {
  if (host.platform === "win32") {
    const local = host.env.LOCALAPPDATA ?? "";
    if (!absoluteWindows(local)) throw new Error("LOCALAPPDATA of the Paseo daemon is no absolute path.");
    return win32.join(local, "agent-memos", `memo-${pin.version}.exe`);
  }
  return posix.join(cacheDir(host.env), "agent-memos", `memo-${pin.version}`);
}

function cacheDir(env: Host["env"]): string {
  if (env.XDG_CACHE_HOME?.startsWith("/")) return env.XDG_CACHE_HOME;
  if (env.HOME?.startsWith("/")) return posix.join(env.HOME, ".cache");
  throw new Error("Neither XDG_CACHE_HOME nor HOME of the Paseo daemon is an absolute path.");
}

export async function sweep(host: Host, keep: string, now = Date.now()): Promise<void> {
  const path = host.platform === "win32" ? win32 : posix;
  const dir = path.dirname(keep);
  const names = await readdir(dir).catch(() => [] as string[]);
  for (const name of names) {
    if (!name.startsWith("memo-") || name === path.basename(keep)) continue;
    const file = path.join(dir, name);
    try {
      const info = await lstat(file);
      if (info.isFile() && now - info.mtimeMs > MAX_AGE_MS) await rm(file);
    } catch {}
  }
}
