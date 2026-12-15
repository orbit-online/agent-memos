import { chmod, mkdtemp, readdir, readFile, rm, stat, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { PluginHookPayload } from "@getpaseo/plugin/server";
import contribute from "../index.server";
import { addMemoServer, memoCommand, type Pin } from "../server/memo";
import { WRAPPER } from "../server/wrapper";

type Payload = PluginHookPayload<"agent.open.before">;

const open = (request: Partial<Payload["request"]> = {}) =>
  ({
    request: {
      agentId: "a",
      workspaceId: null,
      provider: "claude",
      cwd: "/tmp",
      reason: "create",
      purpose: "interactive",
      title: null,
      background: false,
      labels: {},
      metadata: {},
      tools: [],
      env: {},
      mcpServers: {},
      ...request,
    },
  }) as Payload;

const unpinned: Pin = { version: "", checksums: "" };
const pinned: Pin = { version: "9.9.9", checksums: "0000  agent-memos_9.9.9_linux_amd64.tar.gz\n" };
const linux = (env: Record<string, string>) => ({ env, platform: "linux" });

let tmp: string;
beforeEach(async () => {
  tmp = await mkdtemp(join(tmpdir(), "memo-paseo-"));
});
afterEach(async () => {
  vi.restoreAllMocks();
  await rm(tmp, { recursive: true, force: true });
});

describe("agent.open.before", () => {
  const hook = addMemoServer(unpinned, WRAPPER, linux({ HOME: "/nonexistent" }));

  it("adds memo mcp as the only change and keeps the servers of the request", async () => {
    const before = open({ mcpServers: { other: { type: "http", url: "https://example.test/mcp" } } });
    const result = await hook(before);
    expect(result).toEqual({
      ...before.request,
      mcpServers: {
        other: { type: "http", url: "https://example.test/mcp" },
        memo: { type: "stdio", command: "memo", args: ["mcp"] },
      },
    });
    expect(result).not.toHaveProperty("appendSystemPrompt");
    expect(result?.tools).toEqual([]);
  });

  it("leaves a history open alone", async () => {
    expect(await hook(open({ purpose: "history" }))).toBeUndefined();
  });

  it("leaves a launch that has a server named memo alone", async () => {
    const own = { type: "stdio" as const, command: "/x/memo", args: ["mcp"] };
    expect(await hook(open({ mcpServers: { memo: own } }))).toBeUndefined();
  });

  it("registers the wrapper when a release is pinned", async () => {
    const result = await addMemoServer(pinned, WRAPPER, linux({ XDG_CACHE_HOME: tmp }))(open());
    expect(result?.mcpServers.memo).toEqual({
      type: "stdio",
      command: join(tmp, "agent-memos/paseo/9.9.9/bin/memo"),
      args: ["mcp"],
    });
  });
});

describe("memoCommand", () => {
  const files = async (dir: string) =>
    Object.fromEntries(
      await Promise.all(
        ["bin/memo", "version", "checksums.txt"].map(async (name) => {
          const path = join(dir, name);
          const s = await stat(path);
          return [name, { text: await readFile(path, "utf8"), mode: s.mode & 0o777, ino: s.ino, mtime: s.mtimeMs }];
        }),
      ),
    );

  it("runs memo from the PATH without a pin", async () => {
    expect(await memoCommand(unpinned, WRAPPER, linux({ XDG_CACHE_HOME: tmp }))).toBe("memo");
    expect(await readdir(tmp)).toEqual([]);
  });

  it("writes the wrapper and the pin into the cache", async () => {
    const dir = join(tmp, "agent-memos/paseo/9.9.9");
    expect(await memoCommand(pinned, WRAPPER, linux({ XDG_CACHE_HOME: tmp }))).toBe(join(dir, "bin/memo"));
    const written = await files(dir);
    expect(written["bin/memo"]).toMatchObject({ text: WRAPPER, mode: 0o700 });
    expect(written.version).toMatchObject({ text: "9.9.9", mode: 0o600 });
    expect(written["checksums.txt"]).toMatchObject({ text: pinned.checksums, mode: 0o600 });
    for (const d of ["agent-memos", "agent-memos/paseo", "agent-memos/paseo/9.9.9", "agent-memos/paseo/9.9.9/bin"]) {
      expect((await stat(join(tmp, d))).mode & 0o777).toBe(0o700);
    }
    expect((await readdir(dir)).sort()).toEqual(["bin", "checksums.txt", "version"]);
    expect(await readdir(join(dir, "bin"))).toEqual(["memo"]);
  });

  it("uses HOME/.cache when XDG_CACHE_HOME is not absolute", async () => {
    expect(await memoCommand(pinned, WRAPPER, linux({ XDG_CACHE_HOME: "relative", HOME: tmp }))).toBe(
      join(tmp, ".cache/agent-memos/paseo/9.9.9/bin/memo"),
    );
  });

  it("writes nothing when the files are there", async () => {
    const host = linux({ XDG_CACHE_HOME: tmp });
    await memoCommand(pinned, WRAPPER, host);
    const before = await files(join(tmp, "agent-memos/paseo/9.9.9"));
    await memoCommand(pinned, WRAPPER, host);
    expect(await files(join(tmp, "agent-memos/paseo/9.9.9"))).toEqual(before);
  });

  it("leaves the files of another release alone", async () => {
    const host = linux({ XDG_CACHE_HOME: tmp });
    await memoCommand(pinned, WRAPPER, host);
    const before = await files(join(tmp, "agent-memos/paseo/9.9.9"));
    const next: Pin = { version: "9.9.10", checksums: "1111  agent-memos_9.9.10_linux_amd64.tar.gz\n" };
    expect(await memoCommand(next, WRAPPER, host)).toBe(join(tmp, "agent-memos/paseo/9.9.10/bin/memo"));
    expect(await files(join(tmp, "agent-memos/paseo/9.9.9"))).toEqual(before);
  });

  it("restores files that changed or went", async () => {
    const host = linux({ XDG_CACHE_HOME: tmp });
    const dir = join(tmp, "agent-memos/paseo/9.9.9");
    await memoCommand(pinned, WRAPPER, host);
    await writeFile(join(dir, "version"), "1.0.0");
    await rm(join(dir, "checksums.txt"));
    await chmod(join(dir, "bin/memo"), 0o600);
    await memoCommand(pinned, WRAPPER, host);
    const written = await files(dir);
    expect(written["bin/memo"]).toMatchObject({ text: WRAPPER, mode: 0o700 });
    expect(written.version).toMatchObject({ text: "9.9.9", mode: 0o600 });
    expect(written["checksums.txt"]).toMatchObject({ text: pinned.checksums, mode: 0o600 });
    expect((await readdir(dir)).sort()).toEqual(["bin", "checksums.txt", "version"]);
  });

  it("runs memo from the PATH when the cache cannot be written", async () => {
    const error = vi.spyOn(console, "error").mockImplementation(() => {});
    await writeFile(join(tmp, "file"), "");
    expect(await memoCommand(pinned, WRAPPER, linux({ XDG_CACHE_HOME: join(tmp, "file") }))).toBe("memo");
    expect(error).toHaveBeenCalledWith(expect.stringContaining("writing the wrapper failed"));
  });

  it("runs memo from the PATH when there is no absolute cache", async () => {
    vi.spyOn(console, "error").mockImplementation(() => {});
    expect(await memoCommand(pinned, WRAPPER, linux({ HOME: "relative" }))).toBe("memo");
  });

  it("runs memo from the PATH on Windows", async () => {
    expect(await memoCommand(pinned, WRAPPER, { env: { XDG_CACHE_HOME: tmp }, platform: "win32" })).toBe("memo");
    expect(await readdir(tmp)).toEqual([]);
  });
});

describe("contribute", () => {
  it("registers the one hook and nothing else", () => {
    const hooks: string[] = [];
    const server = new Proxy(
      { addHook: (name: string) => void hooks.push(name) },
      {
        get: (target, key) => {
          if (key in target) return target[key as keyof typeof target];
          throw new Error(`unexpected ${String(key)}`);
        },
      },
    );
    contribute(server as never);
    expect(hooks).toEqual(["agent.open.before"]);
  });
});
