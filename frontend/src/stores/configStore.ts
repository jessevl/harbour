/**
 * @file configStore.ts
 * @description The server's public settings (/api/config): version, server name, whether the first run is still to do, and whether this is the fake household. Cached under `harbour-config` so the sign-in screen shows the server's name offline, and kept in the device's answers so a reload with a session opens the app before the server has answered.
 *
 * Used by: the session (auth store), the sign-in screen's status chip and the setup screen.
 */
import { create } from 'zustand';
import { devtools, persist } from 'zustand/middleware';
import { getConfig, type AppConfig } from '@/api';
import { isNetworkError } from '@frameer/lib/errors';

/** The key of the config in the device's answers. */
export const CONFIG_ANSWER = 'config';
const answers = () => import('@/sync/answerCache');

interface ConfigState {
  config: AppConfig;
  /** True until the first fetch has finished (the cached config is shown meanwhile). */
  isLoading: boolean;
  error: string | null;
  /** Fetches the config; resolves with it, or null when the server could not be asked (the cached config stays). */
  fetchConfig: () => Promise<AppConfig | null>;
  /** Takes the device's last config until the server answers; true when there was one. */
  hydrate: () => Promise<boolean>;
}

/** Until the server has answered nothing is assumed: no setup, not fake. */
const initialConfig: AppConfig = { version: '', serverName: '', needsSetup: false, fake: false, davUrl: '', publicUrl: '', contact: '' };

const CONFIG_STORAGE_KEY = 'harbour-config';

export const useConfigStore = create<ConfigState>()(
  devtools(
    persist(
      (set, get) => ({
        config: initialConfig,
        isLoading: true,
        error: null,

        hydrate: async () => {
          try {
            const kept = await (await answers()).getAnswer<AppConfig>(CONFIG_ANSWER);
            if (!kept) return false;
            if (get().isLoading) set({ config: { ...kept.body, needsSetup: false } }, false, 'hydrate');
            return true;
          } catch {
            return false;
          }
        },

        fetchConfig: async () => {
          try {
            const config = await getConfig();
            set({ config, isLoading: false, error: null }, false, 'fetchConfig/success');
            // needsSetup is never answered from a cache.
            void answers().then((cache) => cache.putAnswer(CONFIG_ANSWER, { ...config, needsSetup: false })).catch(() => undefined);
            return config;
          } catch (error) {
            if (isNetworkError(error)) {
              set({ isLoading: false, error: 'offline' }, false, 'fetchConfig/offline'); // keep the cached config
              return null;
            }
            set({ error: error instanceof Error ? error.message : 'Unknown error', isLoading: false }, false, 'fetchConfig/error');
            return null;
          }
        },
      }),
      // Only the parts that name the server are kept: needsSetup must never be answered from a cache.
      {
        name: CONFIG_STORAGE_KEY,
        partialize: (state) => ({ config: { ...state.config, needsSetup: false } }),
      },
    ),
    { name: 'ConfigStore' },
  ),
);
