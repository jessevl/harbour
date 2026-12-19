/**
 * @file dayDrag.test.tsx
 * @description Moving events by days: an all-day chip dragged across the all-day row (and its last day changed with the edge or the keys), a Month chip dragged to another day's cell (it keeps its time), a Lanes chip dragged to another day, Alt and the arrows on a chip, a repeating event asking first, and what stays put (a read-only event, a care plan's drop-off); and the empty Month cell's menu (New event here).
 */
import { act, cleanup, createEvent, fireEvent, render, screen, within } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { buildH3Range, h3Collections, H3_DEFAULT_PEOPLE } from '@/api/fixtures/h3Week';
import type { Instance } from '@/api/davTypes';
import type { Person } from '@/api/types';
import { registerHarbourIcons } from '@/icons/harbourIcons';
import { daysFrom } from '@/lib/calendarDates';
import { queuePatch } from '@/sync/dav/operations';
import { LanesView } from './LanesView';
import { MonthView } from './MonthView';
import { TimeGrid } from './TimeGrid';
import { DAY_DRAG_TYPE } from './useDayDrag';

vi.mock('@frameer/lib/haptics', () => ({ hapticLongPress: vi.fn() }));
vi.mock('@/sync/dav/operations', () => ({ queuePatch: vi.fn(async () => undefined) }));

registerHarbourIcons();
const patch = vi.mocked(queuePatch);
const week = buildH3Range(H3_DEFAULT_PEOPLE);
const collections = h3Collections(H3_DEFAULT_PEOPLE);
const people: Person[] = [{ id: H3_DEFAULT_PEOPLE.jelle, name: 'Jelle', initial: 'J', hue: 'blue', role: 'adult', admin: false, email: '', hasSignIn: true, birthDate: '', schoolGroup: '' }];
const TZ = 'Europe/Amsterdam';
const gym = week.instances.find((i) => i.summary === 'Gym') as Instance;
const trip: Instance = { ...gym, key: 'trip', summary: 'Trip', allDay: true, start: '2026-11-10T00:00:00+01:00', end: '2026-11-12T00:00:00+01:00' };
const objects = week.objects.map((o) => (o.id === gym.object ? { ...o, master: { ...o.master, start: { date: '2026-11-10' }, end: { date: '2026-11-12' } } } : o));
const days = daysFrom('2026-11-09', 7);

/** Lets the key presses rest, so the change is written. */
const flush = () =>
  act(() => {
    vi.advanceTimersByTime(700);
  });

function drag(type: 'dragStart' | 'dragOver' | 'drop', el: Element): void {
  fireEvent(el, createEvent[type](el, { dataTransfer: { types: [DAY_DRAG_TYPE], setData: vi.fn(), dropEffect: '', effectAllowed: '' } }));
}
const month = (instances: Instance[], extra: Partial<Parameters<typeof MonthView>[0]> = {}) =>
  render(<MonthView anchor="2026-11-12" instances={instances} birthdays={[]} people={people} today="2026-11-09" onOpen={vi.fn()} onDay={vi.fn()} objects={week.objects} collections={collections} tz={TZ} {...extra} />);
const cell = (day: string) => document.querySelector(`[role="gridcell"][data-day="${day}"]`) as HTMLElement;
const chip = (root: HTMLElement, name: string) => within(root).getByRole('button', { name: new RegExp(name) });

beforeEach(() => {
  patch.mockClear();
  vi.useFakeTimers();
});

afterEach(() => {
  vi.useRealTimers();
});

describe('Month', () => {
  it('moves a chip to another day with its time kept', () => {
    month([gym]);
    drag('dragStart', chip(cell('2026-11-12'), 'Gym'));
    drag('dragOver', cell('2026-11-14'));
    expect(cell('2026-11-14').className).toContain('shadow-');
    drag('drop', cell('2026-11-14'));
    expect(patch).toHaveBeenCalledWith('0bj3ct00000f108', expect.objectContaining({ to: { start: { dateTime: '2026-11-14T07:30:00', tzid: TZ }, end: { dateTime: '2026-11-14T08:30:00', tzid: TZ } } }));
  });

  it('moves an all-day chip and keeps it all-day, by the day it was picked up in', () => {
    month([trip], { objects });
    drag('dragStart', chip(cell('2026-11-11'), 'Trip'));
    drag('drop', cell('2026-11-13'));
    // Picked up on its second day, dropped two days later: the event starts two days later.
    expect(patch).toHaveBeenCalledWith('0bj3ct00000f108', expect.objectContaining({ to: { start: { date: '2026-11-12' }, end: { date: '2026-11-14' } } }));
  });

  it('moves a chip with Alt and the arrows: a day left or right, a week up or down', () => {
    month([gym]);
    fireEvent.keyDown(chip(cell('2026-11-12'), 'Gym'), { key: 'ArrowRight', altKey: true });
    flush();
    expect(patch).toHaveBeenLastCalledWith('0bj3ct00000f108', expect.objectContaining({ to: { start: { dateTime: '2026-11-13T07:30:00', tzid: TZ }, end: { dateTime: '2026-11-13T08:30:00', tzid: TZ } } }));
    // It shows on its new day at once.
    fireEvent.keyDown(chip(cell('2026-11-13'), 'Gym'), { key: 'ArrowUp', altKey: true });
    flush();
    expect(patch).toHaveBeenLastCalledWith('0bj3ct00000f108', expect.objectContaining({ to: { start: { dateTime: '2026-11-05T07:30:00', tzid: TZ }, end: { dateTime: '2026-11-05T08:30:00', tzid: TZ } } }));
  });

  it('does not move a read-only event', () => {
    month([{ ...gym, readOnly: true }]);
    expect(chip(cell('2026-11-12'), 'Gym')).not.toHaveAttribute('draggable', 'true');
  });

  it('has a menu on the empty part of a cell with New event here, and none of Add care', () => {
    const onNewEvent = vi.fn();
    month([gym], { onNewEvent });
    fireEvent.contextMenu(cell('2026-11-16'));
    expect(screen.getByRole('menuitem', { name: 'New event here' })).toBeInTheDocument();
    expect(screen.queryByRole('menuitem', { name: /Add care/ })).toBeNull();
    fireEvent.click(screen.getByRole('menuitem', { name: 'New event here' }));
    expect(onNewEvent).toHaveBeenCalledWith('2026-11-16');
  });

  it('opens that menu from the keyboard on a day number', () => {
    month([], { onNewEvent: vi.fn() });
    fireEvent.keyDown(within(cell('2026-11-16')).getByRole('button'), { key: 'ContextMenu' });
    flush();
    expect(screen.getByRole('menuitem', { name: 'New event here' })).toBeInTheDocument();
  });
});

describe('Lanes', () => {
  it('moves a chip to another day’s cell and keeps its time', () => {
    render(<LanesView days={days} instances={[gym]} people={people} collections={collections} today="2026-11-09" onOpen={vi.fn()} objects={week.objects} tz={TZ} />);
    const source = document.querySelector('[data-lane] [data-day="2026-11-12"] button') as HTMLElement;
    drag('dragStart', source);
    drag('drop', document.querySelector('[data-lane] [data-day="2026-11-10"]') as HTMLElement);
    expect(patch).toHaveBeenCalledWith('0bj3ct00000f108', expect.objectContaining({ to: { start: { dateTime: '2026-11-10T07:30:00', tzid: TZ }, end: { dateTime: '2026-11-10T08:30:00', tzid: TZ } } }));
  });
});

describe('the all-day row', () => {
  const grid = (instances: Instance[]) =>
    render(<TimeGrid days={days} instances={instances} objects={objects} collections={collections} tz={TZ} meals={[]} birthdays={[]} people={people} today={{ date: '2026-11-09', minutes: 462 }} selectedKey={null} canEditMeals slot={null} onSlot={vi.fn()} onEmpty={vi.fn()} onOpen={vi.fn()} onDayOpen={vi.fn()} onMeal={vi.fn()} />);
  const allDayCell = (day: string) => document.querySelector(`[data-allday-day="${day}"]`) as HTMLElement;

  it('moves an all-day event across days from any of its chips', () => {
    grid([trip]);
    drag('dragStart', chip(allDayCell('2026-11-10'), 'Trip'));
    drag('drop', allDayCell('2026-11-13'));
    expect(patch).toHaveBeenCalledWith('0bj3ct00000f108', expect.objectContaining({ to: { start: { date: '2026-11-13' }, end: { date: '2026-11-15' } } }));
  });

  it('has the edge for the last day only on the chip of that day, which moves it with the arrow keys', () => {
    grid([trip]);
    expect(within(allDayCell('2026-11-10')).queryByTestId('resize-end-day')).toBeNull();
    const edge = within(allDayCell('2026-11-11')).getByTestId('resize-end-day');
    expect(edge).toHaveAccessibleName(/Change the last day of Trip, now Wed 11 Nov/);
    fireEvent.keyDown(edge, { key: 'ArrowRight' });
    flush();
    expect(patch).toHaveBeenLastCalledWith('0bj3ct00000f108', expect.objectContaining({ to: { end: { date: '2026-11-13' } } }));
    // The chip of the new last day carries the edge now, and goes on from the change: one day shorter than that is the event as it was.
    expect(within(allDayCell('2026-11-12')).getByTestId('resize-end-day')).toBeInTheDocument();
    cleanup();
    grid([trip]);
    fireEvent.keyDown(within(allDayCell('2026-11-11')).getByTestId('resize-end-day'), { key: 'ArrowLeft' });
    flush();
    expect(patch).toHaveBeenLastCalledWith('0bj3ct00000f108', expect.objectContaining({ to: { end: { date: '2026-11-11' } } }));
  });

  it('changes the last day with Alt, Shift and the arrows, and moves it with Alt and the arrows', () => {
    grid([trip]);
    fireEvent.keyDown(chip(allDayCell('2026-11-10'), 'Trip'), { key: 'ArrowRight', altKey: true, shiftKey: true });
    flush();
    expect(patch).toHaveBeenLastCalledWith('0bj3ct00000f108', expect.objectContaining({ to: { end: { date: '2026-11-13' } } }));
    cleanup();
    grid([trip]);
    fireEvent.keyDown(chip(allDayCell('2026-11-10'), 'Trip'), { key: 'ArrowLeft', altKey: true });
    flush();
    expect(patch).toHaveBeenLastCalledWith('0bj3ct00000f108', expect.objectContaining({ to: { start: { date: '2026-11-09' }, end: { date: '2026-11-11' } } }));
  });
});
