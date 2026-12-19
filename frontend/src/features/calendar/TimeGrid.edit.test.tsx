/**
 * @file TimeGrid.edit.test.tsx
 * @description Moving and resizing blocks in the grid: a drag shows the dashed slot where the block would land (snapped, with the grab offset) and a drop writes one patch with the new start and end across days; an event that repeats asks "Only this event / This and following / All events" first and Cancel writes nothing; the bottom edge takes the arrow keys and the pointer, shows the new end while dragged, and Escape puts it back; read-only, computed, all-day and waiting blocks are not draggable and have no edge; a drop-off or pick-up of the care plan stays on its day, changes its occurrence without asking, and has no handles when read-only.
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
import { TimeGrid } from './TimeGrid';
import { LIFT_AFTER_MS } from './useTouchLift';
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

function setup(instances: Instance[] = week.instances) {
  return render(
    <TimeGrid
      days={daysFrom('2026-11-09', 7)}
      instances={instances}
      objects={week.objects}
      collections={collections}
      tz={TZ}
      meals={week.meals}
      birthdays={week.birthdays}
      people={people}
      today={{ date: '2026-11-09', minutes: 462 }}
      selectedKey={null}
      canEditMeals
      slot={null}
      onSlot={vi.fn()}
      onEmpty={vi.fn()}
      onOpen={vi.fn()}
      onDayOpen={vi.fn()}
      onMeal={vi.fn()}
    />,
  );
}

const block = (name: RegExp) => screen.getByRole('group', { name });
/** A care handoff is a bar across the column, still moved by drag. */
const handoff = (name: RegExp) => screen.getByRole('button', { name });
const column = (day: string) => document.querySelector(`[data-day="${day}"]`) as HTMLElement;
/** A drag as the browser reports it: the payload's type is listed once the block has set it. */
const transfer = () => ({ types: [BLOCK_DRAG_TYPE], setData: vi.fn(), dropEffect: '', effectAllowed: '' });

/** jsdom has no DragEvent, so the event it makes has no clientY; the browser's has one. */
function dragEvent(type: 'dragStart' | 'dragOver' | 'drop', el: Element, clientY: number): void {
  const event = createEvent[type](el, { dataTransfer: transfer() });
  Object.defineProperty(event, 'clientY', { value: clientY });
  fireEvent(el, event);
}

/** Picks `el` up 10 px below its top (the rects are all zero in jsdom, the top is -1 px: the block sits 1 px below its slot). */
function pickUp(el: HTMLElement) {
  dragEvent('dragStart', el, 9);
}

beforeEach(() => {
  patch.mockClear();
});

describe('moving a block', () => {
  it('shows a dashed slot where the block lands, snapped, keeping the point that was grabbed under the pointer', () => {
    setup();
    pickUp(block(/^Gym, /));
    // Grabbed 10 px below its top: with the pointer 10 px below 08:52 in Friday's column the top is at 08:52, which snaps to 08:45.
    dragEvent('dragOver', column('2026-11-13'), px(8 * 60 + 52) + 10);
    const slot = screen.getByTestId('move-slot');
    expect(column('2026-11-13').contains(slot)).toBe(true);
    expect(slot).toHaveAttribute('data-from', '525');
    expect(slot).toHaveTextContent('08:45 to 09:45');
    expect(block(/^Gym, /)).toHaveClass('opacity-40');
  });

  it('shades the busy time of the event’s people on the day it is carried over and names who is busy where it lands', () => {
    const gym = week.instances.find((i) => i.summary === 'Gym') as Instance;
    const meeting: Instance = { ...gym, key: 'meeting', object: 'meeting', collection: 'jelle-work', summary: 'Busy', level: 'busy', car: false, start: '2026-11-13T09:00:00+01:00', end: '2026-11-13T10:00:00+01:00' };
    setup([...week.instances, meeting]);
    pickUp(block(/^Gym, /));
    dragEvent('dragOver', column('2026-11-13'), px(9 * 60) + 10);
    expect(column('2026-11-13').querySelectorAll('[data-testid="busy-shade"]')).toHaveLength(1);
    expect(screen.getByTestId('move-slot')).toHaveTextContent('Jelle is busy then');
    // The grey says what it is while the block is carried.
    expect(screen.getByTestId('busy-legend')).toHaveTextContent("Grey is Jelle's busy time");
    dragEvent('dragOver', column('2026-11-13'), px(11 * 60) + 10);
    expect(screen.getByTestId('move-slot')).not.toHaveTextContent('busy');
  });

  it('writes one patch with the new start and end across days, keeping the length, and hides the slot', () => {
    setup();
    pickUp(block(/^Gym, /));
    dragEvent('dragOver', column('2026-11-13'), px(9 * 60) + 10);
    dragEvent('drop', column('2026-11-13'), px(9 * 60) + 10);
    expect(screen.queryByTestId('move-slot')).toBeNull();
    expect(patch).toHaveBeenCalledTimes(1);
    expect(patch).toHaveBeenCalledWith('0bj3ct00000f108', {
      scope: 'series',
      to: { start: { dateTime: '2026-11-13T09:00:00', tzid: TZ }, end: { dateTime: '2026-11-13T10:00:00', tzid: TZ } },
      started: { start: { dateTime: '2026-11-12T07:30:00', tzid: TZ }, end: { dateTime: '2026-11-12T08:30:00', tzid: TZ } },
    });
  });

  it('shows no block dimmed after a drop, though the block that was carried never gets its dragend (it is a new element in the new column)', () => {
    setup();
    pickUp(block(/^Gym, /));
    dragEvent('dragOver', column('2026-11-13'), px(9 * 60) + 10);
    dragEvent('drop', column('2026-11-13'), px(9 * 60) + 10);
    expect(document.querySelectorAll('[data-testid="event-block"].opacity-40')).toHaveLength(0);
    // A later dragend of the browser, anywhere, also ends a carry that was not dropped on a column.
    pickUp(block(/^Gym, /));
    expect(block(/^Gym, /)).toHaveClass('opacity-40');
    fireEvent.dragEnd(window);
    expect(block(/^Gym, /)).not.toHaveClass('opacity-40');
  });

  it('writes nothing when the block is dropped where it was, or when the drag ends without a drop', () => {
    setup();
    pickUp(block(/^Gym, /));
    dragEvent('dragOver', column('2026-11-12'), px(7 * 60 + 30) + 10);
    dragEvent('drop', column('2026-11-12'), px(7 * 60 + 30) + 10);
    pickUp(block(/^Gym, /));
    dragEvent('dragOver', column('2026-11-13'), px(600));
    fireEvent.dragEnd(block(/^Gym, /));
    expect(screen.queryByTestId('move-slot')).toBeNull();
    expect(block(/^Gym, /)).not.toHaveClass('opacity-40');
    expect(patch).not.toHaveBeenCalled();
  });

  it('ignores a drag that is not a block', () => {
    setup();
    fireEvent.dragOver(column('2026-11-13'), { dataTransfer: { types: ['text/plain'], dropEffect: '' } });
    expect(screen.queryByTestId('move-slot')).toBeNull();
  });
});

describe('an event that repeats', () => {
  it('asks where the change goes, shows the block at its proposal, and writes the occurrence only on "Only this event"', () => {
    setup();
    const football = block(/^Football, /);
    pickUp(football);
    dragEvent('dragOver', column('2026-11-13'), px(10 * 60) + 10);
    dragEvent('drop', column('2026-11-13'), px(10 * 60) + 10);
    expect(patch).not.toHaveBeenCalled();
    const popover = screen.getByRole('dialog', { name: 'Apply the change to' });
    expect(column('2026-11-13').contains(block(/^Football, 10:00 to 11:30/))).toBe(true);
    fireEvent.click(within(popover).getByRole('button', { name: 'Only this event' }));
    expect(patch).toHaveBeenCalledTimes(1);
    expect(patch).toHaveBeenCalledWith(
      '0bj3ct00000f001',
      expect.objectContaining({ scope: 'occurrence', recurrenceId: '2026-11-11T16:45:00+01:00', to: { start: { dateTime: '2026-11-13T10:00:00', tzid: TZ }, end: { dateTime: '2026-11-13T11:30:00', tzid: TZ } } }),
    );
    expect(screen.queryByRole('dialog', { name: 'Apply the change to' })).toBeNull();
  });

  it('offers the same three choices as the panel, and "All events" shifts the series start by the same days', () => {
    setup();
    pickUp(block(/^Football, /));
    dragEvent('drop', column('2026-11-13'), px(17 * 60) + 10);
    const popover = screen.getByRole('dialog', { name: 'Apply the change to' });
    expect(within(popover).getAllByRole('button').map((b) => b.textContent)).toEqual(['Only this event', 'This and following', 'All events', 'Cancel']);
    fireEvent.click(within(popover).getByRole('button', { name: 'All events' }));
    const [, input] = patch.mock.calls[0] ?? [];
    expect(input?.scope).toBe('series');
    expect(input?.recurrenceId).toBeUndefined();
    // The series started on Wednesday 4 November (the seed's week is its second); Friday is two days later.
    expect(JSON.stringify(input?.to.start)).toContain('T17:00:00');
  });

  it('puts the block back on Cancel and on Escape, and writes nothing', () => {
    setup();
    pickUp(block(/^Football, /));
    dragEvent('drop', column('2026-11-13'), px(10 * 60) + 10);
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    expect(column('2026-11-11').contains(block(/^Football, 16:45 to 18:15/))).toBe(true);
    pickUp(block(/^Football, /));
    dragEvent('drop', column('2026-11-13'), px(10 * 60) + 10);
    fireEvent.keyDown(screen.getByRole('dialog', { name: 'Apply the change to' }), { key: 'Escape' });
    expect(screen.queryByRole('dialog', { name: 'Apply the change to' })).toBeNull();
    expect(column('2026-11-11').contains(block(/^Football, 16:45 to 18:15/))).toBe(true);
    expect(patch).not.toHaveBeenCalled();
  });
});

describe('the bottom edge', () => {
  beforeEach(() => vi.useFakeTimers());
  afterEach(() => vi.useRealTimers());
  // Key presses on an edge rest for a moment before they are written.
  const flush = () => act(() => void vi.advanceTimersByTime(700));
  const handleOf = (name: RegExp) => within(block(name)).getByTestId('resize-handle');

  it('says what the end is now and how to move the event, and changes the end by 15 minutes with the arrow keys', () => {
    setup();
    const handle = handleOf(/^Gym, /);
    expect(handle).toHaveAccessibleName('Change when this event ends, now 08:30, 60 minutes long');
    expect(handle).toHaveAccessibleDescription(/Alt and the arrow keys on the block move the whole event/);
    fireEvent.keyDown(handle, { key: 'ArrowDown' });
    flush();
    expect(patch).toHaveBeenLastCalledWith('0bj3ct00000f108', expect.objectContaining({ scope: 'series', to: { end: { dateTime: '2026-11-12T08:45:00', tzid: TZ } } }));
    fireEvent.keyDown(handle, { key: 'ArrowLeft' });
    flush();
    expect(patch).toHaveBeenCalledTimes(1);
  });

  it('shortens with ArrowUp', () => {
    setup();
    fireEvent.keyDown(handleOf(/^Gym, /), { key: 'ArrowUp' });
    flush();
    expect(patch).toHaveBeenLastCalledWith('0bj3ct00000f108', expect.objectContaining({ to: { end: { dateTime: '2026-11-12T08:15:00', tzid: TZ } } }));
  });

  it('never goes under 15 minutes', () => {
    setup();
    const handle = handleOf(/^Drop-off 08:45, /);
    fireEvent.keyDown(handle, { key: 'ArrowUp' });
    flush();
    expect(patch).toHaveBeenLastCalledWith('0bj3ct00000f111', expect.objectContaining({ to: { end: { dateTime: '2026-11-13T08:45:00', tzid: TZ } } }));
  });

  it('follows the pointer in 15-minute steps, shows the new end on the block, and writes on release', () => {
    HTMLElement.prototype.setPointerCapture = vi.fn();
    HTMLElement.prototype.releasePointerCapture = vi.fn();
    setup();
    const handle = handleOf(/^Gym, /);
    fireEvent.pointerDown(handle, { clientY: 100, pointerId: 1, button: 0 });
    fireEvent.pointerMove(handle, { clientY: 100 + px(40), pointerId: 1 });
    expect(within(block(/^Gym, /)).getByTestId('resize-live')).toHaveTextContent('until 09:15');
    expect(patch).not.toHaveBeenCalled();
    fireEvent.pointerUp(handle, { clientY: 100 + px(40), pointerId: 1 });
    expect(patch).toHaveBeenCalledWith('0bj3ct00000f108', expect.objectContaining({ to: { end: { dateTime: '2026-11-12T09:15:00', tzid: TZ } } }));
    expect(screen.queryByTestId('resize-live')).toBeNull();
  });

  it('puts the end back on Escape', () => {
    HTMLElement.prototype.setPointerCapture = vi.fn();
    HTMLElement.prototype.releasePointerCapture = vi.fn();
    setup();
    const handle = handleOf(/^Gym, /);
    fireEvent.pointerDown(handle, { clientY: 100, pointerId: 1, button: 0 });
    fireEvent.pointerMove(handle, { clientY: 100 + px(60), pointerId: 1 });
    act(() => {
      window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }));
    });
    fireEvent.pointerUp(handle, { clientY: 100 + px(60), pointerId: 1 });
    expect(patch).not.toHaveBeenCalled();
    expect(block(/^Gym, 07:30 to 08:30/)).toBeInTheDocument();
  });

  it('asks where a resize of an occurrence goes', () => {
    setup();
    fireEvent.keyDown(handleOf(/^Football, /), { key: 'ArrowDown' });
    flush();
    expect(patch).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole('button', { name: 'This and following' }));
    expect(patch).toHaveBeenCalledWith('0bj3ct00000f001', expect.objectContaining({ scope: 'following', recurrenceId: '2026-11-11T16:45:00+01:00', to: { end: { dateTime: '2026-11-11T18:30:00', tzid: TZ } } }));
  });
});

describe('a long press on a touch screen', () => {
  const touch = (type: 'pointerDown' | 'pointerMove' | 'pointerUp', el: Element | Window, clientX: number, clientY: number) => {
    const event = createEvent[type](el as Element, { clientX, clientY, pointerId: 7 });
    Object.defineProperties(event, { pointerType: { value: 'touch' }, clientX: { value: clientX }, clientY: { value: clientY } });
    fireEvent(el, event);
  };
  beforeEach(() => vi.useFakeTimers());
  afterEach(() => vi.useRealTimers());

  it('lifts the block after the wait, carries it with the finger and writes where it was lifted from the finger', () => {
    setup();
    const gym = block(/^Gym, /);
    touch('pointerDown', gym, 5, 10);
    act(() => void vi.advanceTimersByTime(LIFT_AFTER_MS + 10));
    expect(gym).toHaveClass('opacity-40');
    expect(screen.getByTestId('move-slot')).toBeInTheDocument();
    touch('pointerMove', window, 5, px(10 * 60) + 11);
    expect(screen.getByTestId('move-slot')).toHaveAttribute('data-from', '600');
    touch('pointerUp', window, 5, px(10 * 60) + 11);
    expect(screen.queryByTestId('move-slot')).toBeNull();
    expect(patch).toHaveBeenCalledTimes(1);
    expect(patch.mock.calls[0]?.[1].to).toEqual({ start: { dateTime: '2026-11-09T10:00:00', tzid: TZ }, end: { dateTime: '2026-11-09T11:00:00', tzid: TZ } });
  });

  it('does not lift when the finger moves first (a scroll) or when it is lifted early', () => {
    setup();
    touch('pointerDown', block(/^Gym, /), 5, 10);
    touch('pointerMove', block(/^Gym, /), 5, 40);
    act(() => void vi.advanceTimersByTime(LIFT_AFTER_MS + 10));
    expect(screen.queryByTestId('move-slot')).toBeNull();
    touch('pointerDown', block(/^Gym, /), 5, 10);
    touch('pointerUp', block(/^Gym, /), 5, 10);
    act(() => void vi.advanceTimersByTime(LIFT_AFTER_MS + 10));
    expect(screen.queryByTestId('move-slot')).toBeNull();
    expect(patch).not.toHaveBeenCalled();
  });

  it('puts the block back on Escape', () => {
    setup();
    touch('pointerDown', block(/^Gym, /), 5, 10);
    act(() => void vi.advanceTimersByTime(LIFT_AFTER_MS + 10));
    act(() => {
      window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }));
    });
    expect(screen.queryByTestId('move-slot')).toBeNull();
    touch('pointerUp', window, 5, 500);
    expect(patch).not.toHaveBeenCalled();
  });
});

describe('what cannot be dragged', () => {
  it('has no edge and is not draggable when the event is read-only, in a computed calendar, all-day or still waiting for the server', () => {
    const gym = week.instances.find((i) => i.summary === 'Gym') as Instance;
    // Each at its own hour: five events starting together would fold into a "+N" block.
    const hour = (h: number) => ({ start: `2026-11-12T${String(h).padStart(2, '0')}:00:00+01:00`, end: `2026-11-12T${String(h).padStart(2, '0')}:45:00+01:00` });
    const listed: Instance[] = [
      { ...gym, ...hour(8), key: 'ro', summary: 'Read only', readOnly: true },
      { ...gym, ...hour(10), key: 'lvl', summary: 'Titles only', level: 'titles' },
      { ...gym, ...hour(12), key: 'meal', summary: 'Dinner', collection: 'c0l1m3als000001' },
      { ...gym, ...hour(14), key: 'tmp', summary: 'Waiting', object: 'tmp-abcdefgh' },
      { ...gym, ...hour(16), key: 'ok', summary: 'Free' },
    ];
    setup(listed);
    for (const name of ['Read only', 'Titles only', 'Dinner', 'Waiting']) {
      const el = block(new RegExp(`^${name}, `));
      expect(el).toHaveAttribute('draggable', 'false');
      expect(within(el).queryByTestId('resize-handle')).toBeNull();
    }
    expect(block(/^Free, /)).toHaveAttribute('draggable', 'true');
    expect(within(block(/^Free, /)).getByTestId('resize-handle')).toBeInTheDocument();
  });
});

describe('a drop-off or pick-up of the care plan', () => {
  const football = week.instances.find((i) => i.summary === 'Football') as Instance;
  const pickUpTim: Instance = { ...football, summary: 'Pick up Tim', plan: { children: ['s'], legs: ['x:h:2026-11-11'] }, handoff: 'pick' };
  const others = week.instances.filter((i) => i.key !== football.key);

  it('stays on its day: another day’s column shows no slot and a drop there writes nothing', () => {
    setup([...others, pickUpTim]);
    pickUp(handoff(/^Pick up Tim, /));
    dragEvent('dragOver', column('2026-11-12'), px(17 * 60) + 10);
    expect(screen.queryByTestId('move-slot')).toBeNull();
    dragEvent('drop', column('2026-11-12'), px(17 * 60) + 10);
    expect(patch).not.toHaveBeenCalled();
    expect(screen.queryByRole('dialog', { name: 'Apply the change to' })).toBeNull();
  });

  it('moves that occurrence on its day without asking where the change goes', () => {
    setup([...others, pickUpTim]);
    pickUp(handoff(/^Pick up Tim, /));
    dragEvent('dragOver', column('2026-11-11'), px(17 * 60) + 10);
    dragEvent('drop', column('2026-11-11'), px(17 * 60) + 10);
    expect(screen.queryByRole('dialog', { name: 'Apply the change to' })).toBeNull();
    expect(patch).toHaveBeenCalledWith('0bj3ct00000f001', expect.objectContaining({ scope: 'occurrence', recurrenceId: '2026-11-11T16:45:00+01:00' }));
  });

  it('has no handles for a kid or a helper (the server answers it read-only)', () => {
    setup([...others, { ...pickUpTim, readOnly: true }]);
    expect(handoff(/^Pick up Tim, /)).toHaveAttribute('draggable', 'false');
  });
});
