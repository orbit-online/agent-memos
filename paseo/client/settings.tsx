import { type PluginSurfaceProps, useRpc, useSettings } from "@getpaseo/plugin/client";
import { SettingsAction, SettingsCard, SettingsRow, SettingsSection, SettingsSwitch } from "@getpaseo/plugin/client/ui";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useMemo } from "react";
import { Text, View } from "react-native";
import { type DownloadState, downloadSettings, installRpc, stateRpc } from "../shared/download";

const STATE = ["download-state"];

export function DownloadSettings({ theme }: PluginSurfaceProps) {
  const styles = useMemo(
    () => ({
      body: { gap: 8, padding: 12 },
      text: { color: theme.colors.foreground },
      muted: { color: theme.colors.foregroundMuted },
      danger: { color: theme.colors.statusDanger },
    }),
    [theme],
  );
  const settings = useSettings(downloadSettings);
  const getState = useRpc(stateRpc);
  const runInstall = useRpc(installRpc);
  const queries = useQueryClient();
  const revision = settings.status === "ready" || settings.status === "invalid" ? settings.revision : null;
  const state = useQuery({
    queryKey: [...STATE, revision],
    queryFn: () => getState({}),
    refetchInterval: (query) => (query.state.data?.kind === "pinned" && query.state.data.downloading ? 1000 : false),
  });
  const install = useMutation({
    mutationFn: () => runInstall({}),
    onSettled: () => queries.invalidateQueries({ queryKey: STATE }),
  });

  if (settings.status === "error" || settings.status === "invalid") {
    return <Text style={styles.danger}>{`The settings could not be read: ${settings.error}`}</Text>;
  }
  if (state.isError) return <Text style={styles.danger}>{`The state of memo could not be read: ${message(state.error)}`}</Text>;
  if (settings.status === "loading" || !state.data) return <Text style={styles.muted}>Loading…</Text>;

  const current: DownloadState = state.data;
  if (current.kind === "none") {
    return (
      <SettingsSection title="Download of memo">
        <SettingsCard>
          <View style={styles.body}>
            <Text style={styles.text}>
              {current.reason === "unsupported"
                ? `There is no release of memo for ${current.platform} on ${current.arch}, so the plugin downloads nothing and gives agents no memo.`
                : "This copy of the plugin pins no release of memo, so it downloads nothing and gives agents no memo."}
            </Text>
          </View>
        </SettingsCard>
      </SettingsSection>
    );
  }

  const automatic = settings.values.automatic;
  const toggle = async (value: boolean) => {
    install.reset();
    if (!(await settings.save({ ...settings.values, automatic: value }, settings.revision))) return;
    if (value) install.mutate();
  };
  const downloading = install.isPending || current.downloading;

  let status = <Text style={styles.text}>{`memo ${current.version} is not downloaded.`}</Text>;
  if (downloading) status = <Text style={styles.text}>{`Downloading memo ${current.version}…`}</Text>;
  else if (install.isError) status = <Text style={styles.danger}>{message(install.error)}</Text>;
  else if (current.error) status = <Text style={styles.danger}>{current.error}</Text>;
  else if (current.installed) status = <Text style={styles.text}>{`memo ${current.version} is downloaded.`}</Text>;

  return (
    <SettingsSection title="Download of memo">
      <SettingsCard>
        <View style={styles.body}>
          <Text style={styles.text}>
            {`The plugin can download memo ${current.version} from the GitHub release of orbit-online/agent-memos, check the archive against the SHA-256 that the plugin pins, and give it to agents as the MCP server memo.`}
          </Text>
          <Text style={styles.muted}>{`Source: ${current.source}`}</Text>
          {current.binary ? <Text style={styles.muted}>{`The plugin keeps the binary at ${current.binary}.`}</Text> : null}
        </View>
        <SettingsSwitch
          label="Download memo automatically"
          hint="While it is on, the plugin downloads the release of memo that it pins whenever that release is missing, also after an update of the plugin. Agents get the copy that the plugin downloaded for the pinned release whenever it is there, with the switch on or off. Switching off deletes nothing."
          value={automatic}
          disabled={settings.saving || downloading}
          onValueChange={toggle}
          error={settings.saveError ?? undefined}
        />
        <SettingsRow label="Status">{status}</SettingsRow>
        {automatic && !downloading && (!current.installed || current.error || install.isError) ? (
          <SettingsAction
            label={`Download memo ${current.version}`}
            actionLabel="Download"
            onPress={() => install.mutate()}
          />
        ) : null}
      </SettingsCard>
    </SettingsSection>
  );
}

function message(error: unknown): string {
  return error instanceof Error ? error.message : String(error);
}
