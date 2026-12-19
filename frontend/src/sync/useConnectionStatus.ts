/**
 * @file useConnectionStatus.ts
 * @description Watches the browser's connection and the backend's health endpoint, and calls back on reconnect. The shell feeds the sync store from it: a dropped network is quiet ("Offline"), a server that does not answer tilts the buoy and shows a banner. A failed API request checks the server at once, and a server that is down is asked again every 5 s.
 *
 * Used by: the app shell (useSyncEngine).
 */
import { useCallback, useEffect, useRef, useState } from 'react';
import { onRequestFailure, pb } from '@/api';

export type ConnectionState = 'online' | 'offline' | 'backend-down';

interface ConnectionStatus {
  state: ConnectionState;
  /** True if the browser reports online. */
  isOnline: boolean;
  /** True if the backend answered its last health check. */
  isBackendAvailable: boolean;
  /** Checks the backend now. */
  checkBackend: () => Promise<boolean>;
}

interface UseConnectionStatusOptions {
  /** How often to poll the backend (ms). */
  pollInterval?: number;
  /** Called when the connection comes back. */
  onReconnect?: () => void;
}

const POLL_MS = 30_000;
/** How often to ask a server that is down whether it is back. */
export const DOWN_POLL_MS = 5_000;
const TIMEOUT_MS = 5_000;

export function useConnectionStatus(options: UseConnectionStatusOptions = {}): ConnectionStatus {
  const { pollInterval = POLL_MS, onReconnect } = options;
  const [isOnline, setIsOnline] = useState(() => (typeof navigator !== 'undefined' ? navigator.onLine : true));
  const [isBackendAvailable, setIsBackendAvailable] = useState(true);
  const wasOfflineRef = useRef(false);
  const onReconnectRef = useRef(onReconnect);
  useEffect(() => {
    onReconnectRef.current = onReconnect;
  }, [onReconnect]);

  const checking = useRef<Promise<boolean> | null>(null);
  const checkBackend = useCallback((): Promise<boolean> => {
    // Several failed requests at once share one health check.
    if (checking.current) return checking.current;
    const run = (async (): Promise<boolean> => {
      try {
        const response = await fetch(`${pb.baseURL}/api/health`, { method: 'GET', cache: 'no-store', signal: AbortSignal.timeout(TIMEOUT_MS) });
        setIsBackendAvailable(response.ok);
        return response.ok;
      } catch {
        setIsBackendAvailable(false);
        return false;
      }
    })().finally(() => {
      checking.current = null;
    });
    checking.current = run;
    return run;
  }, []);

  useEffect(() => {
    const handleOnline = () => {
      setIsOnline(true);
      void checkBackend();
    };
    const handleOffline = () => {
      setIsOnline(false);
      setIsBackendAvailable(false);
    };
    window.addEventListener('online', handleOnline);
    window.addEventListener('offline', handleOffline);
    return () => {
      window.removeEventListener('online', handleOnline);
      window.removeEventListener('offline', handleOffline);
    };
  }, [checkBackend]);

  useEffect(() => {
    if (!isOnline) return;
    const first = setTimeout(() => void checkBackend(), 0);
    return () => clearTimeout(first);
  }, [isOnline, checkBackend]);

  // Every 30 s while the server answers, every 5 s while it is down.
  useEffect(() => {
    if (!isOnline) return;
    const intervalId = setInterval(() => void checkBackend(), isBackendAvailable ? pollInterval : DOWN_POLL_MS);
    return () => clearInterval(intervalId);
  }, [isOnline, isBackendAvailable, pollInterval, checkBackend]);

  // A request that failed at the network level, or got a 502, 503 or 504, checks the server at once.
  useEffect(() => onRequestFailure(() => void checkBackend()), [checkBackend]);

  useEffect(() => {
    const offline = !isOnline || !isBackendAvailable;
    if (wasOfflineRef.current && !offline) onReconnectRef.current?.();
    wasOfflineRef.current = offline;
  }, [isOnline, isBackendAvailable]);

  const state: ConnectionState = !isOnline ? 'offline' : !isBackendAvailable ? 'backend-down' : 'online';
  return { state, isOnline, isBackendAvailable, checkBackend };
}
