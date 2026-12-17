import { createHash } from "node:crypto";
import { createServer, type IncomingMessage, type ServerResponse } from "node:http";
import type { AddressInfo } from "node:net";
import { crc32, deflateRawSync, gzipSync } from "node:zlib";
import type { PluginHookPayload } from "@getpaseo/plugin/server";
import type { Host, Pin } from "../server/memo";
import type { Fetch } from "../server/release";

type Payload = PluginHookPayload<"agent.open.before">;

export const open = (request: Partial<Payload["request"]> = {}) =>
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

export const native = (env: Record<string, string>): Host => ({ env, platform: process.platform, arch: process.arch });

export interface Entry {
  name: string;
  data: string | Buffer;
  type?: string;
}

export function tar(entries: Entry[]): Buffer {
  const blocks: Buffer[] = [];
  for (const { name, data, type = "0" } of entries) {
    const body = Buffer.from(data);
    const header = Buffer.alloc(512);
    header.write(name, 0, 100);
    header.write("0000755\0", 100);
    header.write("0000000\0", 108);
    header.write("0000000\0", 116);
    header.write(`${body.length.toString(8).padStart(11, "0")}\0`, 124);
    header.write("00000000000\0", 136);
    header.write("        ", 148);
    header.write(type, 156);
    header.write("ustar\0", 257);
    header.write("00", 263);
    const sum = header.reduce((a, b) => a + b, 0);
    header.write(`${sum.toString(8).padStart(6, "0")}\0 `, 148);
    blocks.push(header, body, Buffer.alloc((512 - (body.length % 512)) % 512));
  }
  blocks.push(Buffer.alloc(1024));
  return gzipSync(Buffer.concat(blocks));
}

export function pax(key: string, value: string): string {
  const rest = ` ${key}=${value}\n`;
  let length = rest.length + 1;
  while (`${length}${rest}`.length !== length) length++;
  return `${length}${rest}`;
}

export function zip(entries: Entry[], stored = false): Buffer {
  const locals: Buffer[] = [];
  const central: Buffer[] = [];
  let offset = 0;
  for (const { name, data } of entries) {
    const body = Buffer.from(data);
    const packed = stored ? body : deflateRawSync(body);
    const path = Buffer.from(name);
    const local = Buffer.alloc(30);
    local.writeUInt32LE(0x04034b50, 0);
    local.writeUInt16LE(20, 4);
    local.writeUInt16LE(stored ? 0 : 8, 8);
    local.writeUInt32LE(crc32(body), 14);
    local.writeUInt32LE(packed.length, 18);
    local.writeUInt32LE(body.length, 22);
    local.writeUInt16LE(path.length, 26);
    const entry = Buffer.alloc(46);
    entry.writeUInt32LE(0x02014b50, 0);
    entry.writeUInt16LE(20, 4);
    entry.writeUInt16LE(20, 6);
    entry.writeUInt16LE(stored ? 0 : 8, 10);
    entry.writeUInt32LE(crc32(body), 16);
    entry.writeUInt32LE(packed.length, 20);
    entry.writeUInt32LE(body.length, 24);
    entry.writeUInt16LE(path.length, 28);
    entry.writeUInt32LE(offset, 42);
    locals.push(local, path, packed);
    central.push(entry, path);
    offset += 30 + path.length + packed.length;
  }
  const directory = Buffer.concat(central);
  const end = Buffer.alloc(22);
  end.writeUInt32LE(0x06054b50, 0);
  end.writeUInt16LE(entries.length, 8);
  end.writeUInt16LE(entries.length, 10);
  end.writeUInt32LE(directory.length, 12);
  end.writeUInt32LE(offset, 16);
  return Buffer.concat([...locals, directory, end]);
}

export const sha256 = (data: Buffer) => createHash("sha256").update(data).digest("hex");

export const VERSION = "9.9.9";
export const MEMO = Buffer.from("#!/bin/sh\necho memo\n");

export function release(version = VERSION) {
  const files: Record<string, Buffer> = {};
  const extras = [
    { name: "LICENSE", data: "license" },
    { name: "README.md", data: "readme" },
  ];
  for (const os of ["linux", "darwin", "windows"]) {
    for (const arch of ["amd64", "arm64"]) {
      files[`agent-memos_${version}_${os}_${arch}.${os === "windows" ? "zip" : "tar.gz"}`] =
        os === "windows"
          ? zip([...extras, { name: "memo.exe", data: MEMO }])
          : tar([...extras, { name: "memo", data: MEMO }]);
    }
  }
  const pin: Pin = {
    version,
    checksums: `${Object.entries(files)
      .map(([name, data]) => `${sha256(data)}  ${name}`)
      .join("\n")}\n`,
  };
  return { files, pin };
}

export type Route = (req: IncomingMessage, res: ServerResponse) => void;

export async function serve(routes: Record<string, Route>) {
  const hits: string[] = [];
  const server = createServer((req, res) => {
    hits.push(req.url ?? "");
    const route = routes[req.url ?? ""];
    if (route) return route(req, res);
    res.statusCode = 404;
    res.end();
  });
  await new Promise<void>((resolve) => server.listen(0, "127.0.0.1", resolve));
  const { port } = server.address() as AddressInfo;
  const local: Fetch = (url, init) => {
    const target = new URL(url);
    return fetch(`http://127.0.0.1:${port}/${target.host}${target.pathname}`, init);
  };
  return {
    fetch: local,
    hits,
    close: () =>
      new Promise<void>((resolve) => {
        server.closeAllConnections();
        server.close(() => resolve());
      }),
  };
}

export const github = (archive: string, version = VERSION) =>
  `/github.com/orbit-online/agent-memos/releases/download/v${version}/${archive}`;

export const send =
  (data: Buffer): Route =>
  (_req, res) => {
    res.writeHead(200, { "content-length": data.length });
    res.end(data);
  };

export const redirect =
  (location: string, status = 302): Route =>
  (_req, res) => {
    res.writeHead(status, { location });
    res.end();
  };
