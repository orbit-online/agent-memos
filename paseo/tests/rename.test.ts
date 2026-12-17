import * as fs from "node:fs/promises";
import { mkdtemp, readdir, readFile, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { asset, binaryPath } from "../server/memo";
import { install } from "../server/release";
import { github, native, release, send, serve } from "./helpers";

vi.mock("node:fs/promises", async (original) => {
  const actual = await original<typeof import("node:fs/promises")>();
  return { ...actual, rename: vi.fn(actual.rename) };
});

const { files, pin } = release();
let tmp: string;
let close: () => Promise<void>;
beforeEach(async () => {
  tmp = await mkdtemp(join(tmpdir(), "memo-paseo-"));
});
afterEach(async () => {
  await close();
  await rm(tmp, { recursive: true, force: true });
});

const busy = () => Object.assign(new Error("EPERM: operation not permitted"), { code: "EPERM" });

it("counts a failed rename as installed when the copy is there", async () => {
  const host = native({ XDG_CACHE_HOME: tmp, LOCALAPPDATA: tmp });
  const archive = asset(pin, host).archive;
  const server = await serve({ [github(archive)]: send(files[archive]) });
  close = server.close;
  const target = binaryPath(pin, host);
  vi.mocked(fs.rename).mockImplementationOnce(async () => {
    await writeFile(target, "running copy", { mode: 0o700 });
    throw busy();
  });
  expect(await install(pin, host, server.fetch)).toBe(target);
  expect(await readFile(target, "utf8")).toBe("running copy");
  expect(await readdir(dirname(target))).toEqual([target.slice(dirname(target).length + 1)]);
});

it("reports a failed rename without the copy and leaves no partial file", async () => {
  const host = native({ XDG_CACHE_HOME: tmp, LOCALAPPDATA: tmp });
  const archive = asset(pin, host).archive;
  const server = await serve({ [github(archive)]: send(files[archive]) });
  close = server.close;
  vi.mocked(fs.rename).mockImplementationOnce(async () => {
    throw busy();
  });
  await expect(install(pin, host, server.fetch)).rejects.toThrow(`Cannot put ${binaryPath(pin, host)}: EPERM: operation not permitted`);
  expect(await readdir(join(tmp, "agent-memos"))).toEqual([]);
});
