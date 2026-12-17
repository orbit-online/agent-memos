import { createHash, randomUUID } from "node:crypto";
import { mkdir, rename, rm, writeFile } from "node:fs/promises";
import { dirname } from "node:path";
import { unpack } from "./archive";
import { asset, binaryPath, type Host, isCopy, type Pin, RELEASES } from "./memo";

export type Fetch = (url: string, init: RequestInit) => Promise<Response>;

export interface Limits {
  bytes: number;
  ms: number;
}

export const LIMITS: Limits = { bytes: 128 << 20, ms: 120_000 };
const MAX_REDIRECTS = 10;

export async function install(pin: Pin, host: Host, fetch: Fetch, limits = LIMITS, signal?: AbortSignal): Promise<string> {
  const target = binaryPath(pin, host);
  const { archive, format, entry } = asset(pin, host);
  const want = pin.checksums.split("\n").find((line) => line.trim().split(/\s+/)[1] === archive)?.trim().split(/\s+/)[0];
  if (!want) throw new Error(`The plugin pins no SHA-256 for ${archive}.`);
  const abort = new AbortController();
  const stop = () => abort.abort();
  let late = false;
  const timer = setTimeout(() => {
    late = true;
    abort.abort();
  }, limits.ms);
  signal?.addEventListener("abort", stop);
  let data: Buffer;
  try {
    data = await get(`${RELEASES}/v${pin.version}/${archive}`, fetch, limits.bytes, abort.signal);
  } catch (err) {
    if (late) throw new Error(`The download took longer than ${limits.ms / 1000} seconds.`);
    throw err;
  } finally {
    clearTimeout(timer);
    signal?.removeEventListener("abort", stop);
  }
  const got = createHash("sha256").update(data).digest("hex");
  if (got !== want.toLowerCase()) {
    throw new Error(`The SHA-256 of ${archive} is ${got}, but the plugin pins ${want}; refusing to run it.`);
  }
  const binary = unpack(data, format, entry, limits.bytes);
  await mkdir(dirname(target), { recursive: true, mode: 0o700 });
  const tmp = `${target}.${randomUUID()}.tmp`;
  try {
    await writeFile(tmp, binary, { flag: "wx", mode: 0o700 });
    await rename(tmp, target);
  } catch (err) {
    if (!(await isCopy(target))) throw new Error(`Cannot put ${target}: ${err instanceof Error ? err.message : err}`);
  } finally {
    await rm(tmp, { force: true }).catch(() => {});
  }
  return target;
}

async function get(start: string, fetch: Fetch, limit: number, signal: AbortSignal): Promise<Buffer> {
  let url = new URL(start);
  for (let hops = 0; ; hops++) {
    if (url.protocol !== "https:") throw new Error(`Refusing to fetch ${url.href}, which is no HTTPS URL.`);
    let res: Response;
    try {
      res = await fetch(url.href, { redirect: "manual", signal });
    } catch (err) {
      throw new Error(`Could not fetch ${url.href}: ${reason(err)}.`);
    }
    const location = res.headers.get("location");
    if (res.status >= 300 && res.status < 400 && location) {
      await res.body?.cancel().catch(() => {});
      if (hops === MAX_REDIRECTS) throw new Error(`Could not fetch ${start}: more than ${MAX_REDIRECTS} redirects.`);
      url = new URL(location, url);
      continue;
    }
    if (!res.ok || !res.body) {
      await res.body?.cancel().catch(() => {});
      throw new Error(`Could not fetch ${url.href}: the server answered ${res.status}.`);
    }
    if (Number(res.headers.get("content-length")) > limit) {
      await res.body.cancel().catch(() => {});
      throw new Error(`Could not fetch ${url.href}: it is larger than ${limit} bytes.`);
    }
    const chunks: Uint8Array[] = [];
    let size = 0;
    const reader = res.body.getReader();
    try {
      for (;;) {
        const { done, value } = await reader.read();
        if (done) break;
        size += value.length;
        if (size > limit) throw new Error(`it is larger than ${limit} bytes`);
        chunks.push(value);
      }
    } catch (err) {
      await reader.cancel().catch(() => {});
      throw new Error(`Could not fetch ${url.href}: ${reason(err)}.`);
    }
    return Buffer.concat(chunks);
  }
}

function reason(err: unknown): string {
  if (!(err instanceof Error)) return String(err);
  const cause = err.cause instanceof Error ? `: ${err.cause.message}` : "";
  return `${err.message}${cause}`;
}
