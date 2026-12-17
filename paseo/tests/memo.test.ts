import { lstat, lutimes, mkdir, mkdtemp, readdir, readFile, rm, stat, symlink, utimes, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import contribute from "../index.server";
import { download, notDownloaded, notReady } from "../server/download";
import { addMemoServer, asset, binaryPath, type Host, type Memo, memoCommand, missingText, type Pin, sweep } from "../server/memo";
import { SETTINGS_SCREEN } from "../shared/download";
import { github, MEMO, native, open, release, type Route, send, serve, VERSION } from "./helpers";

const unpinned: Pin = { version: "", checksums: "" };
const { files, pin } = release();
const DAY = 24 * 3600 * 1000;
const exe = process.platform === "win32" ? ".exe" : "";

let tmp: string;
let cleanup: (() => Promise<void>)[] = [];
beforeEach(async () => {
  tmp = await mkdtemp(join(tmpdir(), "memo-paseo-"));
});
afterEach(async () => {
  vi.useRealTimers();
  vi.restoreAllMocks();
  for (const step of cleanup.reverse()) await step();
  cleanup = [];
  await rm(tmp, { recursive: true, force: true });
});

const withText = (text: string) => ({ ...open().request, appendSystemPrompt: [text] });
const memo = (automatic: boolean, fetch: () => Promise<boolean> = async () => false) =>
  ({ automatic: async () => automatic, missing: vi.fn(), fetch: vi.fn(fetch), unready: vi.fn() }) satisfies Memo;
const host = (env: Record<string, string> = {}) =>
  native({ XDG_CACHE_HOME: join(tmp, "cache"), LOCALAPPDATA: join(tmp, "cache"), PATH: "", ...env });
const pathWithMemo = async () => {
  const dir = join(tmp, "path");
  await mkdir(dir);
  await writeFile(join(dir, `memo${exe}`), "#!/bin/sh\n", { mode: 0o755 });
  return dir;
};
const putCopy = async (h: Host, age = 0) => {
  const binary = binaryPath(pin, h);
  await mkdir(dirname(binary), { recursive: true });
  await writeFile(binary, MEMO, { mode: 0o700 });
  const then = new Date(Date.now() - age);
  await utimes(binary, then, then);
  return binary;
};

describe("agent.open.before", () => {
  const hook = (h: Host) => addMemoServer(pin, h, memo(false));

  it("adds memo mcp as the only change and keeps the servers of the request", async () => {
    const h = host();
    const binary = await putCopy(h);
    const before = open({ mcpServers: { other: { type: "http", url: "https://example.test/mcp" } } });
    const result = await hook(h)(before);
    expect(result).toEqual({
      ...before.request,
      mcpServers: {
        other: { type: "http", url: "https://example.test/mcp" },
        memo: { type: "stdio", command: binary, args: ["mcp"] },
      },
    });
    expect(result).not.toHaveProperty("appendSystemPrompt");
    expect(result?.tools).toEqual([]);
  });

  it("leaves a history open alone", async () => {
    const h = host();
    await putCopy(h);
    expect(await hook(h)(open({ purpose: "history" }))).toBeUndefined();
  });

  it("leaves a launch that has a server named memo alone", async () => {
    const h = host();
    await putCopy(h);
    const own = { type: "stdio" as const, command: "/x/memo", args: ["mcp"] };
    expect(await hook(h)(open({ mcpServers: { memo: own } }))).toBeUndefined();
  });

  it("registers the kept copy when it is there", async () => {
    const h = host();
    const binary = await putCopy(h);
    const result = await addMemoServer(pin, h, memo(true))(open());
    expect(result?.mcpServers.memo).toEqual({ type: "stdio", command: binary, args: ["mcp"] });
  });
});

describe("instructions when memo is missing", () => {
  it("appends to the instructions of the launch and adds no server", async () => {
    const before = open({ appendSystemPrompt: ["earlier"], mcpServers: { other: { type: "http", url: "https://example.test/mcp" } } });
    const result = await addMemoServer(pin, host(), memo(false))(before);
    expect(result).toEqual({ ...before.request, appendSystemPrompt: ["earlier", missingText(VERSION, { reason: "off" })] });
  });

  it("names the missing place", async () => {
    vi.spyOn(console, "error").mockImplementation(() => {});
    const m = memo(true);
    const result = await addMemoServer(pin, host({ XDG_CACHE_HOME: "relative", HOME: "relative", LOCALAPPDATA: "relative" }), m)(open());
    expect(result?.mcpServers).toEqual({});
    expect(result?.appendSystemPrompt?.[0]).toMatch(/^The memo MCP server is missing in this session: the plugin has no place to keep memo 9\.9\.9\. .* absolute path\. /);
    expect(m.unready).toHaveBeenCalledWith(true);
  });

  it("appends nothing for a history open or a launch that has a server named memo", async () => {
    const hook = addMemoServer(pin, host(), memo(false));
    expect(await hook(open({ purpose: "history" }))).toBeUndefined();
    const own = { type: "stdio" as const, command: "/x/memo", args: ["mcp"] };
    expect(await hook(open({ mcpServers: { memo: own } }))).toBeUndefined();
  });

  it("tells the agent the case, the version, the fix and to tell the user once", () => {
    const reasons = [{ reason: "off" }, { reason: "downloading" }, { reason: "failed" }, { reason: "place", problem: "P." }] as const;
    for (const missing of reasons) {
      const text = missingText(VERSION, missing);
      expect(text).toMatch(/^The memo MCP server is missing in this session: /);
      expect(text).toContain("memo 9.9.9");
      expect(text).toContain("An agent gets memo only when it starts");
      expect(text).toMatch(/Tell the user this in your first reply, briefly and once\.$/);
      expect(text).not.toMatch(/'s\b|\bits\b|\bsays?\b/);
      if (missing.reason !== "place") {
        expect(text).toContain('"Download memo automatically"');
        expect(text).toMatch(/the settings of the memo plugin \(Settings, Plugins\)/i);
      }
    }
    expect(missingText(VERSION, { reason: "off" })).toContain("is off. Switching it on downloads memo.");
    expect(missingText(VERSION, { reason: "downloading" })).toContain("was still running");
    expect(missingText(VERSION, { reason: "failed" })).toContain("failed.");
  });
});

describe("memoCommand", () => {
  it("adds no server without a pin, writing nothing", async () => {
    const m = memo(true);
    expect(await addMemoServer(unpinned, host({ PATH: await pathWithMemo() }), m)(open())).toBeUndefined();
    expect(m.fetch).not.toHaveBeenCalled();
    expect(m.missing).not.toHaveBeenCalled();
    expect(await readdir(tmp)).toEqual(["path"]);
  });

  it("adds no server where no release fits", async () => {
    const m = memo(true);
    const h = host({ PATH: await pathWithMemo() });
    expect(await addMemoServer(pin, { ...h, arch: "ia32" }, m)(open())).toBeUndefined();
    expect(await addMemoServer(pin, { ...h, platform: "freebsd" }, m)(open())).toBeUndefined();
    expect(m.fetch).not.toHaveBeenCalled();
    expect(m.missing).not.toHaveBeenCalled();
  });

  describe("with the switch off", () => {
    it("adds no server and notifies when the copy is missing, ignoring the PATH", async () => {
      const m = memo(false);
      expect(await addMemoServer(pin, host({ PATH: await pathWithMemo() }), m)(open())).toEqual(withText(missingText(VERSION, { reason: "off" })));
      expect(m.missing).toHaveBeenCalledOnce();
      expect(m.fetch).not.toHaveBeenCalled();
      expect(await readdir(tmp)).toEqual(["path"]);
    });

    it("marks the copy, sweeps and registers it", async () => {
      const h = host();
      const binary = await putCopy(h, 40 * DAY);
      const old = join(dirname(binary), `memo-1.0.0${exe}`);
      await writeFile(old, "");
      await utimes(old, new Date(Date.now() - 40 * DAY), new Date(Date.now() - 40 * DAY));
      const m = memo(false);
      expect(await memoCommand(pin, h, m)).toBe(binary);
      expect(Date.now() - (await stat(binary)).mtimeMs).toBeLessThan(60_000);
      expect(await readdir(dirname(binary))).toEqual([`memo-${VERSION}${exe}`]);
      expect(m.fetch).not.toHaveBeenCalled();
      expect(m.missing).not.toHaveBeenCalled();
    });

    it("never registers a copy of another release", async () => {
      const h = host();
      const other = join(dirname(binaryPath(pin, h)), `memo-1.0.0${exe}`);
      await mkdir(dirname(other), { recursive: true });
      await writeFile(other, MEMO, { mode: 0o755 });
      const m = memo(false);
      expect(await memoCommand(pin, h, m)).toEqual({ reason: "off" });
      expect(m.missing).toHaveBeenCalledOnce();
    });
  });

  describe("with the switch on", () => {
    it("marks the copy, sweeps and registers it", async () => {
      const h = host();
      const binary = await putCopy(h, 40 * DAY);
      const old = join(dirname(binary), `memo-1.0.0${exe}`);
      await writeFile(old, "");
      await utimes(old, new Date(Date.now() - 40 * DAY), new Date(Date.now() - 40 * DAY));
      const m = memo(true);
      expect(await memoCommand(pin, h, m)).toBe(binary);
      expect(Date.now() - (await stat(binary)).mtimeMs).toBeLessThan(60_000);
      expect(await readdir(dirname(binary))).toEqual([`memo-${VERSION}${exe}`]);
      expect(m.fetch).not.toHaveBeenCalled();
    });

    it("waits for the download and registers the copy it put", async () => {
      const h = host();
      const m = memo(true, async () => {
        await putCopy(h);
        return true;
      });
      expect(await memoCommand(pin, h, m)).toBe(binaryPath(pin, h));
      expect(m.fetch).toHaveBeenCalledOnce();
      expect(m.unready).not.toHaveBeenCalled();
    });

    it("returns at once after a failed download, without memo, and notifies", async () => {
      vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] });
      try {
        const m = memo(true, async () => false);
        expect(await addMemoServer(pin, host({ PATH: await pathWithMemo() }), m)(open())).toEqual(withText(missingText(VERSION, { reason: "failed" })));
        expect(m.unready).toHaveBeenCalledWith(true);
        expect(m.missing).not.toHaveBeenCalled();
        expect(vi.getTimerCount()).toBe(0);
      } finally {
        vi.useRealTimers();
      }
    });

    it("gives up after ten seconds without memo and leaves the download running", async () => {
      vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] });
      try {
        let settled = false;
        const m = memo(true, () => new Promise<boolean>(() => {}));
        const result = addMemoServer(pin, host({ PATH: await pathWithMemo() }), m)(open()).then((r) => {
          settled = true;
          return r;
        });
        while (vi.getTimerCount() !== 1) await new Promise((resolve) => setImmediate(resolve));
        await vi.advanceTimersByTimeAsync(9_999);
        expect(settled).toBe(false);
        await vi.advanceTimersByTimeAsync(1);
        expect(await result).toEqual(withText(missingText(VERSION, { reason: "downloading" })));
        expect(m.unready).toHaveBeenCalledWith(false);
        expect(m.fetch).toHaveBeenCalledOnce();
      } finally {
        vi.useRealTimers();
      }
    });

    it("never registers memo from the PATH", async () => {
      vi.spyOn(console, "error").mockImplementation(() => {});
      const PATH = await pathWithMemo();
      expect(await memoCommand(pin, host({ PATH }), memo(true), 10)).toEqual({ reason: "failed" });
      const nowhere = { XDG_CACHE_HOME: "relative", HOME: "relative", LOCALAPPDATA: "relative" };
      const m = memo(true);
      expect(await memoCommand(pin, host({ ...nowhere, PATH }), m)).toMatchObject({ reason: "place" });
      expect(m.fetch).not.toHaveBeenCalled();
      expect(m.unready).toHaveBeenCalledWith(true);
    });

    it("never registers a copy of another release", async () => {
      const h = host();
      const other = join(dirname(binaryPath(pin, h)), `memo-1.0.0${exe}`);
      await mkdir(dirname(other), { recursive: true });
      await writeFile(other, MEMO, { mode: 0o755 });
      expect(await memoCommand(pin, h, memo(true), 10)).toEqual({ reason: "failed" });
    });
  });
});

describe("places", () => {
  it("keeps the copy in the cache of the user", () => {
    const unix = { platform: "linux", arch: "x64" };
    expect(binaryPath(pin, { ...unix, env: { XDG_CACHE_HOME: "/c", HOME: "/h" } })).toBe("/c/agent-memos/memo-9.9.9");
    expect(binaryPath(pin, { ...unix, env: { XDG_CACHE_HOME: "c", HOME: "/h" } })).toBe("/h/.cache/agent-memos/memo-9.9.9");
    expect(() => binaryPath(pin, { ...unix, env: { HOME: "h" } })).toThrow(
      "Neither XDG_CACHE_HOME nor HOME of the Paseo daemon is an absolute path.",
    );
    const windows = { platform: "win32", arch: "arm64" };
    expect(binaryPath(pin, { ...windows, env: { LOCALAPPDATA: "C:\\Users\\u\\AppData\\Local" } })).toBe(
      "C:\\Users\\u\\AppData\\Local\\agent-memos\\memo-9.9.9.exe",
    );
    expect(() => binaryPath(pin, { ...windows, env: { LOCALAPPDATA: "Local" } })).toThrow(
      "LOCALAPPDATA of the Paseo daemon is no absolute path.",
    );
  });

  it("names the asset of each platform", () => {
    const of = (platform: string, arch: string) => asset(pin, { env: {}, platform, arch });
    expect(of("linux", "x64")).toEqual({ archive: "agent-memos_9.9.9_linux_amd64.tar.gz", format: "tar.gz", entry: "memo" });
    expect(of("darwin", "arm64").archive).toBe("agent-memos_9.9.9_darwin_arm64.tar.gz");
    expect(of("win32", "arm64")).toEqual({ archive: "agent-memos_9.9.9_windows_arm64.zip", format: "zip", entry: "memo.exe" });
    for (const name of Object.keys(files)) expect(pin.checksums).toContain(name);
  });
});

describe("sweep", () => {
  it("removes old copies of other versions and nothing else", async () => {
    const h = host();
    const binary = await putCopy(h, 40 * DAY);
    const dir = dirname(binary);
    const outside = join(tmp, "outside");
    await writeFile(outside, "");
    const old = new Date(Date.now() - 40 * DAY);
    const put = async (name: string, age = old) => {
      await writeFile(join(dir, name), "");
      await utimes(join(dir, name), age, age);
    };
    await put("memo-1.0.0");
    await put("memo-1.0.0.exe");
    await put("memo-9.9.9.2f1c.tmp");
    await put("memo-1.0.1", new Date(Date.now() - 29 * DAY));
    await put("memo_0.4.6_abcdef12");
    await put("notes");
    await mkdir(join(dir, "memo-dir"));
    await utimes(join(dir, "memo-dir"), old, old);
    await utimes(outside, old, old);
    let linked = false;
    try {
      await symlink(outside, join(dir, "memo-link"), "file");
      await lutimes(join(dir, "memo-link"), old, old);
      linked = true;
    } catch {}
    await sweep(h, binary);
    expect((await readdir(dir)).sort()).toEqual(
      [`memo-${VERSION}${exe}`, "memo-1.0.1", "memo-dir", "memo_0.4.6_abcdef12", "notes", ...(linked ? ["memo-link"] : [])].sort(),
    );
    expect(await readFile(outside, "utf8")).toBe("");
    if (linked) expect((await lstat(join(dir, "memo-link"))).isSymbolicLink()).toBe(true);
  });

  it("ignores a missing directory", async () => {
    await expect(sweep(host(), join(tmp, "nowhere", "memo-9.9.9"))).resolves.toBeUndefined();
  });
});

describe("download", () => {
  const archive = asset(pin, native({})).archive;

  const settings = (automatic: boolean) => {
    let listener: ((state: { status: "ready"; revision: string; values: { automatic: boolean } }) => unknown) | undefined;
    let values = { automatic };
    return {
      read: async () => ({ status: "ready" as const, revision: "r", values }),
      subscribe(next: typeof listener & {}) {
        listener = next;
        return () => {};
      },
      async set(automatic: boolean, notify = true) {
        values = { automatic };
        if (notify) await listener?.({ status: "ready", revision: "r", values });
      },
    };
  };

  const setup = async (automatic: boolean, routes: Record<string, Route> = { [github(archive)]: send(files[archive]) }, p = pin) => {
    const server = await serve(routes);
    cleanup.push(server.close);
    const store = settings(automatic);
    const notify = vi.fn(async () => ({ status: "sent" }));
    const h = host();
    const d = download({ pin: p, host: h, settings: store, notify, fetch: server.fetch });
    cleanup.push(async () => d.dispose());
    return { store, notify, host: h, hits: server.hits, memo: d, binary: binaryPath(pin, h) };
  };

  it("sends one notification per start, with a key, that leads to the settings", async () => {
    const { memo, notify } = await setup(false);
    memo.memo.missing();
    memo.memo.missing();
    expect(notify).toHaveBeenCalledOnce();
    expect(notify).toHaveBeenCalledWith(notDownloaded(VERSION));
    expect(notDownloaded(VERSION).key).toBeTruthy();
    expect(notDownloaded(VERSION).data).toEqual({ screen: SETTINGS_SCREEN });
  });

  it("reports the pinned release and where it goes", async () => {
    const { memo, binary } = await setup(false);
    expect(await memo.state()).toEqual({
      kind: "pinned",
      version: VERSION,
      source: `https://github.com/orbit-online/agent-memos/releases/download/v${VERSION}/`,
      binary,
      installed: false,
      downloading: false,
      error: null,
    });
    expect(await (await setup(false, {}, unpinned)).memo.state()).toEqual({ kind: "none", reason: "unpinned" });
  });

  it("reports a machine without a release", async () => {
    const d = download({
      pin,
      host: { env: {}, platform: "freebsd", arch: "x64" },
      settings: settings(true),
      notify: async () => ({}),
      fetch: async () => {
        throw new Error("no fetch");
      },
    });
    expect(await d.state()).toEqual({ kind: "none", reason: "unsupported", platform: "freebsd", arch: "x64" });
  });

  it("refuses to download with the switch off", async () => {
    const { memo, hits } = await setup(false);
    await expect(memo.install()).rejects.toThrow("The automatic download is off.");
    expect(hits).toEqual([]);
    expect(await readdir(tmp)).not.toContain("cache");
  });

  it("downloads in the background when the switch goes on", async () => {
    const { memo, binary } = await setup(true);
    expect(await memo.install()).toMatchObject({ kind: "pinned", downloading: true });
    await memo.fetched();
    expect(await memo.state()).toMatchObject({ installed: true, downloading: false, error: null });
    expect(await readFile(binary)).toEqual(MEMO);
  });

  it("downloads once when asked twice at once", async () => {
    let release!: () => void;
    const held = new Promise<void>((resolve) => {
      release = resolve;
    });
    const { memo, hits } = await setup(true, {
      [github(archive)]: (req, res) => {
        void held.then(() => send(files[archive])(req, res));
      },
    });
    memo.memo.fetch();
    await memo.install();
    memo.memo.fetch();
    await vi.waitFor(() => expect(hits).toHaveLength(1));
    release();
    await memo.fetched();
    expect(hits).toEqual([github(archive)]);
    expect(await memo.state()).toMatchObject({ installed: true });
  });

  it("downloads nothing when the copy is there", async () => {
    const { memo, hits, host: h } = await setup(true);
    await putCopy(h);
    await memo.install();
    await memo.fetched();
    expect(hits).toEqual([]);
  });

  it("opens at once share one download and get the copy", async () => {
    let release!: () => void;
    const held = new Promise<void>((resolve) => {
      release = resolve;
    });
    const { memo, hits, host: h, notify, binary } = await setup(true, {
      [github(archive)]: (req, res) => {
        void held.then(() => send(files[archive])(req, res));
      },
    });
    const hook = addMemoServer(pin, h, memo.memo);
    const opens = [hook(open()), hook(open()), hook(open())];
    await vi.waitFor(() => expect(hits).toHaveLength(1));
    release();
    for (const result of await Promise.all(opens)) expect(result?.mcpServers.memo).toMatchObject({ command: binary });
    expect(hits).toEqual([github(archive)]);
    expect(notify).not.toHaveBeenCalled();
  });

  it("an open that gives up leaves the download running for the next one", async () => {
    let release!: () => void;
    const held = new Promise<void>((resolve) => {
      release = resolve;
    });
    const { memo, hits, host: h, notify, binary } = await setup(true, {
      [github(archive)]: (req, res) => {
        void held.then(() => send(files[archive])(req, res));
      },
    });
    const hook = addMemoServer(pin, h, memo.memo, 50);
    expect(await hook(open())).toEqual(withText(missingText(VERSION, { reason: "downloading" })));
    expect(notify).toHaveBeenCalledOnce();
    expect(notify).toHaveBeenCalledWith(notReady(VERSION, false));
    expect(await memo.state()).toMatchObject({ downloading: true });
    release();
    await memo.fetched();
    expect((await hook(open()))?.mcpServers.memo).toMatchObject({ command: binary });
    expect(hits).toEqual([github(archive)]);
  });

  it("an open after a failed download goes without memo and notifies once per start", async () => {
    vi.spyOn(console, "error").mockImplementation(() => {});
    const { memo, host: h, notify } = await setup(true, { [github(archive)]: send(Buffer.from("other")) });
    const hook = addMemoServer(pin, h, memo.memo);
    const started = Date.now();
    expect(await hook(open())).toEqual(withText(missingText(VERSION, { reason: "failed" })));
    expect(await hook(open())).toEqual(withText(missingText(VERSION, { reason: "failed" })));
    expect(Date.now() - started).toBeLessThan(5_000);
    expect(notify).toHaveBeenCalledOnce();
    expect(notify).toHaveBeenCalledWith(notReady(VERSION, true));
  });

  it("reports the error of a failed download and keeps the switch", async () => {
    const error = vi.spyOn(console, "error").mockImplementation(() => {});
    const { memo, store } = await setup(true, { [github(archive)]: send(Buffer.from("other")) });
    await memo.install();
    await memo.fetched();
    const state = await memo.state();
    expect(state).toMatchObject({ kind: "pinned", installed: false, downloading: false });
    expect(state.kind === "pinned" && state.error).toMatch(/^The SHA-256 of agent-memos_9\.9\.9_.*refusing to run it\.$/);
    expect((await store.read()).values.automatic).toBe(true);
    expect(error).toHaveBeenCalledWith(expect.stringContaining("downloading memo 9.9.9 failed"));
  });

  it("deletes nothing when the switch goes off, and the hook still registers the copy", async () => {
    const { memo, store, binary, host: h } = await setup(true);
    await memo.install();
    await memo.fetched();
    await store.set(false);
    expect(await readdir(dirname(binary))).toEqual([`memo-${VERSION}${exe}`]);
    expect(await memo.state()).toMatchObject({ installed: true, binary, error: null });
    expect((await addMemoServer(pin, h, memo.memo)(open()))?.mcpServers.memo).toMatchObject({ command: binary });
  });

  it("deletes nothing when the subscription is late", async () => {
    const { memo, store, binary } = await setup(true);
    await memo.install();
    await memo.fetched();
    await store.set(false, false);
    expect(await memo.state()).toMatchObject({ installed: true });
    expect(await readdir(dirname(binary))).toEqual([`memo-${VERSION}${exe}`]);
  });

  it("stops a running download when the switch goes off and leaves no partial file", async () => {
    vi.spyOn(console, "error").mockImplementation(() => {});
    let release!: () => void;
    const held = new Promise<void>((resolve) => {
      release = resolve;
    });
    const { memo, store, hits } = await setup(true, {
      [github(archive)]: (req, res) => {
        void held.then(() => send(files[archive])(req, res));
      },
    });
    await memo.install();
    await vi.waitFor(() => expect(hits).toHaveLength(1));
    await store.set(false);
    release();
    expect(await readdir(join(tmp, "cache")).catch(() => [])).toEqual([]);
    expect(await memo.state()).toMatchObject({ installed: false, downloading: false, error: null });
  });

  it("downloads nothing once the switch went off before the turn of the download", async () => {
    const { memo, store, hits } = await setup(true);
    await store.set(false, false);
    memo.memo.fetch();
    await memo.fetched();
    expect(hits).toEqual([]);
  });

  it("finds the copy at a start with the switch off", async () => {
    const first = await setup(true);
    await first.memo.install();
    await first.memo.fetched();
    const { memo } = await setup(false);
    expect(await memo.state()).toMatchObject({ installed: true });
  });
});

describe("contribute", () => {
  it("registers the hook, the RPCs and the settings, and nothing else", () => {
    const hooks: string[] = [];
    const handled: string[] = [];
    const registered: string[] = [];
    const server = new Proxy(
      {
        addHook: (name: string) => void hooks.push(name),
        handle: (contract: { name: string }) => void handled.push(contract.name),
        registerSettings: (definition: { id: string }) => {
          registered.push(definition.id);
          return { read: async () => ({ status: "ready", revision: "r", values: { automatic: false } }), subscribe: () => () => {} };
        },
        notifications: { send: async () => ({ status: "sent", notificationId: "n" }) },
      },
      {
        get: (target, key) => {
          if (key in target) return target[key as keyof typeof target];
          throw new Error(`unexpected ${String(key)}`);
        },
      },
    );
    const dispose = contribute(server as never);
    expect(hooks).toEqual(["agent.open.before"]);
    expect(handled).toEqual(["download.state", "download.install"]);
    expect(registered).toEqual(["download"]);
    if (typeof dispose === "function") dispose();
  });
});
