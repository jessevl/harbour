/**
 * @file suiteStore.ts
 * @description Whether Yard manages this Harbour and where it is: `info` (managed, Yard's address; public, so the sign-in page has it before anyone is signed in). The last answer is kept in localStorage so a managed server's sign-in page does not flash the password form first.
 * Used by: the sign-in page, the callback page, the account menu, Settings (Account, People).
 */
import { useEffect } from 'react';
import { create } from 'zustand';
import { fetchSuiteInfo, STANDALONE, type SuiteInfo } from '@/api/suiteApi';

const INFO_KEY = 'harbour-suite-info';

function cachedInfo(): SuiteInfo {
  try {
    const raw = localStorage.getItem(INFO_KEY);
    const parsed: unknown = raw ? JSON.parse(raw) : null;
    if (typeof parsed === 'object' && parsed !== null && 'managed' in parsed && parsed.managed === true && 'yardUrl' in parsed && typeof parsed.yardUrl === 'string') {
      return { managed: true, yardUrl: parsed.yardUrl, clientId: 'clientId' in parsed && typeof parsed.clientId === 'string' ? parsed.clientId : 'harbour', public: 'public' in parsed && parsed.public === true };
    }
  } catch {
    // storage unavailable or not JSON: standalone until the server answers
  }
  return STANDALONE;
}

function rememberInfo(info: SuiteInfo): void {
  try {
    localStorage.setItem(INFO_KEY, JSON.stringify(info));
  } catch {
    // private mode: the next visit asks again
  }
}

interface SuiteState {
  info: SuiteInfo;
  /** True once the info answer (or its failure) is in. */
  infoLoaded: boolean;
  loadInfo: () => Promise<void>;
}

let infoRequest: Promise<void> | null = null;

export const useSuiteStore = create<SuiteState>()((set) => ({
  info: cachedInfo(),
  infoLoaded: false,
  loadInfo: () => {
    infoRequest ??= fetchSuiteInfo()
      .then((info) => {
        rememberInfo(info);
        set({ info, infoLoaded: true });
      })
      .catch(() => set({ infoLoaded: true }));
    return infoRequest;
  },
}));

/** The managed state, fetched on first use. */
export function useSuiteInfo(): SuiteInfo & { loaded: boolean } {
  const info = useSuiteStore((s) => s.info);
  const loaded = useSuiteStore((s) => s.infoLoaded);
  useEffect(() => {
    void useSuiteStore.getState().loadInfo();
  }, []);
  return { ...info, loaded };
}
