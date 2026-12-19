/**
 * @file TimeGrid.keys.test.tsx
 * @description Moving blocks with the keyboard and moving an event that runs over midnight: Alt and the arrows move a focused block by 15 minutes or a day and Alt and Shift with up or down change its end (each one patch, announced in the live region, described on the block), and an event over midnight is carried by its second day's part, keeps its length and has a start edge on its first part and an end edge on its last.
 */
import { act, createEvent, fireEvent, render, screen, within } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { buildH3Range, h3Collections, H3_DEFAULT_PEOPLE } from '@/api/fixtures/h3Week';
import type { Instance } from '@/api/davTypes';
import type { Person } from '@/api/types';
import { registerHarbourIcons } from '@/icons/harbourIcons';
import { daysFrom } from '@/lib/calendarDates';
import { queuePatch } from '@/sync/dav/operations';
import { HOUR_PX } from './layout';
import { LIVE_ID } from './announce';
import { TimeGrid } from './TimeGrid';
import { BLOCK_DRAG_TYPE } from './useBlockEdit';

vi.mock('@frameer/lib/haptics', () => ({ hapticLongPress: vi.fn() }));
vi.mock('@/sync/dav/operations', () => ({ queuePatch: vi.fn(async () => undefined) }));

registerHarbourIcons();
const patch = vi.mocked(queuePatch);
const week = buildH3Range(H3_DEFAULT_PEOPLE);
const collections = h3Collections(H3_DEFAULT_PEOPLE);
const people: Person[] = [{ id: H3_DEFAULT_PEOPLE.jelle, name: 'Jelle', initial: 'J', hue: 'blue', role: 'adult', admin: false, email: '', hasSignIn: true, birthDate: '', schoolGroup: '' }];
const px = (minutes: number) => (minutes / 60) * HOUR_PX;
const TZ = 'Europe/Amsterdam';
const gym = week.instances.find((i) => i.summary === 'Gym') as Instance;
// Thursday 22:00 to Friday 06:00.
const night: Instance = { ...gym, key: 'night', summary: 'Night shift', start: '2026-11-12T22:00:00+01:00', end: '2026-11-13T06:00:00+01:00' };

// The series the night shift belongs to starts when the shift does.
const nightObjects = week.objects.map((o) => (o.id === gym.object ? { ...o, master: { ...o.master, start: { dateTime: '2026-11-12T22:00:00', tzid: TZ }, end: { dateTime: '2026-11-13T06:00:00', tzid: TZ } } } : o));

function setup(instances: Instance[] = week.instances, objects = week.objects) {
  return render(
    <TimeGrid days={daysFrom('2026-11-09', 7)} instances={instances} objects={objects} collections={collections} tz={TZ} meals={week.meals} birthdays={week.birthdays} people={people} today={{ date: '2026-11-09', minutes: 462 }} selectedKey={null} canEditMeals slot={null} onSlot={vi.fn()} onEmpty={vi.fn()} onOpen={vi.fn()} onDayOpen={vi.fn()} onMeal={vi.fn()} />,
  );
}

const block = (name: RegExp) => screen.getByRole('group', { name });
const column = (day: string) => document.querySelector(`[data-day="${day}"]`) as HTMLElement;
const live = () => document.getElementById(LIVE_ID)?.textContent ?? '';

/** Lets the key presses rest, so the change is written. */
const flush = () =>
  act(() => {
    vi.advanceTimersByTime(700);
  });

function dragEvent(type: 'dragStart' | 'dragOver' | 'drop', el: Element, clientY: number): void {
  const event = createEvent[type](el, { dataTransfer: { types: [BLOCK_DRAG_TYPE], setData: vi.fn(), dropEffect: '', effectAllowed: '' } });
  Object.defineProperty(event, 'clientY', { value: clientY });
  fireEvent(el, event);
}

beforeEach(() => {
  patch.mockClear();
  vi.useFakeTimers();
});

afterEach(() => {
  vi.useRealTimers();
});

describe('moving a block with the keyboard', () => {
  it('moves by 15 minutes with Alt and up or down, one patch each, each going on from the one before', () => {
    setup();
    fireEvent.keyDown(within(block(/^Gym, /)).getByRole('button', { name: 'Gym' }), { key: 'ArrowDown', altKey: true });
    flush();
    expect(patch).toHaveBeenLastCalledWith('0bj3ct00000f108', expect.objectContaining({ scope: 'series', to: { start: { dateTime: '2026-11-12T07:45:00', tzid: TZ }, end: { dateTime: '2026-11-12T08:45:00', tzid: TZ } } }));
    fireEvent.keyDown(within(block(/^Gym, /)).getByRole('button', { name: 'Gym' }), { key: 'ArrowDown', altKey: true });
    flush();
    // It goes on from the change just made.
    expect(patch).toHaveBeenLastCalledWith('0bj3ct00000f108', expect.objectContaining({ to: { start: { dateTime: '2026-11-12T08:00:00', tzid: TZ }, end: { dateTime: '2026-11-12T09:00:00', tzid: TZ } } }));
  });

  it('moves by a day with Alt and left or right and keeps the time', () => {
    setup();
    fireEvent.keyDown(within(block(/^Gym, /)).getByRole('button', { name: 'Gym' }), { key: 'ArrowRight', altKey: true });
    flush();
    expect(patch).toHaveBeenLastCalledWith('0bj3ct00000f108', expect.objectContaining({ to: { start: { dateTime: '2026-11-13T07:30:00', tzid: TZ }, end: { dateTime: '2026-11-13T08:30:00', tzid: TZ } } }));
  });

  it('changes the end with Alt, Shift and up or down, and never below 15 minutes', () => {
    setup();
    const title = () => within(block(/^Gym, /)).getByRole('button', { name: 'Gym' });
    fireEvent.keyDown(title(), { key: 'ArrowDown', altKey: true, shiftKey: true });
    flush();
    expect(patch).toHaveBeenLastCalledWith('0bj3ct00000f108', expect.objectContaining({ to: { end: { dateTime: '2026-11-12T08:45:00', tzid: TZ } } }));
  });

  it('leaves plain arrows and other keys alone, and says what it did in the live region', () => {
    setup();
    const title = within(block(/^Gym, /)).getByRole('button', { name: 'Gym' });
    fireEvent.keyDown(title, { key: 'ArrowDown' });
    flush();
    expect(patch).not.toHaveBeenCalled();
    fireEvent.keyDown(title, { key: 'ArrowDown', altKey: true });
    // Announced at the press, before anything is written.
    act(() => {
      vi.advanceTimersByTime(100);
    });
    expect(live()).toBe('Gym: Thu 12 Nov, 07:45 to 08:45');
    expect(patch).not.toHaveBeenCalled();
  });

  it('gathers quick presses into one write against the event as it was, and shows each at once', () => {
    setup();
    const title = () => within(block(/^Gym, /)).getByRole('button', { name: 'Gym' });
    for (let i = 0; i < 4; i += 1) {
      fireEvent.keyDown(title(), { key: 'ArrowDown', altKey: true });
      act(() => {
        vi.advanceTimersByTime(100);
      });
    }
    expect(patch).not.toHaveBeenCalled();
    expect(block(/^Gym, /)).toHaveAccessibleName(/08:30 to 09:30/);
    expect(live()).toBe('Gym: Thu 12 Nov, 08:30 to 09:30');
    flush();
    expect(patch).toHaveBeenCalledTimes(1);
    expect(patch).toHaveBeenCalledWith('0bj3ct00000f108', expect.objectContaining({ started: expect.objectContaining({ start: { dateTime: '2026-11-12T07:30:00', tzid: TZ } }), to: { start: { dateTime: '2026-11-12T08:30:00', tzid: TZ }, end: { dateTime: '2026-11-12T09:30:00', tzid: TZ } } }));
  });

  it('writes at once on Enter and when focus leaves, and puts the block back on Escape', () => {
    setup();
    const title = () => within(block(/^Gym, /)).getByRole('button', { name: 'Gym' });
    fireEvent.keyDown(title(), { key: 'ArrowDown', altKey: true });
    fireEvent.keyDown(title(), { key: 'Enter' });
    expect(patch).toHaveBeenCalledTimes(1);
    fireEvent.keyDown(title(), { key: 'ArrowDown', altKey: true });
    fireEvent.blur(title(), { relatedTarget: document.body });
    expect(patch).toHaveBeenCalledTimes(2);
    patch.mockClear();
    fireEvent.keyDown(title(), { key: 'ArrowDown', altKey: true });
    fireEvent.keyDown(title(), { key: 'Escape' });
    flush();
    expect(patch).not.toHaveBeenCalled();
    expect(block(/^Gym, /)).toHaveAccessibleName(/^Gym, 07:30 to 08:30/);
  });

  it('describes the keys on the block', () => {
    setup();
    expect(block(/^Gym, /)).toHaveAccessibleDescription(/Alt and the arrow keys move it/);
  });

  it('holds a block in its day: it does not go before midnight or past the end of the day', () => {
    const early: Instance = { ...gym, key: 'early', summary: 'Early', start: '2026-11-12T00:00:00+01:00', end: '2026-11-12T01:00:00+01:00' };
    setup([early]);
    fireEvent.keyDown(within(block(/^Early, /)).getByRole('button', { name: 'Early' }), { key: 'ArrowUp', altKey: true });
    flush();
    expect(patch).not.toHaveBeenCalled();
  });
});

describe('an event that runs over midnight', () => {
  it('shows a block on each day, a start edge on the first and an end edge on the last', () => {
    setup([night], nightObjects);
    const parts = screen.getAllByRole('group', { name: /^Night shift, / });
    expect(parts).toHaveLength(2);
    expect(within(parts[0] as HTMLElement).getByTestId('resize-handle-start')).toBeInTheDocument();
    expect(within(parts[0] as HTMLElement).queryByTestId('resize-handle')).toBeNull();
    expect(within(parts[1] as HTMLElement).getByTestId('resize-handle')).toBeInTheDocument();
    expect(within(parts[1] as HTMLElement).queryByTestId('resize-handle-start')).toBeNull();
  });

  it('is carried by its second part and keeps its length: the slot shows on both days it lands on', () => {
    setup([night], nightObjects);
    const second = screen.getAllByRole('group', { name: /^Night shift, / })[1] as HTMLElement;
    // Grabbed at the top of the second part (00:00 Friday, 2 h into the event): dropped at 01:00 Saturday, the event starts at 23:00 Friday.
    dragEvent('dragStart', second, -1);
    dragEvent('dragOver', column('2026-11-14'), px(60));
    const slots = screen.getAllByTestId('move-slot');
    expect(slots).toHaveLength(2);
    expect(column('2026-11-13').contains(slots[0] as HTMLElement)).toBe(true);
    expect(slots[0]).toHaveAttribute('data-from', '1380');
    dragEvent('drop', column('2026-11-14'), px(60));
    expect(patch).toHaveBeenCalledWith('0bj3ct00000f108', expect.objectContaining({ to: { start: { dateTime: '2026-11-13T23:00:00', tzid: TZ }, end: { dateTime: '2026-11-14T07:00:00', tzid: TZ } } }));
  });

  it('moves a day later with Alt and right from its first part', () => {
    setup([night], nightObjects);
    fireEvent.keyDown(within(screen.getAllByRole('group', { name: /^Night shift, / })[0] as HTMLElement).getByRole('button', { name: 'Night shift' }), { key: 'ArrowRight', altKey: true });
    flush();
    expect(patch).toHaveBeenLastCalledWith('0bj3ct00000f108', expect.objectContaining({ to: { start: { dateTime: '2026-11-13T22:00:00', tzid: TZ }, end: { dateTime: '2026-11-14T06:00:00', tzid: TZ } } }));
  });

  it('moves past midnight with Alt and down without leaving its length', () => {
    setup([night], nightObjects);
    fireEvent.keyDown(within(screen.getAllByRole('group', { name: /^Night shift, / })[0] as HTMLElement).getByRole('button', { name: 'Night shift' }), { key: 'ArrowDown', altKey: true });
    flush();
    expect(patch).toHaveBeenLastCalledWith('0bj3ct00000f108', expect.objectContaining({ to: { start: { dateTime: '2026-11-12T22:15:00', tzid: TZ }, end: { dateTime: '2026-11-13T06:15:00', tzid: TZ } } }));
  });

  it('changes its start with the top edge keys and its end with the bottom edge keys', () => {
    setup([night], nightObjects);
    const parts = screen.getAllByRole('group', { name: /^Night shift, / });
    fireEvent.keyDown(within(parts[0] as HTMLElement).getByTestId('resize-handle-start'), { key: 'ArrowUp' });
    flush();
    expect(patch).toHaveBeenLastCalledWith('0bj3ct00000f108', expect.objectContaining({ to: { start: { dateTime: '2026-11-12T21:45:00', tzid: TZ } } }));
    fireEvent.keyDown(within(parts[1] as HTMLElement).getByTestId('resize-handle'), { key: 'ArrowDown' });
    flush();
    expect(patch).toHaveBeenLastCalledWith('0bj3ct00000f108', expect.objectContaining({ to: { end: { dateTime: '2026-11-13T06:15:00', tzid: TZ } } }));
  });
});
