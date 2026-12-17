import type { PluginNotificationSendInput, PluginSettings } from "@getpaseo/plugin/server";
import type { DownloadState, downloadSettings } from "../shared/download";
import { SETTINGS_SCREEN } from "../shared/download";
import { binaryPath, downloads, type Host, isCopy, type Memo, type Pin, RELEASES, supported } from "./memo";
import { type Fetch, install, LIMITS, type Limits } from "./release";

type Settings = Pick<PluginSettings<(typeof downloadSettings)["schema"]>, "read" | "subscribe">;

export interface Deps {
  pin: Pin;
  host: Host;
  settings: Settings;
  notify(input: PluginNotificationSendInput): Promise<unknown>;
  fetch: Fetch;
  limits?: Limits;
}

export function notDownloaded(version: string): PluginNotificationSendInput {
  return {
    title: "An agent started without memo",
    body: `memo ${version} is not downloaded and the automatic download is off, so an agent started without the memo MCP server. Switch on the download in the settings of the memo plugin. An agent gets memo only when it starts, so that agent has none until it starts again.`,
    key: "download-off",
    data: { screen: SETTINGS_SCREEN },
  };
}

export function notReady(version: string, failed: boolean): PluginNotificationSendInput {
  return {
    title: "An agent started without memo",
    body: `${failed ? `The download of memo ${version} failed` : `memo ${version} was still downloading`}, so an agent started without the memo MCP server. An agent gets memo only when it starts, so that agent has none until it starts again. The settings of the memo plugin show the download.`,
    key: "download-not-ready",
    data: { screen: SETTINGS_SCREEN },
  };
}

export function download({ pin, host, settings, notify, fetch, limits = LIMITS }: Deps) {
  let error: string | null = null;
  let notified = false;
  let warned = false;
  let running: { done: Promise<boolean>; abort: AbortController } | null = null;
  let queue: Promise<unknown> = Promise.resolve();
  const serial = <T>(work: () => Promise<T>): Promise<T> => {
    const next = queue.then(work);
    queue = next.catch(() => {});
    return next;
  };

  const automatic = async () => {
    const state = await settings.read();
    return state.status === "ready" && state.values.automatic;
  };

  // A running download stops when the switch goes off, seen by the
  // subscription or by the next RPC, whichever comes first.
  let was = automatic().catch(() => false);
  const sync = (now: boolean) =>
    serial(async () => {
      const before = await was;
      was = Promise.resolve(now);
      if (before && !now && running) {
        running.abort.abort();
        await running.done;
        error = null;
      }
    });
  const unsubscribe = settings.subscribe((state) => sync(state.status === "ready" && state.values.automatic));

  const fetchOnce = (): Promise<boolean> => {
    if (running) return running.done;
    const abort = new AbortController();
    const done = (async () => {
      if (!(await automatic().catch(() => false))) return false;
      error = null;
      try {
        if (!(await isCopy(binaryPath(pin, host)))) await install(pin, host, fetch, limits, abort.signal);
        return true;
      } catch (err) {
        error = err instanceof Error ? err.message : String(err);
        console.error(`memo plugin: downloading memo ${pin.version} failed: ${error}`);
        return false;
      }
    })().finally(() => {
      running = null;
    });
    running = { done, abort };
    return done;
  };

  const state = async (): Promise<DownloadState> => {
    if (pin.version === "") return { kind: "none", reason: "unpinned" };
    if (!supported(host)) return { kind: "none", reason: "unsupported", platform: host.platform, arch: host.arch };
    let binary: string | null = null;
    let problem: string | null = null;
    try {
      binary = binaryPath(pin, host);
    } catch (err) {
      problem = err instanceof Error ? err.message : String(err);
    }
    return {
      kind: "pinned",
      version: pin.version,
      source: `${RELEASES}/v${pin.version}/`,
      binary,
      installed: binary !== null && (await isCopy(binary)),
      downloading: running !== null,
      error: error ?? problem,
    };
  };

  const memo: Memo = {
    automatic: () => automatic().catch(() => false),
    missing() {
      if (notified) return;
      notified = true;
      notify(notDownloaded(pin.version)).catch((err) => console.error(`memo plugin: notifying failed: ${err}`));
    },
    fetch: fetchOnce,
    unready(failed) {
      if (warned) return;
      warned = true;
      notify(notReady(pin.version, failed)).catch((err) => console.error(`memo plugin: notifying failed: ${err}`));
    },
  };

  return {
    memo,
    fetched: () => running?.done ?? Promise.resolve(false),
    async state(): Promise<DownloadState> {
      await sync(await automatic());
      return state();
    },
    async install(): Promise<DownloadState> {
      const now = await automatic();
      await sync(now);
      if (!downloads(pin, host)) return state();
      if (!now) throw new Error("The automatic download is off.");
      void fetchOnce();
      return state();
    },
    dispose() {
      running?.abort.abort();
      unsubscribe();
    },
  };
}
