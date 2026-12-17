import { gunzipSync, inflateRawSync } from "node:zlib";

export function unpack(archive: Buffer, format: "tar.gz" | "zip", entry: string, limit: number): Buffer {
  try {
    return format === "zip" ? unzip(archive, entry, limit) : untar(gunzipSync(archive, { maxOutputLength: limit }), entry);
  } catch (err) {
    throw new Error(`Cannot unpack ${entry}: ${err instanceof Error ? err.message : err}`);
  }
}

function untar(tar: Buffer, entry: string): Buffer {
  let long: string | undefined;
  for (let at = 0; at + 512 <= tar.length; ) {
    const header = tar.subarray(at, at + 512);
    if (header.every((b) => b === 0)) break;
    if (header[124] & 0x80) throw new Error("an entry of the archive is too large");
    const size = parseInt(text(header.subarray(124, 136)).trim() || "0", 8);
    const body = at + 512;
    if (!Number.isSafeInteger(size) || body + size > tar.length) throw new Error("the archive is truncated");
    const data = tar.subarray(body, body + size);
    const type = String.fromCharCode(header[156]);
    const prefix = text(header.subarray(257, 263)) === "ustar" ? text(header.subarray(345, 500)) : "";
    const name = long ?? (prefix ? `${prefix}/${text(header.subarray(0, 100))}` : text(header.subarray(0, 100)));
    long = undefined;
    if (type === "L") long = text(data);
    else if (type === "x") long = paxPath(data.toString("utf8"));
    else if ((type === "0" || type === "\0") && name.replace(/^\.\//, "") === entry) return Buffer.from(data);
    at = body + Math.ceil(size / 512) * 512;
  }
  throw new Error("the archive has no such entry");
}

function paxPath(records: string): string | undefined {
  for (const line of records.split("\n")) {
    const match = /^\d+ path=(.*)$/.exec(line);
    if (match) return match[1];
  }
  return undefined;
}

function text(field: Buffer): string {
  const end = field.indexOf(0);
  return field.subarray(0, end === -1 ? field.length : end).toString("utf8");
}

function unzip(zip: Buffer, entry: string, limit: number): Buffer {
  const end = zip.lastIndexOf(Buffer.from([0x50, 0x4b, 0x05, 0x06]));
  if (end === -1 || end + 22 > zip.length) throw new Error("the archive has no central directory");
  const count = zip.readUInt16LE(end + 10);
  let at = zip.readUInt32LE(end + 16);
  for (let i = 0; i < count; i++) {
    need(zip, at, 46);
    if (zip.readUInt32LE(at) !== 0x02014b50) throw new Error("the central directory is damaged");
    const method = zip.readUInt16LE(at + 10);
    const packed = zip.readUInt32LE(at + 20);
    const size = zip.readUInt32LE(at + 24);
    const nameLength = zip.readUInt16LE(at + 28);
    const local = zip.readUInt32LE(at + 42);
    need(zip, at + 46, nameLength);
    const name = zip.toString("utf8", at + 46, at + 46 + nameLength);
    at += 46 + nameLength + zip.readUInt16LE(at + 30) + zip.readUInt16LE(at + 32);
    if (name !== entry) continue;
    if (size > limit) throw new Error("the entry is too large");
    need(zip, local, 30);
    if (zip.readUInt32LE(local) !== 0x04034b50) throw new Error("the archive is damaged");
    const start = local + 30 + zip.readUInt16LE(local + 26) + zip.readUInt16LE(local + 28);
    need(zip, start, packed);
    const data = zip.subarray(start, start + packed);
    const out = method === 0 ? Buffer.from(data) : method === 8 ? inflateRawSync(data, { maxOutputLength: limit }) : null;
    if (!out) throw new Error(`the entry uses compression method ${method}`);
    if (out.length !== size) throw new Error("the entry is truncated");
    return out;
  }
  throw new Error("the archive has no such entry");
}

function need(buf: Buffer, at: number, length: number) {
  if (at + length > buf.length) throw new Error("the archive is truncated");
}
