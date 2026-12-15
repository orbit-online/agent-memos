import { describe, expect, it } from "vitest";
import type { PluginHookPayload } from "@getpaseo/plugin/server";
import contribute from "../index.server";
import { addMemoServer } from "../server/memo";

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

describe("agent.open.before", () => {
  it("adds memo mcp as the only change and keeps the servers of the request", async () => {
    const before = open({ mcpServers: { other: { type: "http", url: "https://example.test/mcp" } } });
    const result = await addMemoServer(before);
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
    expect(await addMemoServer(open({ purpose: "history" }))).toBeUndefined();
  });

  it("leaves a launch that has a server named memo alone", async () => {
    const own = { type: "stdio" as const, command: "/x/memo", args: ["mcp"] };
    expect(await addMemoServer(open({ mcpServers: { memo: own } }))).toBeUndefined();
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
