/**
 * @file SyncStatus.tsx
 * @description The sync dot wired to the sync store: the suite's SyncDot after the title, in the desktop bar and the phone header. Faint when everything is saved, breathing while a sync runs, amber while changes wait, an empty ring offline, coral when a source fails or the server does not answer. Its label carries the server's words ("Outlook not reachable", "Outlook needs you to sign in again"). A failing source makes the dot a link to the page that fixes it (Settings › Connected accounts with that connection open, or Mail accounts for a mail account), where Reconnect is. The sync engine (src/sync) and the sources store write the sync store.
 * Used by: the docked bar (StageBar) and the phone header (PhoneChrome).
 */
import { SyncDot } from '@frameer/shell/parts';
import { errorHref } from '@/lib/connectors';
import { computeSyncDisplayState, dotStateOf, syncLabel, useSyncStore } from '@/stores/syncStore';

export function SyncStatus() {
  const isOnline = useSyncStore((s) => s.isOnline);
  const backendDown = useSyncStore((s) => s.backendDown);
  const isSyncing = useSyncStore((s) => s.isSyncing);
  const pendingCount = useSyncStore((s) => s.pendingCount);
  const errors = useSyncStore((s) => s.errors);
  const display = computeSyncDisplayState({ isOnline, backendDown, isSyncing, pendingCount, errors });
  return <SyncDot state={dotStateOf(display)} label={syncLabel(display, pendingCount, errors)} href={display === 'error' ? errorHref(errors[0]) : undefined} />;
}
