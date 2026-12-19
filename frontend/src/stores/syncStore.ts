/**
 * @file syncStore.ts
 * @description The state of syncing, as the sync dot reads it: whether the browser is online, whether a sync runs, how many writes wait in the queue, the errors that need a look (a source that is not reachable) and the last quiet note (a change the server did not take). The sync engine (src/sync/engine) writes here; `computeSyncDisplayState` and `dotStateOf` are as they were.
 *
 * Used by: the rail, the phone's tools pill and the status line.
 */
import { create } from 'zustand';
import { devtools } from 'zustand/middleware';

/** A source that failed. `message` is the server's own words for the dot ("Outlook needs you to sign in again"; empty falls back to "<source> not reachable"), `action` says what the person can do and `kind` where. */
export interface SyncError {
  /** The source's id, so the page that fixes it can open it. */
  id?: string;
  source: string;
  message: string;
  action?: 'reconnect' | 'open' | null;
  kind?: 'connector' | 'mail';
}

interface SyncState {
  isOnline: boolean;
  /** True while the browser has a network but Harbour's own server does not answer. */
  backendDown: boolean;
  isSyncing: boolean;
  pendingCount: number;
  errors: SyncError[];
  /** The last change the server did not take, in words; null when there is none. Shown quietly, never as a modal. */
  lastNote: string | null;

  setOnline: (online: boolean) => void;
  setBackendDown: (down: boolean) => void;
  setSyncing: (syncing: boolean) => void;
  setPending: (count: number) => void;
  setLastNote: (note: string | null) => void;
  /** The sources that need a look, as GET /api/sources/status says. */
  setErrors: (errors: SyncError[]) => void;
}

export const useSyncStore = create<SyncState>()(
  devtools(
    (set) => ({
      isOnline: typeof navigator === 'undefined' ? true : navigator.onLine,
      backendDown: false,
      isSyncing: false,
      pendingCount: 0,
      errors: [],
      lastNote: null,
      setSyncing: (isSyncing) => set({ isSyncing }, false, 'setSyncing'),
      setPending: (pendingCount) => set({ pendingCount }, false, 'setPending'),
      setLastNote: (lastNote) => set({ lastNote }, false, 'setLastNote'),
      setErrors: (errors) => set({ errors }, false, 'setErrors'),
      setOnline: (isOnline) => set({ isOnline }, false, 'setOnline'),
      setBackendDown: (backendDown) => set({ backendDown }, false, 'setBackendDown'),
    }),
    { name: 'SyncStore' },
  ),
);

/** What the status line shows. */
export type SyncDisplayState = 'synced' | 'syncing' | 'pending' | 'offline' | 'unreachable' | 'error';

export function computeSyncDisplayState(state: Pick<SyncState, 'isOnline' | 'errors' | 'isSyncing' | 'pendingCount'> & { backendDown?: boolean }): SyncDisplayState {
  if (!state.isOnline) return 'offline';
  if (state.backendDown) return 'unreachable';
  if (state.errors.length > 0) return 'error';
  if (state.isSyncing) return 'syncing';
  if (state.pendingCount > 0) return 'pending';
  return 'synced';
}

/** The dot's state: a dropped network is an empty ring, waiting changes are amber, and a server that does not answer is as loud as a failing source. */
export function dotStateOf(display: SyncDisplayState): 'synced' | 'syncing' | 'waiting' | 'offline' | 'error' {
  switch (display) {
    case 'pending':
      return 'waiting';
    case 'unreachable':
      return 'error';
    default:
      return display;
  }
}

/** The words for a server that does not answer. */
export const UNREACHABLE_LABEL = 'Harbour is not reachable';

/** The words for the dot's label and the status line. */
export function syncLabel(display: SyncDisplayState, pendingCount: number, errors: readonly SyncError[]): string {
  switch (display) {
    case 'offline':
      return 'Offline · changes are kept';
    case 'unreachable':
      return UNREACHABLE_LABEL;
    case 'error':
      return errors[0] ? errors[0].message || `${errors[0].source} not reachable` : 'A source needs a look';
    case 'syncing':
      return 'Syncing';
    case 'pending':
      return pendingCount === 1 ? '1 change waiting to sync' : `${pendingCount} changes waiting to sync`;
    case 'synced':
      return 'Everything is saved';
  }
}

/** Follows the browser going offline and online. Returns the unsubscribe function. */
export function trackConnectivity(): () => void {
  const set = useSyncStore.getState().setOnline;
  const onOnline = () => set(true);
  const onOffline = () => set(false);
  window.addEventListener('online', onOnline);
  window.addEventListener('offline', onOffline);
  set(navigator.onLine);
  return () => {
    window.removeEventListener('online', onOnline);
    window.removeEventListener('offline', onOffline);
  };
}
