/**
 * @file useSyncEngine.ts
 * @description Runs the sync engine for as long as the signed-in app is mounted, and keeps the sync store's online flag true to the browser and its backend-down flag true to the server's health.
 * It also fills the device for the phone flows once the household is known and the phone is online (warmDevice: this week to four weeks ahead, the month, today's care), at sign-in and once a day.
 * Used by: the app shell.
 */
import { useEffect } from 'react';
import { useHouseholdStore } from '@/stores/householdStore';
import { followSources } from '@/stores/sourcesStore';
import { useSyncStore } from '@/stores/syncStore';
import { scheduleSync } from './engine/scheduler';
import { whenIdle } from '@/lib/whenIdle';
import { useConnectionStatus } from './useConnectionStatus';

export function useSyncEngine(): void {
  const { state } = useConnectionStatus({ onReconnect: () => scheduleSync(0) });
  useEffect(() => {
    useSyncStore.getState().setOnline(state !== 'offline');
    useSyncStore.getState().setBackendDown(state === 'backend-down');
  }, [state]);
  const household = useHouseholdStore((s) => s.household?.timeZone);
  const online = state !== 'offline';
  useEffect(() => {
    if (!household || !online) return;
    // After the first screen has what it asked for: one request at a time, at idle.
    return whenIdle(() => void import('./warm').then(({ warmDevice }) => warmDevice()).catch(() => undefined), 5000);
  }, [household, online]);
  useEffect(() => followSources(), []);
  useEffect(() => {
    let stop: (() => void) | null = null;
    let cancelled = false;
    // The engine is its own chunk: the shell starts without the queue, the windows and the local database.
    void import('./engine').then(({ startEngine }) => startEngine()).then((stopEngine) => {
      if (cancelled) stopEngine();
      else stop = stopEngine;
    }).catch(() => undefined);
    return () => {
      cancelled = true;
      stop?.();
    };
  }, []);
}
