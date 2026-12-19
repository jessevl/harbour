/**
 * @file uiStore.ts
 * @description Shell UI state kept on this device: whether the pane is collapsed, whether the floating pane is showing, the phone drawer.
 *
 * Only what Harbour's shell needs. The storage key is `harbour-ui`; only the collapsed pane is persisted.
 * Used by: the rail, the panes, usePane, the app shell.
 */
import { create } from 'zustand';
import { devtools, persist } from 'zustand/middleware';

interface UIState {
  /** The pane next to the rail is hidden (the pane shortcut toggles it). */
  paneCollapsed: boolean;
  /** The floating pane (compact windows, or a collapsed pane on a wide one) is showing. It starts closed. */
  compactPaneOpen: boolean;
  /** The floating pane was opened by hovering the rail, so leaving it closes it again; the shortcut pins it until the next toggle. */
  compactPaneHover: boolean;
  /** The pane is open as a drawer (phone widths). */
  drawerOpen: boolean;

  togglePane: () => void;
  toggleCompactPane: () => void;
  setCompactPaneOpen: (open: boolean) => void;
  /** Opens the floating pane because the pointer rests on the rail; a no-op when it is already open. */
  openPaneOnHover: () => void;
  /** Closes the floating pane after the pointer left it, when hovering opened it. */
  closePaneOnLeave: () => void;
  setDrawerOpen: (open: boolean) => void;
}

export const useUIStore = create<UIState>()(
  devtools(
    persist(
      (set) => ({
        paneCollapsed: false,
        compactPaneOpen: false,
        compactPaneHover: false,
        drawerOpen: false,
        togglePane: () => set((s) => ({ paneCollapsed: !s.paneCollapsed }), false, 'togglePane'),
        toggleCompactPane: () => set((s) => ({ compactPaneOpen: !s.compactPaneOpen, compactPaneHover: false }), false, 'toggleCompactPane'),
        setCompactPaneOpen: (compactPaneOpen) => set({ compactPaneOpen, compactPaneHover: false }, false, 'setCompactPaneOpen'),
        openPaneOnHover: () => set((s) => (s.compactPaneOpen ? s : { compactPaneOpen: true, compactPaneHover: true }), false, 'openPaneOnHover'),
        closePaneOnLeave: () => set((s) => (s.compactPaneHover ? { compactPaneOpen: false, compactPaneHover: false } : s), false, 'closePaneOnLeave'),
        setDrawerOpen: (drawerOpen) => set({ drawerOpen }, false, 'setDrawerOpen'),
      }),
      { name: 'harbour-ui', version: 1, partialize: (s) => ({ paneCollapsed: s.paneCollapsed }) },
    ),
    { name: 'UIStore' },
  ),
);
