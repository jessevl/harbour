/**
 * @file sourcesStore.ts
 * @description Keeps the buoy's errors true to GET /api/sources/status: the connectors and mail accounts that failed or need a sign-in, in the server's words. It loads at start, reads again once the realtime subscription is held (a change while it was connecting is not sent), follows the realtime topics `sources` and `connectors`, and asks again once a minute in case a window of realtime was missed. Connector actions call `refreshSources` so the buoy clears as soon as a Reconnect worked.
 * Used by: useSyncEngine (the shell) and the connectors store.
 */
import { getSources, subscribeConnectors, subscribeSources } from '@/api/connectorsApi';
import { sourcesToErrors } from '@/lib/connectors';
import { useSyncStore } from './syncStore';

let loading = false;
let again = false;

/** Reads the source list and puts the failing ones on the sync store. A kid without sources simply has none. */
export async function refreshSources(): Promise<void> {
  if (loading) {
    // A change arrived while the list was being read: read once more when it finishes.
    again = true;
    return;
  }
  loading = true;
  try {
    useSyncStore.getState().setErrors(sourcesToErrors(await getSources()));
  } catch {
    // Keep what the buoy shows: a failed read is not a failing source.
  } finally {
    loading = false;
    if (again) {
      again = false;
      void refreshSources();
    }
  }
}

/** Follows the sources until the returned function runs. */
export function followSources(): () => void {
  void refreshSources();
  let timer: ReturnType<typeof setTimeout> | null = null;
  const soon = () => {
    if (timer) clearTimeout(timer);
    timer = setTimeout(() => void refreshSources(), 250);
  };
  const stopSources = subscribeSources(soon, soon);
  const stopConnectors = subscribeConnectors(soon);
  const interval = setInterval(() => void refreshSources(), 60_000);
  return () => {
    stopSources();
    stopConnectors();
    clearInterval(interval);
    if (timer) clearTimeout(timer);
  };
}
