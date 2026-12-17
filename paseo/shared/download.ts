import { defineRpc, defineSettings } from "@getpaseo/plugin";
import { z } from "zod";

export const SETTINGS_SCREEN = "download";

export const downloadSettings = defineSettings({
  id: "download",
  scope: "host",
  version: 1,
  schema: z.object({ automatic: z.boolean().default(false) }),
});

export const downloadState = z.union([
  z.object({ kind: z.literal("none"), reason: z.literal("unpinned") }),
  z.object({ kind: z.literal("none"), reason: z.literal("unsupported"), platform: z.string(), arch: z.string() }),
  z.object({
    kind: z.literal("pinned"),
    version: z.string(),
    source: z.string(),
    binary: z.string().nullable(),
    installed: z.boolean(),
    downloading: z.boolean(),
    error: z.string().nullable(),
  }),
]);

export type DownloadState = z.infer<typeof downloadState>;

export const stateRpc = defineRpc({
  name: "download.state",
  input: z.object({}),
  output: downloadState,
});

export const installRpc = defineRpc({
  name: "download.install",
  input: z.object({}),
  output: downloadState,
});
