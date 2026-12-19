/**
 * @file mailPaneStore.ts
 * @description What the mail sidebar remembers, per person on this device (localStorage, keyed by the person's id; it is not shared across a person's devices): the folded sections, the account that is open (one at a time), the folders that are open, the pinned folders in the order pinned, and the accounts hidden from the sidebar. Hiding only tidies the sidebar; the combined boxes keep the mail.
 * Used by: the mail sidebar (features/mail/MailAccountTree, PinnedFolders, paneMenus) and the section pane's folding headings.
 */
import { create } from 'zustand';
import { devtools } from 'zustand/middleware';

export type PaneSection = 'pinned' | 'all' | 'accounts';

interface PaneData {
  folded: Partial<Record<PaneSection, true>>;
  /** The account whose folders show under it; empty when none is open. */
  open: string;
  openFolders: Record<string, true>;
  pins: string[];
  hidden: string[];
}

interface PaneState extends PaneData {
  /** The person whose choices these are; empty until the app knows who is signed in. */
  person: string;
  /** Reads this person's choices (the defaults for someone new). */
  load: (person: string) => void;
  toggleSection: (section: PaneSection) => void;
  /** Opens an account (closing the one that was open), or closes it when it is open already. */
  toggleAccount: (account: string) => void;
  /** Opens an account and, with it, the parents on the path to the current folder. */
  reveal: (account: string, parents: readonly string[]) => void;
  setFolderOpen: (folder: string, open: boolean) => void;
  pin: (folder: string) => void;
  unpin: (folder: string) => void;
  hide: (account: string) => void;
  show: (account: string) => void;
}

const EMPTY: PaneData = { folded: {}, open: '', openFolders: {}, pins: [], hidden: [] };

/** The localStorage key of a person's sidebar. */
export function paneKey(person: string): string {
  return `harbour-mail-pane:${person}`;
}

function strings(value: unknown): string[] {
  return Array.isArray(value) ? value.filter((v): v is string => typeof v === 'string') : [];
}

function trueMap(value: unknown): Record<string, true> {
  const out: Record<string, true> = {};
  if (typeof value === 'object' && value !== null) for (const [k, v] of Object.entries(value)) if (v === true) out[k] = true;
  return out;
}

function read(person: string): PaneData {
  try {
    const raw = person ? window.localStorage.getItem(paneKey(person)) : null;
    if (!raw) return EMPTY;
    const parsed: unknown = JSON.parse(raw);
    if (typeof parsed !== 'object' || parsed === null) return EMPTY;
    const o = parsed as Record<string, unknown>; // our own JSON, each field checked below
    const folded = trueMap(o.folded);
    return {
      folded: { ...(folded.pinned ? { pinned: true as const } : {}), ...(folded.all ? { all: true as const } : {}), ...(folded.accounts ? { accounts: true as const } : {}) },
      open: typeof o.open === 'string' ? o.open : '',
      openFolders: trueMap(o.openFolders),
      pins: strings(o.pins),
      hidden: strings(o.hidden),
    };
  } catch {
    return EMPTY; // blocked storage or an unreadable entry: start fresh
  }
}

function write(state: PaneState): void {
  if (!state.person) return;
  const { folded, open, openFolders, pins, hidden } = state;
  try {
    window.localStorage.setItem(paneKey(state.person), JSON.stringify({ folded, open, openFolders, pins, hidden }));
  } catch {
    // Blocked storage: the choices last until the page closes.
  }
}

export const useMailPaneStore = create<PaneState>()(
  devtools(
    (set, get) => {
      const change = (patch: Partial<PaneData>, name: string) => {
        set(patch, false, name);
        write(get());
      };
      return {
        ...EMPTY,
        person: '',

        load: (person) => {
          if (get().person === person) return;
          set({ ...read(person), person }, false, 'load');
        },
        toggleSection: (section) => {
          const folded = { ...get().folded };
          if (folded[section]) delete folded[section];
          else folded[section] = true;
          change({ folded }, 'toggleSection');
        },
        toggleAccount: (account) => change({ open: get().open === account ? '' : account }, 'toggleAccount'),
        reveal: (account, parents) => {
          const openFolders = { ...get().openFolders };
          for (const id of parents) openFolders[id] = true;
          change({ open: account, openFolders }, 'reveal');
        },
        setFolderOpen: (folder, open) => {
          const openFolders = { ...get().openFolders };
          if (open) openFolders[folder] = true;
          else delete openFolders[folder];
          change({ openFolders }, 'setFolderOpen');
        },
        pin: (folder) => {
          if (!get().pins.includes(folder)) change({ pins: [...get().pins, folder] }, 'pin');
        },
        unpin: (folder) => change({ pins: get().pins.filter((p) => p !== folder) }, 'unpin'),
        hide: (account) => {
          const s = get();
          if (!s.hidden.includes(account)) change({ hidden: [...s.hidden, account], open: s.open === account ? '' : s.open }, 'hide');
        },
        show: (account) => change({ hidden: get().hidden.filter((h) => h !== account) }, 'show'),
      };
    },
    { name: 'MailPaneStore' },
  ),
);
