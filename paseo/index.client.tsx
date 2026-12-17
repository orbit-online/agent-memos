import type { PluginClientContext } from "@getpaseo/plugin/client";
import { DownloadSettings } from "./client/settings";
import { SETTINGS_SCREEN } from "./shared/download";

export default function contribute(client: PluginClientContext) {
  const removeScreen = client.addSettingsScreen({
    id: SETTINGS_SCREEN,
    title: "Download",
    icon: "Download",
    Component: DownloadSettings,
  });
  const removeOpen = client.onNotificationOpen(({ openSettings }) => openSettings(SETTINGS_SCREEN));
  return () => {
    removeOpen();
    removeScreen();
  };
}
