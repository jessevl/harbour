/**
 * @file guestChangeStore.ts
 * @description Which changes to an event with guests the guests have not heard of yet, and the one question asked about them ("Send the change to Koos?", as Google Calendar asks). A save never mails an update by itself, since a few small changes would each send an "Updated invitation". Changes made while an event's card or sheet is open are held (`hold`) and gathered; the question comes once, when it closes (`release`). A change made with nothing open (a drag, a resize, the day picker, a paste) is asked about at once. Answering Send queues one update behind the writes (`queueGuestUpdate`); Don't send, or no answer, mails nothing.
 * Used by: sync/dav/operations (noteGuestChange), the event card and sheet (hold, release), the calendar page (GuestChangePrompt).
 */
import { create } from 'zustand';

/** What guests plan around: a change to any of these is worth telling them. Notes, reminders, the car, who it is for and the show-as are the person's own. */
export const GUEST_FIELDS = ['summary', 'location', 'start', 'end', 'rrule', 'conference'] as const;

/** Whether a patch's fields include one the guests plan around. */
export function touchesGuests(to: Record<string, unknown>): boolean {
  return GUEST_FIELDS.some((field) => field in to);
}

export interface Guest {
  email: string;
  name?: string;
}

/** The guests of an event other than its organizer, or none for an event nobody was invited to (no organizer: someone else's, or never sent). */
export function guestsToTell(attendees: readonly Guest[] | undefined, organizer: Guest | undefined): Guest[] {
  if (!organizer || !attendees) return [];
  return attendees.filter((a) => a.email.trim() !== '' && a.email.toLowerCase() !== organizer.email.toLowerCase());
}

/** "Koos", "Koos and Anna", "Koos, Anna and Tim", "Koos, Anna and 2 others": a first name where there is one, else the start of the address. */
export function guestNames(guests: readonly Guest[]): string {
  const names = guests.map((g) => (g.name?.trim() ? g.name.trim().split(/\s+/)[0] : g.email.split('@')[0]) ?? g.email);
  if (names.length <= 1) return names[0] ?? '';
  if (names.length === 2) return `${names[0]} and ${names[1]}`;
  if (names.length === 3) return `${names[0]}, ${names[1]} and ${names[2]}`;
  return `${names[0]}, ${names[1]} and ${names.length - 2} others`;
}

export interface Asking {
  /** The event's object id. */
  id: string;
  title: string;
  emails: string[];
  names: string;
}

interface State {
  waiting: Record<string, Asking>;
  held: Record<string, number>;
  asking: Asking | null;
  note: (change: Asking) => void;
  hold: (id: string) => void;
  release: (id: string) => void;
  /** Takes the answer: the update goes out (the caller queues it) or does not. Returns what was asked, if anything. */
  answer: () => Asking | null;
}

/** Moves the next question that no open card holds back into `asking`, when none is being asked. */
function pump(waiting: Record<string, Asking>, held: Record<string, number>, asking: Asking | null): Pick<State, 'waiting' | 'asking'> {
  if (asking) return { waiting, asking };
  const now = Object.values(waiting).find((w) => (held[w.id] ?? 0) === 0);
  if (!now) return { waiting, asking: null };
  return { waiting: Object.fromEntries(Object.entries(waiting).filter(([id]) => id !== now.id)), asking: now };
}

export const useGuestChangeStore = create<State>((set, get) => ({
  waiting: {},
  held: {},
  asking: null,
  note: (change) => {
    const { waiting, held, asking } = get();
    // The event asked about now: the question follows its latest words.
    if (asking?.id === change.id) set({ asking: change });
    else set(pump({ ...waiting, [change.id]: change }, held, asking));
  },
  hold: (id) => set((s) => ({ held: { ...s.held, [id]: (s.held[id] ?? 0) + 1 } })),
  release: (id) => {
    const held = { ...get().held, [id]: Math.max(0, (get().held[id] ?? 0) - 1) };
    set({ held, ...pump(get().waiting, held, get().asking) });
  },
  answer: () => {
    const { asking, waiting, held } = get();
    set(pump(waiting, held, null));
    return asking;
  },
}));
