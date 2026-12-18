import { fileURLToPath } from "node:url"

const launcher = fileURLToPath(new URL(process.platform === "win32" ? "bin/memo.exe" : "bin/memo", import.meta.url))

export default {
  id: "agent-memos",
  async setup(ctx) {
    await ctx.mcp.transform((editor) => {
      if (!editor.get("memo")) editor.set("memo", { type: "local", command: [launcher, "mcp"] })
    })
  },
}
