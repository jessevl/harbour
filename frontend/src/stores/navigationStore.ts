/**
 * @file navigationStore.ts
 * @description Whether the side panel is open. Remembered on this device.
 *
 * The side panel has no tabs: a page fills it through the stage store (PanelContent). The storage key is `harbour-navigation`; an older `sidePanelTab` in it is ignored.
 * Used by: the side panel, the docked bar and the phone's tools pill.
 */
import { create } from 'zustand';
import { devtools, persist } from 'zustand/middleware';

interface NavigationState {
  sidePanelOpen: boolean;

  setSidePanelOpen: (open: boolean) => void;
  toggleSidePanel: () => void;
}

export const useNavigationStore = create<NavigationState>()(
  devtools(
    persist(
      (set) => ({
        sidePanelOpen: false,
        setSidePanelOpen: (sidePanelOpen) => set({ sidePanelOpen }, false, 'setSidePanelOpen'),
        toggleSidePanel: () => set((s) => ({ sidePanelOpen: !s.sidePanelOpen }), false, 'toggleSidePanel'),
      }),
      { name: 'harbour-navigation', version: 1, partialize: ({ sidePanelOpen }) => ({ sidePanelOpen }) },
    ),
    { name: 'NavigationStore' },
  ),
);
