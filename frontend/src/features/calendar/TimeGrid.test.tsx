/**
 * @file TimeGrid.test.tsx
 * @description What the grid draws, for the seed's week and for the week stretched to 40 events and seven people (the render budget of 100 ms is enforced in a browser by e2e/speed.spec.ts, not here). shows: seven day headers with today marked, the football block, the dinner cells and Plan dinner.
 */
import { render, screen, within } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { buildH3Range, h3Collections, H3_DEFAULT_PEOPLE } from '@/api/fixtures/h3Week';
import type { Person } from '@/api/types';
import { registerHarbourIcons } from '@/icons/harbourIcons';
import { daysFrom } from '@/lib/calendarDates';
import { useCalendarPrefs } from '@/stores/calendarPrefsStore';
import { TimeGrid } from './TimeGrid';

registerHarbourIcons();
const week = buildH3Range(H3_DEFAULT_PEOPLE);
const person = (id: string, name: string, hue: Person['hue'], role: Person['role'] = 'adult'): Person => ({ id, name, initial: name.charAt(0), hue, role, admin: false, email: '', hasSignIn: true, birthDate: '', schoolGroup: '' });
const people = [person(H3_DEFAULT_PEOPLE.jelle, 'Jelle', 'blue'), person(H3_DEFAULT_PEOPLE.mila, 'Mila', 'orange'), person(H3_DEFAULT_PEOPLE.nina, 'Nina', 'teal', 'kid'), person(H3_DEFAULT_PEOPLE.tim, 'Tim', 'purple', 'kid'), person('pip', 'Pip', 'pink', 'kid'), person('rie', 'Rie', 'yellow', 'contact'), person('hans', 'Hans', 'brown', 'contact')];

/** The 23 instances and 17 more (40), copies on other minutes so they overlap as a busy week does. */
function busyWeek() {
  const extra = week.instances.slice(0, 17).map((instance, i) => ({ ...instance, key: `${instance.key}#${i}`, summary: `${instance.summary} ${i}` }));
  return [...week.instances, ...extra];
}

function props(instances = week.instances) {
  return {
    days: daysFrom('2026-11-09', 7),
    instances,
    objects: week.objects,
    collections: h3Collections(H3_DEFAULT_PEOPLE),
    tz: 'Europe/Amsterdam',
    meals: week.meals,
    birthdays: week.birthdays,
    people,
    today: { date: '2026-11-09', minutes: 7 * 60 + 42 },
    selectedKey: null,
    canEditMeals: true,
    slot: null,
    onSlot: vi.fn(),
    onEmpty: vi.fn(),
    onOpen: vi.fn(),
      onDayOpen: vi.fn(),
    onMeal: vi.fn(),
  };
}

describe('TimeGrid', () => {
  it('folds care and dinner into one slim line until the Family band is opened', () => {
    useCalendarPrefs.setState({ familyOpen: false });
    render(<TimeGrid {...props()} />);
    expect(screen.queryByRole('button', { name: 'Plan dinner' })).not.toBeInTheDocument();
    expect(screen.getAllByTestId('family-summary')).toHaveLength(7);
    expect(screen.getByRole('button', { name: /^Family/ })).toHaveAttribute('aria-expanded', 'false');
  });

  it('draws today marked, the football block, dinners and Plan dinner', () => {
    useCalendarPrefs.setState({ familyOpen: true });
    render(<TimeGrid {...props()} />);
    expect(screen.getByRole('button', { name: /Monday 9 November/ })).toHaveAttribute('aria-current', 'date');
    const football = screen.getAllByTestId('event-block').find((block) => block.getAttribute('aria-label')?.startsWith('Football'));
    expect(within(football as HTMLElement).getByRole('button', { name: 'Football' })).toBeInTheDocument();
    expect(screen.getByText('Pasta pesto')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Plan dinner' })).toBeInTheDocument();
    expect(screen.getByText('Opa’s birthday')).toBeInTheDocument();
    expect(screen.getByTestId('now-line')).toBeInTheDocument();
  });

  it('draws a public holiday as a quiet chip with its note as the tooltip', () => {
    render(<TimeGrid {...props()} holidays={[{ date: '2026-11-11', name: 'Goede Vrijdag', note: 'Not a day off for everyone.', country: 'NL' }]} />);
    const chip = screen.getByText('Goede Vrijdag').closest('div');
    expect(chip).toHaveAttribute('title', 'Not a day off for everyone.');
    expect(chip).toHaveTextContent('Goede Vrijdag, Not a day off for everyone.');
  });

  it('draws all 40 events of a busy week', () => {
    const instances = busyWeek();
    expect(instances).toHaveLength(40);
    render(<TimeGrid {...props(instances)} />);
    // All-day items sit in the all-day row, not in a timed block.
    expect(screen.getAllByTestId('event-block')).toHaveLength(instances.filter((i) => !i.allDay).length);
  });
});
