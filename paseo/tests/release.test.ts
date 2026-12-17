import { mkdtemp, readdir, readFile, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { gunzipSync, gzipSync } from "node:zlib";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { unpack } from "../server/archive";
import { asset, binaryPath, type Host } from "../server/memo";
import { install } from "../server/release";
import { github, MEMO, native, pax, redirect, release, type Route, send, serve, sha256, tar, zip } from "./helpers";

const LIMIT = 1 << 20;

describe("unpack", () => {
  const extras = [
    { name: "LICENSE", data: "license" },
    { name: "README.md", data: "readme" },
  ];

  it("takes memo from a tar.gz beside other files", () => {
    expect(unpack(tar([...extras, { name: "memo", data: MEMO }]), "tar.gz", "memo", LIMIT)).toEqual(MEMO);
    expect(unpack(tar([{ name: "./memo", data: MEMO }]), "tar.gz", "memo", LIMIT)).toEqual(MEMO);
  });

  it("follows a pax path and a GNU long name", () => {
    const viaPax = tar([
      { name: "PaxHeader", data: pax("path", "memo"), type: "x" },
      { name: "other", data: MEMO },
    ]);
    expect(unpack(viaPax, "tar.gz", "memo", LIMIT)).toEqual(MEMO);
    const viaLong = tar([
      { name: "././@LongLink", data: "memo\0", type: "L" },
      { name: "other", data: MEMO },
    ]);
    expect(unpack(viaLong, "tar.gz", "memo", LIMIT)).toEqual(MEMO);
  });

  it("skips entries that are no regular file", () => {
    expect(() => unpack(tar([{ name: "memo", data: "", type: "5" }]), "tar.gz", "memo", LIMIT)).toThrow(
      "Cannot unpack memo: the archive has no such entry",
    );
  });

  it("takes memo.exe from a deflated and from a stored zip", () => {
    const entries = [...extras, { name: "memo.exe", data: MEMO }];
    expect(unpack(zip(entries), "zip", "memo.exe", LIMIT)).toEqual(MEMO);
    expect(unpack(zip(entries, true), "zip", "memo.exe", LIMIT)).toEqual(MEMO);
  });

  it("refuses an archive without the entry", () => {
    expect(() => unpack(tar(extras), "tar.gz", "memo", LIMIT)).toThrow("Cannot unpack memo: the archive has no such entry");
    expect(() => unpack(zip(extras), "zip", "memo.exe", LIMIT)).toThrow("Cannot unpack memo.exe: the archive has no such entry");
  });

  it("refuses a truncated archive", () => {
    const whole = tar([{ name: "memo", data: Buffer.alloc(4096, 1) }]);
    expect(() => unpack(whole.subarray(0, whole.length - 600), "tar.gz", "memo", LIMIT)).toThrow(/^Cannot unpack memo: /);
    const cut = gzipSync(gunzipSync(whole).subarray(0, 1024));
    expect(() => unpack(cut, "tar.gz", "memo", LIMIT)).toThrow("Cannot unpack memo: the archive is truncated");
    const packed = zip([{ name: "memo.exe", data: Buffer.alloc(4096, 1) }]);
    expect(() => unpack(packed.subarray(0, 60), "zip", "memo.exe", LIMIT)).toThrow(/^Cannot unpack memo\.exe: /);
  });

  it("refuses more than the limit", () => {
    const big = Buffer.alloc(LIMIT + 1);
    expect(() => unpack(tar([{ name: "memo", data: big }]), "tar.gz", "memo", LIMIT)).toThrow(/^Cannot unpack memo: /);
    expect(() => unpack(zip([{ name: "memo.exe", data: big }]), "zip", "memo.exe", LIMIT)).toThrow(
      "Cannot unpack memo.exe: the entry is too large",
    );
  });
});

describe("install", () => {
  const { files, pin } = release();
  let tmp: string;
  let host: Host;
  let archive: string;
  let close: (() => Promise<void>) | undefined;

  beforeEach(async () => {
    tmp = await mkdtemp(join(tmpdir(), "memo-paseo-"));
    host = native({ XDG_CACHE_HOME: tmp, LOCALAPPDATA: tmp });
    archive = asset(pin, host).archive;
  });
  afterEach(async () => {
    await close?.();
    close = undefined;
    await rm(tmp, { recursive: true, force: true });
  });

  const server = async (routes: Record<string, Route>) => {
    const s = await serve(routes);
    close = s.close;
    return s;
  };
  const left = async () => (await readdir(join(tmp, "agent-memos")).catch(() => [])).sort();

  it("downloads, checks and keeps the archive of this machine", async () => {
    const { fetch, hits } = await server({ [github(archive)]: send(files[archive]) });
    const target = await install(pin, host, fetch);
    expect(target).toBe(binaryPath(pin, host));
    expect(await readFile(target)).toEqual(MEMO);
    expect(await left()).toEqual([process.platform === "win32" ? "memo-9.9.9.exe" : "memo-9.9.9"]);
    expect(hits).toEqual([github(archive)]);
    expect(archive).toMatch(process.platform === "win32" ? /_windows_(amd64|arm64)\.zip$/ : /_(linux|darwin)_(amd64|arm64)\.tar\.gz$/);
  });

  it("follows redirects within HTTPS", async () => {
    const { fetch, hits } = await server({
      [github(archive)]: redirect("https://objects.example/a"),
      "/objects.example/a": redirect("/b", 307),
      "/objects.example/b": send(files[archive]),
    });
    expect(await readFile(await install(pin, host, fetch))).toEqual(MEMO);
    expect(hits).toEqual([github(archive), "/objects.example/a", "/objects.example/b"]);
  });

  it("refuses a redirect away from HTTPS", async () => {
    const { fetch, hits } = await server({ [github(archive)]: redirect("http://objects.example/a") });
    await expect(install(pin, host, fetch)).rejects.toThrow("Refusing to fetch http://objects.example/a, which is no HTTPS URL.");
    expect(hits).toEqual([github(archive)]);
    expect(await left()).toEqual([]);
  });

  it("stops after ten redirects", async () => {
    const { fetch } = await server({ [github(archive)]: redirect(`https://github.com${github(archive).slice("/github.com".length)}`) });
    await expect(install(pin, host, fetch)).rejects.toThrow(/more than 10 redirects\.$/);
  });

  it("refuses an archive that does not match the pin", async () => {
    const { fetch } = await server({ [github(archive)]: send(tar([{ name: "memo", data: "other" }])) });
    await expect(install(pin, host, fetch)).rejects.toThrow(
      new RegExp(`^The SHA-256 of ${archive.replace(/\./g, "\\.")} is [0-9a-f]{64}, but the plugin pins ${sha256(files[archive])}; refusing to run it\\.$`),
    );
    expect(await left()).toEqual([]);
  });

  it("reports a missing asset", async () => {
    const { fetch } = await server({});
    await expect(install(pin, host, fetch)).rejects.toThrow(
      `Could not fetch https://github.com/orbit-online/agent-memos/releases/download/v9.9.9/${archive}: the server answered 404.`,
    );
  });

  it("refuses an archive the pin does not name", async () => {
    const { fetch, hits } = await server({});
    await expect(install({ ...pin, checksums: "" }, host, fetch)).rejects.toThrow(`The plugin pins no SHA-256 for ${archive}.`);
    expect(hits).toEqual([]);
  });

  it("reports a download that breaks off", async () => {
    const data = files[archive];
    const { fetch } = await server({
      [github(archive)]: (_req, res) => {
        res.writeHead(200, { "content-length": data.length });
        res.write(data.subarray(0, data.length >> 1), () => res.destroy());
      },
    });
    await expect(install(pin, host, fetch)).rejects.toThrow(/^Could not fetch https:\/\/github\.com\/.*: /);
    expect(await left()).toEqual([]);
  });

  it("refuses more than the size limit, announced or not", async () => {
    const limits = { bytes: 100, ms: 10_000 };
    const unannounced = release("9.9.8").pin;
    const { fetch } = await server({
      [github(archive)]: send(files[archive]),
      [github(asset(unannounced, host).archive, "9.9.8")]: (_req, res) => {
        res.writeHead(200);
        res.write(Buffer.alloc(80));
        res.end(Buffer.alloc(80));
      },
    });
    await expect(install(pin, host, fetch, limits)).rejects.toThrow(/: it is larger than 100 bytes\.$/);
    await expect(install(unannounced, host, fetch, limits)).rejects.toThrow(/: it is larger than 100 bytes\.$/);
  });

  it("gives up after the time limit", async () => {
    const { fetch } = await server({
      [github(archive)]: (_req, res) => {
        res.writeHead(200, { "content-length": 1000 });
        res.write(Buffer.alloc(10));
      },
    });
    await expect(install(pin, host, fetch, { bytes: LIMIT, ms: 300 })).rejects.toThrow("The download took longer than 0.3 seconds.");
  });
});
