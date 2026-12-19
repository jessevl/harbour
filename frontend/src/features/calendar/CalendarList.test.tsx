/**
 * @file CalendarList.test.tsx
 * @description The pane's Calendars section: collapsed to one line at first, opens on a press and stays so, a switch hides a calendar in the store.
 */
import { beforeEach, describe, expect, it } from 'vitest';
import { fireEvent, render, screen } from '@testing-library/react';
import { H3_COLLECTION_IDS, H3_DEFAULT_PEOPLE, h3Collections } from '@/api/fixtures/h3Week';
import { DEFAULT_TOGGLES } from '@/lib/calendarFilter';
import { useCalendarPrefs } from '@/stores/calendarPrefsStore';
import { useCalendarStore } from '@/stores/calendarStore';
import { registerHarbourIcons } from '@/icons/harbourIcons';
import { CalendarList } from './CalendarList';

beforeEach(() => {
  registerHarbourIcons();
  useCalendarPrefs.setState({ calendarsOpen: false });
  useCalendarStore.setState({ collections: h3Collections(H3_DEFAULT_PEOPLE), toggles: DEFAULT_TOGGLES });
});

describe('CalendarList', () => {
  it('is one line until opened, then lists each calendar with a switch', () => {
    render(<CalendarList />);
    expect(screen.queryByRole('checkbox')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: /Calendars/ }));
    expect(useCalendarPrefs.getState().calendarsOpen).toBe(true);
    expect(screen.getAllByRole('checkbox').length).toBe(5);
  });

  it('switches a calendar off in the store', () => {
    useCalendarPrefs.setState({ calendarsOpen: true });
    render(<CalendarList />);
    fireEvent.click(screen.getByRole('checkbox', { name: /^Family/ }));
    expect(useCalendarStore.getState().toggles.hiddenCalendars).toEqual([H3_COLLECTION_IDS.family]);
  });
});
