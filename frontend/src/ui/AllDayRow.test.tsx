/**
 * @file AllDayRow.test.tsx
 * @description The all-day row's quick add: a press and release on the empty part of a cell makes one day, a drag across cells makes the days between (whichever way it is dragged), a finger or a press on an event does nothing, and the ghost says the days.
 * Used by: the test run.
 */
import { act, createEvent, fireEvent, render, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { daysFrom } from '@/lib/calendarDates';
import { AllDayRow } from './AllDayRow';

const days = daysFrom('2026-11-09', 7);
const cell = (day: string) => document.querySelector<HTMLElement>(`[data-allday-day="${day}"]`) as HTMLElement;

function setup(extra: { ghost?: { day: string; endDay: string } } = {}) {
  const onPick = vi.fn();
  const onOpen = vi.fn();
  const items = new Map([['2026-11-10', [{ key: 'e', label: 'Sports day', onOpen }]]]);
  render(<AllDayRow days={days} items={items} columns="52px repeat(7, minmax(0, 1fr))" onPick={onPick} {...extra} />);
  return { onPick, onOpen };
}

const press = (el: Element, pointerType = 'mouse') => {
  const event = createEvent.pointerDown(el, { pointerId: 1, button: 0 });
  Object.defineProperty(event, 'pointerType', { value: pointerType });
  fireEvent(el, event);
};

describe('the all-day row’s quick add', () => {
  it('makes one day from a click on an empty cell', () => {
    const { onPick } = setup();
    press(cell('2026-11-11'));
    expect(screen.getByTestId('drag-ghost')).toHaveTextContent('Wed 11 Nov');
    act(() => void fireEvent.pointerUp(window));
    expect(onPick).toHaveBeenLastCalledWith({ day: '2026-11-11', endDay: '2026-11-11' });
  });

  it('makes the days between from a drag, in either direction', () => {
    const { onPick } = setup();
    press(cell('2026-11-13'));
    fireEvent.pointerMove(cell('2026-11-12'));
    fireEvent.pointerMove(cell('2026-11-11'));
    expect(screen.getByTestId('drag-ghost')).toHaveTextContent('Wed 11 – Fri 13 Nov');
    act(() => void fireEvent.pointerUp(window));
    expect(onPick).toHaveBeenLastCalledWith({ day: '2026-11-11', endDay: '2026-11-13' });
  });

  it('does nothing for a finger, and a press on an event only opens it', () => {
    const { onPick, onOpen } = setup();
    press(cell('2026-11-11'), 'touch');
    fireEvent.pointerUp(window);
    press(screen.getByRole('button', { name: 'Sports day' }));
    fireEvent.pointerUp(window);
    fireEvent.click(screen.getByRole('button', { name: 'Sports day' }));
    expect(onPick).not.toHaveBeenCalled();
    expect(onOpen).toHaveBeenCalledTimes(1);
    expect(screen.queryByTestId('drag-ghost')).toBeNull();
  });

  it('keeps showing the days once they are chosen', () => {
    setup({ ghost: { day: '2026-11-09', endDay: '2026-11-10' } });
    expect(screen.getByTestId('drag-ghost')).toHaveTextContent('Mon 9 – Tue 10 Nov');
  });
});
