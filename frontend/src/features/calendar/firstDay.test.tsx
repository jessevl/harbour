/**
 * @file firstDay.test.tsx
 * @description The household's first day of the week in the calendar's grids: with Sunday first the month starts each row on Sunday and numbers it by the ISO week of its Monday, and the week grid's "W" is the week of most of its days; with Monday first nothing changes.
 */
import { render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { buildH3Range, h3Collections, H3_DEFAULT_PEOPLE } from '@/api/fixtures/h3Week';
import { registerHarbourIcons } from '@/icons/harbourIcons';
import { daysFrom } from '@/lib/calendarDates';
import { useCalendarStore } from '@/stores/calendarStore';
import { eventLooks } from './looks';
import { MonthView } from './MonthView';
import { TimeGrid } from './TimeGrid';

registerHarbourIcons();
const collections = h3Collections(H3_DEFAULT_PEOPLE);
const looks = eventLooks(buildH3Range(H3_DEFAULT_PEOPLE).instances, collections, H3_DEFAULT_PEOPLE.jelle);

afterEach(() => useCalendarStore.setState({ firstDay: 1 }));

const month = () => render(<MonthView anchor="2026-11-20" instances={[]} birthdays={[]} people={[]} today="2026-11-20" onOpen={vi.fn()} onDay={vi.fn()} looks={looks} />);

describe('the first day of the week', () => {
  it('starts the month on Monday by default', () => {
    month();
    expect(screen.getAllByRole('columnheader')[1]).toHaveTextContent('Mon');
    expect(screen.getAllByRole('rowheader')[0]).toHaveAccessibleName('Week 44');
  });

  it('starts the month on Sunday when the household does, and numbers each row by its Monday', () => {
    useCalendarStore.setState({ firstDay: 0 });
    month();
    expect(screen.getAllByRole('columnheader')[1]).toHaveTextContent('Sun');
    // Sunday 1 November to Saturday 7 November: Monday 2 November is in week 45.
    expect(screen.getAllByRole('rowheader')[0]).toHaveAccessibleName('Week 45');
    expect(document.querySelector('[data-day="2026-11-01"]')).not.toBeNull();
    expect(document.querySelector('[data-day="2026-10-26"]')).toBeNull();
  });

  it('numbers a week from Sunday by the week of its Monday', () => {
    render(
      <TimeGrid days={daysFrom('2026-11-15', 7)} instances={[]} looks={looks} planning={[]} objects={[]} collections={collections} tz="Europe/Amsterdam" meals={[]} birthdays={[]} people={[]} today={{ date: '2026-11-15', minutes: 462 }} selectedKey={null} canEditMeals slot={null} onSlot={vi.fn()} onOpen={vi.fn()} onEmpty={vi.fn()} onDayOpen={vi.fn()} onMeal={vi.fn()} />,
    );
    expect(screen.getByLabelText('Week 47')).toHaveTextContent('W47');
  });
});
