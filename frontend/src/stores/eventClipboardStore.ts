/**
 * @file eventClipboardStore.ts
 * @description The event the person copied in the calendar (Ctrl/Cmd+C or "Copy" in the event's menu), held in memory until the page is closed: Paste reads it. It holds the instance as it was copied, not the system clipboard, so copying text elsewhere never loses it and an event never lands as text.
 * Used by: the calendar page's Copy and Paste (features/calendar/paste.ts).
 */
import { create } from 'zustand';
import type { Instance } from '@/api/davTypes';

interface EventClipboard {
  copied: Instance | null;
  copy: (instance: Instance | null) => void;
}

export const useEventClipboard = create<EventClipboard>()((set) => ({
  copied: null,
  copy: (copied) => set({ copied }),
}));
