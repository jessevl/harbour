/**
 * @file settingsStore.ts
 * @description App-wide settings kept on this device: the theme, the density and the widths of the desktop's resizable columns (the section pane, the mail list, the side panel; ui/paneWidths), each unset until the person drags it, so the layout's own default stays in charge.
 *
 * The storage key is `harbour-settings`.
 * Used by: ThemeInitializer, Settings (Appearance), the account menu.
 */
import { create } from 'zustand';
import { devtools, persist } from 'zustand/middleware';

export type Theme = 'system' | 'light' | 'dark';

/** Comfortable is the default spacing; compact tightens rows, toolbars and the pane (see styles/density.css). */
export type Density = 'comfortable' | 'compact';

/** The desktop columns a person can drag wider or narrower. */
export type PaneKey = 'pane' | 'mailList' | 'panel';

interface SettingsState {
  theme: Theme;
  density: Density;
  paneWidths: Partial<Record<PaneKey, number>>;

  setTheme: (theme: Theme) => void;
  setDensity: (density: Density) => void;
  /** null forgets the width (a double-click on the divider), back to the default. */
  setPaneWidth: (key: PaneKey, width: number | null) => void;
}

export const useSettingsStore = create<SettingsState>()(
  devtools(
    persist(
      (set) => ({
        theme: 'system',
        density: 'comfortable',
        paneWidths: {},
        setTheme: (theme) => set({ theme }, false, 'setTheme'),
        setDensity: (density) => set({ density }, false, 'setDensity'),
        setPaneWidth: (key, width) =>
          set((s) => {
            const next = { ...s.paneWidths };
            if (width === null) delete next[key];
            else next[key] = Math.round(width);
            return { paneWidths: next };
          }, false, 'setPaneWidth'),
      }),
      { name: 'harbour-settings', version: 1 },
    ),
    { name: 'SettingsStore' },
  ),
);
