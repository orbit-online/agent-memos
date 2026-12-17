// Usage: node mcpb/start.js DIR VERSION. Starts the entry point of the bundle
// unpacked in DIR the way the MCP TypeScript SDK starts a stdio server
// (cross-spawn, which NODE_PATH has to provide), checks that memo prints
// VERSION and answers initialize, and prints the start times. On Windows it
// also checks that the binary WANT names runs.
const crossSpawn = require("cross-spawn");
const cp = require("node:child_process");
const path = require("node:path");
const [dir, version] = process.argv.slice(2);
const config = require(path.join(dir, "manifest.json")).server.mcp_config;
const { command, args } = { ...config, ...config.platform_overrides?.[process.platform] };
const resolved = command.replace(/\$\{__dirname\}/g, dir);
const fail = (msg) => { console.error(`FAIL: ${msg}`); process.exit(1); };

const times = [];
for (let i = 0; i < 6; i++) {
  const t = process.hrtime.bigint();
  const r = crossSpawn.sync(resolved, ["--version"], { encoding: "utf8", windowsHide: true });
  times.push(Number(process.hrtime.bigint() - t) / 1e6);
  if (r.error) fail(`${resolved}: ${r.error}`);
  if (r.status !== 0 || r.stdout.trim() !== version) fail(`--version exited ${r.status} with ${r.stdout}${r.stderr}`);
}
const later = times.slice(1).sort((a, b) => a - b);
console.log(`memo ${version} through ${path.relative(dir, resolved)} from node ${process.arch}: first start ${times[0].toFixed(0)} ms, median of the next five ${later[2].toFixed(0)} ms`);

const want = process.env.WANT;
const child = crossSpawn(resolved, args, { stdio: ["pipe", "pipe", "inherit"], windowsHide: true });
child.on("error", (e) => fail(String(e)));
child.stdin.write(JSON.stringify({ jsonrpc: "2.0", id: 1, method: "initialize", params: { protocolVersion: "2025-06-18", capabilities: {}, clientInfo: { name: "start", version: "0" } } }) + "\n");
let buf = "";
child.stdout.on("data", (d) => {
  buf += d;
  if (!buf.includes("\n")) return;
  child.stdout.removeAllListeners("data");
  const reply = JSON.parse(buf.split("\n")[0]);
  if (reply.id !== 1 || reply.result?.serverInfo?.name !== "memo") fail(`initialize answered ${buf}`);
  console.log(`initialize answered by ${reply.result.serverInfo.name} ${reply.result.serverInfo.version}`);
  if (want) {
    const tasks = cp.execFileSync("tasklist", ["/NH"], { encoding: "utf8" });
    const running = ["memo.windows-x86_64.exe", "memo.windows-aarch64.exe"].filter((n) => tasks.includes(n));
    if (running.join() !== want) fail(`running ${running.join(", ") || "no memo"}, want ${want}`);
    console.log(`running ${want}`);
  }
  child.on("close", (code) => {
    if (code !== 0) fail(`memo exited ${code} at the end of its input`);
    console.log("memo ended at the end of its input");
  });
  child.stdin.end();
});
