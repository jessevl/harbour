/**
 * @file SwipeRow.test.tsx
 * @description The swipe rules: a mostly horizontal drag past the threshold runs the action on its side; a short drag, a vertical drag, a mouse and a disabled row do nothing; the click after a swipe is swallowed.
 */
import { act, fireEvent, render, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { SwipeRow } from './SwipeRow';

function drag(el: Element, from: [number, number], to: [number, number], pointerType = 'touch') {
  const base = { pointerId: 1, isPrimary: true, pointerType };
  fireEvent.pointerDown(el, { ...base, clientX: from[0], clientY: from[1] });
  fireEvent.pointerMove(el, { ...base, clientX: (from[0] + to[0]) / 2, clientY: (from[1] + to[1]) / 2 });
  fireEvent.pointerMove(el, { ...base, clientX: to[0], clientY: to[1] });
  fireEvent.pointerUp(el, { ...base, clientX: to[0], clientY: to[1] });
}

function setup(props: { disabled?: boolean } = {}) {
  const start = vi.fn();
  const end = vi.fn();
  const click = vi.fn();
  render(
    <SwipeRow start={{ label: 'Archive', icon: 'archive', onAct: start }} end={{ label: 'Star', icon: 'star', onAct: end }} {...props}>
      <button type="button" onClick={click}>
        Row
      </button>
    </SwipeRow>,
  );
  return { start, end, click, row: screen.getByRole('button', { name: 'Row' }) };
}

describe('SwipeRow', () => {
  it('commits to the right and to the left', () => {
    const { start, end, row } = setup();
    drag(row, [20, 20], [220, 22]);
    expect(start).toHaveBeenCalledTimes(1);
    drag(row, [220, 20], [20, 22]);
    expect(end).toHaveBeenCalledTimes(1);
  });

  it('decides by where the finger was let go, though the row has not been drawn there yet', () => {
    // On a busy phone the moves and the lift can come before React draws the row again (e2e phone-mail: a swipe right did nothing).
    const { start, end, row } = setup();
    const base = { pointerId: 1, isPrimary: true, pointerType: 'touch' };
    act(() => {
      fireEvent.pointerDown(row, { ...base, clientX: 20, clientY: 20 });
      fireEvent.pointerMove(row, { ...base, clientX: 120, clientY: 21 });
      fireEvent.pointerMove(row, { ...base, clientX: 220, clientY: 22 });
      fireEvent.pointerUp(row, { ...base, clientX: 220, clientY: 22 });
    });
    expect(start).toHaveBeenCalledTimes(1);
    expect(end).not.toHaveBeenCalled();
  });

  it('does nothing for a short drag, a vertical drag or a mouse', () => {
    const { start, end, row } = setup();
    drag(row, [20, 20], [50, 20]);
    drag(row, [20, 20], [60, 200]);
    drag(row, [20, 20], [250, 20], 'mouse');
    expect(start).not.toHaveBeenCalled();
    expect(end).not.toHaveBeenCalled();
  });

  it('swallows the click after a swipe, not a plain tap', () => {
    const { click, row } = setup();
    drag(row, [20, 20], [250, 20]);
    fireEvent.click(row);
    expect(click).not.toHaveBeenCalled();
    fireEvent.pointerDown(row, { pointerId: 2, isPrimary: true, pointerType: 'touch', clientX: 5, clientY: 5 });
    fireEvent.click(row);
    expect(click).toHaveBeenCalledTimes(1);
  });

  it('renders a disabled row untouched', () => {
    const { start, row } = setup({ disabled: true });
    drag(row, [20, 20], [250, 20]);
    expect(start).not.toHaveBeenCalled();
    expect(screen.queryByTestId('swipe-row')).toBeNull();
  });

});
