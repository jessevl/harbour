/**
 * @file mailPrefsStore.ts
 * @description What a person chose about reading mail on this device: how tall the list's rows are (Comfortable, three lines, or Compact, two lines) which senders' HTML mail is shown in its own colours in the dark theme (everyone else's is adapted to the dark paper), and whether organisations' logos are shown on their avatars (off means no logo is asked for at all). Kept in the device's local storage, one concern per store. The row's quick actions are the person's, on every device (stores/myQuickActions).
 * Used by: the thread rows, the sender avatar, Settings › Appearance and Settings › Mail list, and the message body.
 */
import { create } from 'zustand';
import { persist } from 'zustand/middleware';

export type ListDensity = 'comfortable' | 'compact';

/** How many senders the device remembers as "show in original colours"; the oldest go first. */
const MAX_ORIGINAL = 200;

interface MailPrefs {
  listDensity: ListDensity;
  /** Lower-case sender addresses whose mail is shown in its own colours in the dark theme. */
  originalColours: string[];
  /** Show organisations' logos on their avatars (on by default). */
  senderLogos: boolean;
  setListDensity: (density: ListDensity) => void;
  setOriginalColours: (address: string, on: boolean) => void;
  setSenderLogos: (on: boolean) => void;
}

export const useMailPrefs = create<MailPrefs>()(
  persist(
    (set) => ({
      listDensity: 'comfortable',
      originalColours: [],
      senderLogos: true,
      setListDensity: (listDensity) => set({ listDensity }),
      setSenderLogos: (senderLogos) => set({ senderLogos }),
      setOriginalColours: (address, on) =>
        set((s) => {
          const key = address.trim().toLowerCase();
          if (key === '') return s;
          const rest = s.originalColours.filter((a) => a !== key);
          return { originalColours: on ? [...rest, key].slice(-MAX_ORIGINAL) : rest };
        }),
    }),
    { name: 'harbour-mail-prefs', version: 1, partialize: (s) => ({ listDensity: s.listDensity, originalColours: s.originalColours, senderLogos: s.senderLogos }) },
  ),
);
