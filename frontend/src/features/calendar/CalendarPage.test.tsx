/**
 * @file CalendarPage.test.tsx
 * @description The calendar draws no view until its store has a day: on the first frame after a load (an app Android had put away starts afresh) there is none, and days made from it would read NaN and stay on the page.
 */
import { render, screen } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { useCalendarStore } from '@/stores/calendarStore';
import { useHouseholdStore } from '@/stores/householdStore';
import { CalendarPage } from './CalendarPage';

const drawn: string[] = [];
vi.mock('./PhoneCalendar', () => ({
  PhoneCalendar: () => {
    const anchor = useCalendarStore((s) => s.anchor);
    drawn.push(anchor);
    return <p data-testid="views">{anchor}</p>;
  },
}));
vi.mock('@frameer/shell/useShellMode', () => ({ useIsMobile: () => true }));
vi.mock('./useCalendarSearch', () => ({ useCalendarSearch: () => undefined }));
vi.mock('./GuestChangePrompt', () => ({ GuestChangePrompt: () => null }));

beforeEach(() => {
  drawn.length = 0;
  useCalendarStore.setState({ anchor: '', start: () => { useCalendarStore.setState({ anchor: '2026-11-09' }); return () => undefined; } });
  useHouseholdStore.setState({ household: { id: 'h', name: 'Home', timeZone: 'Europe/Amsterdam', people: [] } });
});

describe('CalendarPage', () => {
  it('never draws the views without a day', () => {
    render(<CalendarPage />);
    expect(screen.getByTestId('views')).toHaveTextContent('2026-11-09');
    expect(drawn).not.toContain('');
  });
});
