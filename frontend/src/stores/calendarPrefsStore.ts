/**
 * @file calendarPrefsStore.ts
 * @description What a person chose about the shape of the calendar on this device: whether the pane's Calendars section is open, whether the Family band under the hours (care and dinner) is open (it starts collapsed so the hours get the room), and the second time zone whose hours sit in a second gutter (none until chosen). Kept in the device's local storage, one concern per store; the household's own zone is never here.
 * Used by: the Family band, the time grid's gutters, the event panel's zone row and the View menu's picker.
 */
import { create } from 'zustand';
import { persist } from 'zustand/middleware';

interface CalendarPrefs {
  /** The Family band shows today's care rows and dinner row (true) or one slim line (false). */
  familyOpen: boolean;
  /** An IANA zone for a second hours gutter, or '' for none. */
  secondZone: string;
  /** The calendar the last new event went on, '' before the first one (calendarDefault.ts). */
  lastCalendar: 'family' | 'personal' | '';
  setLastCalendar: (kind: 'family' | 'personal') => void;
  /** The pane's Calendars section is open (false: one quiet line, so the pane stays calm). */
  calendarsOpen: boolean;
  /** The second-zone picker is open (not kept): from the View menu, or from the label on the grid. */
  zonePicker: 'view' | 'gutter' | null;
  setZonePicker: (from: 'view' | 'gutter' | null) => void;
  setCalendarsOpen: (open: boolean) => void;
  setFamilyOpen: (open: boolean) => void;
  setSecondZone: (zone: string) => void;
}

/** Whether the browser knows a zone name (so a half-typed name never becomes the gutter). */
export function isZone(zone: string): boolean {
  if (zone === '') return false;
  try {
    new Intl.DateTimeFormat('en-GB', { timeZone: zone });
    return true;
  } catch {
    return false;
  }
}

export const useCalendarPrefs = create<CalendarPrefs>()(
  persist(
    (set) => ({
      familyOpen: false,
      secondZone: '',
      calendarsOpen: false,
      lastCalendar: '',
      setLastCalendar: (lastCalendar) => set({ lastCalendar }),
      zonePicker: null,
      setZonePicker: (zonePicker) => set({ zonePicker }),
      setCalendarsOpen: (calendarsOpen) => set({ calendarsOpen }),
      setFamilyOpen: (familyOpen) => set({ familyOpen }),
      setSecondZone: (zone) => set({ secondZone: isZone(zone) ? zone : '' }),
    }),
    { name: 'harbour-calendar-prefs', version: 1, partialize: (s) => ({ familyOpen: s.familyOpen, secondZone: s.secondZone, calendarsOpen: s.calendarsOpen, lastCalendar: s.lastCalendar }) },
  ),
);
