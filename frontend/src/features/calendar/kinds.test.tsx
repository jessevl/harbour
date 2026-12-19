/**
 * @file kinds.test.tsx
 * @description The three kinds drawn one way in every view and the car-clash mark: in the day and week grid an open event is a gray block with "Who?" that still opens, a context item is a gray block with nothing to press, and two overlapping car events both carry the clash mark; in Lanes context sits as bands (also bands fed in from outside, such as the care plan's) and an open chip says "Who?"; in the month a context item is not a button; all-day context is a band in the all-day row; a band with somewhere to go is a button.
 */
import { fireEvent, render, screen, within } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { buildH3Range, h3Collections, H3_DEFAULT_PEOPLE } from '@/api/fixtures/h3Week';
import type { CalCollection, Instance } from '@/api/davTypes';
import type { Person } from '@/api/types';
import { registerHarbourIcons } from '@/icons/harbourIcons';
import { daysFrom } from '@/lib/calendarDates';
import { hueVar } from '@/lib/hue';
import { ContextBand } from '@/ui/ContextBand';
import { LanesView } from './LanesView';
import { eventLooks } from './looks';
import { MonthView } from './MonthView';
import { TimeGrid } from './TimeGrid';

registerHarbourIcons();
const ids = H3_DEFAULT_PEOPLE;
const week = buildH3Range(ids);
const person = (id: string, name: string, role: Person['role'] = 'adult'): Person => ({ id, name, initial: name.slice(0, 1), hue: 'blue', role, admin: false, email: '', hasSignIn: true, birthDate: '', schoolGroup: '' });
const people = [person(ids.jelle, 'Jelle'), person(ids.mila, 'Mila'), person(ids.nina, 'Nina', 'kid')];
const work: CalCollection = { ...(h3Collections(ids)[0] as CalCollection), id: 'mila-work', owner: ids.mila, work: true, level: 'busy' };
const collections = [...h3Collections(ids), work];
const family = collections.find((c) => c.family && c.computed === '') as CalCollection;
const base = week.instances.find((i) => i.summary === 'Deep work') as Instance;
const at = (key: string, from: string, to: string, over: Partial<Instance> = {}): Instance => ({ ...base, key, object: key, collection: family.id, start: `2026-11-10T${from}:00+01:00`, end: `2026-11-10T${to}:00+01:00`, for: [], car: false, ...over });

const meeting = at('meeting', '09:00', '10:30', { collection: 'mila-work', summary: 'Busy', level: 'busy', lanes: [ids.mila], for: [] });
const pickUp = at('pick', '16:45', '17:00', { summary: 'Pick up Nina', open: true, lanes: [ids.jelle, ids.mila, ids.nina] });
const carA = at('car-a', '08:00', '09:00', { summary: 'School run', car: true, for: [ids.mila], lanes: [ids.mila], hue: 'blue' });
const carB = at('car-b', '08:30', '09:30', { summary: 'Garage', car: true, for: [ids.jelle], lanes: [ids.jelle], hue: 'blue' });
const closed = { ...at('closed', '00:00', '00:00', { summary: 'Daycare closed', collection: 'mila-work', level: 'busy', lanes: [ids.mila] }), allDay: true, end: '2026-11-11T00:00:00+01:00' };
const instances = [meeting, pickUp, carA, carB, closed];
const looks = eventLooks(instances, collections, ids.jelle);

function grid(onOpen = vi.fn()) {
  render(
    <TimeGrid days={daysFrom('2026-11-09', 7)} instances={instances} looks={looks} planning={instances} objects={[]} collections={collections} tz="Europe/Amsterdam" meals={[]} birthdays={[]} people={people} today={{ date: '2026-11-09', minutes: 462 }} selectedKey={null} canEditMeals slot={null} onSlot={vi.fn()} onOpen={onOpen} onEmpty={vi.fn()} onDayOpen={vi.fn()} onMeal={vi.fn()} />,
  );
  return onOpen;
}

describe('the day and week grid', () => {
  it('draws an open event gray with “Who?”, and it still opens', () => {
    const onOpen = grid();
    const block = screen.getByRole('group', { name: /^Pick up Nina, 16:45 to 17:00, Who\?/ });
    expect(block).toHaveAttribute('data-kind', 'open');
    expect(block.style.background).toBe(hueVar('gray', 'fill'));
    expect(block).toHaveTextContent('Who?');
    fireEvent.click(within(block).getByRole('button', { name: 'Pick up Nina' }));
    expect(onOpen).toHaveBeenCalledWith('pick');
  });

  it('draws a context item as a gray block that cannot be opened or dragged', () => {
    grid();
    const block = screen.getByRole('group', { name: /^Busy, 09:00 to 10:30/ });
    expect(block).toHaveAttribute('data-kind', 'context');
    expect(within(block).queryByRole('button')).toBeNull();
    expect(block).not.toHaveAttribute('draggable', 'true');
  });

  it('puts all-day context in the all-day row as a band, not a chip to open', () => {
    grid();
    const row = screen.getByRole('group', { name: 'All day' });
    expect(within(row).getByTestId('context-band')).toHaveTextContent('Daycare closed');
    expect(within(row).queryByRole('button', { name: 'Daycare closed' })).toBeNull();
  });

  it('marks both events that need the car at the same time', () => {
    grid();
    for (const name of [/^School run, 08:00 to 09:00/, /^Garage, 08:30 to 09:30/]) {
      expect(within(screen.getByRole('group', { name })).getByRole('img', { name: 'Needs the car, and so does another event then' })).toBeInTheDocument();
    }
  });
});

describe('Lanes and the month', () => {
  it('shows context as bands in the lane, with bands fed from outside, and an open chip with “Who?”', () => {
    render(<LanesView days={daysFrom("2026-11-09", 7)} instances={instances} people={people} collections={collections} today="2026-11-09" onOpen={vi.fn()} looks={looks} bandsFor={(lane, day) => (lane === ids.nina && day === '2026-11-10' ? [{ key: 'care', label: 'Daycare · De Berkhof 08:30–18:00', hue: 'green' }] : [])} />);
    const mila = document.querySelector(`[data-lane="${ids.mila}"]`) as HTMLElement;
    expect(within(mila).getAllByTestId('context-band').map((b) => b.textContent)).toContain('09:00–10:30 · Busy');
    expect(within(mila).queryByRole('button', { name: /Busy/ })).toBeNull();
    const nina = document.querySelector(`[data-lane="${ids.nina}"]`) as HTMLElement;
    expect(within(nina).getByTestId('context-band')).toHaveTextContent('Daycare · De Berkhof 08:30–18:00');
    const everyone = document.querySelector('[data-lane="everyone"]') as HTMLElement;
    expect(within(everyone).getByRole('button', { name: /Pick up Nina/ })).toHaveTextContent('Who?');
  });

  it('draws a month’s context item as a quiet line, not a button', () => {
    render(<MonthView anchor="2026-11-09" instances={instances} birthdays={[]} people={people} today="2026-11-09" onOpen={vi.fn()} onDay={vi.fn()} looks={looks} />);
    const day = document.querySelector('[data-day="2026-11-10"]') as HTMLElement;
    expect(within(day).queryByRole('button', { name: /^Busy/ })).toBeNull();
    expect(day.querySelector('[data-kind="context"]')).not.toBeNull();
  });

  it('makes a band with somewhere to go a button, and leaves the others as text', () => {
    const onOpen = vi.fn();
    render(<ContextBand band={{ key: 'b', label: 'Daycare · De Berkhof', hue: 'green', onOpen }} />);
    fireEvent.click(screen.getByRole('button', { name: 'Daycare · De Berkhof' }));
    expect(onOpen).toHaveBeenCalled();
  });
});
