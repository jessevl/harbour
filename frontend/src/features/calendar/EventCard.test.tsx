/**
 * @file EventCard.test.tsx
 * @description The anchored event card: focus goes into it when it opens, a press outside closes it (not a press inside, on a menu it opened, or on an event block, whose own click decides), the Close button asks for focus to go back to the block, and it is placed beside the block's box.
 */
import { createRef } from 'react';
import { fireEvent, render, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { registerHarbourIcons } from '@/icons/harbourIcons';
import { EventCard } from './EventCard';

registerHarbourIcons();

class FakeObserver {
  observe() {}
  disconnect() {}
  unobserve() {}
}

function setup() {
  vi.stubGlobal('ResizeObserver', FakeObserver);
  const onClose = vi.fn();
  const scroller = createRef<HTMLDivElement>();
  render(
    <div>
      <div ref={scroller} data-testid="grid">
        <div data-testid="event-block" data-key="k1" />
      </div>
      <div role="listbox" data-testid="menu" />
      <button type="button">outside</button>
      <EventCard eventKey="k1" scroller={scroller} label="Football" onClose={onClose}>
        <button type="button">inside</button>
      </EventCard>
    </div>,
  );
  return onClose;
}

describe('EventCard', () => {
  it('is a group named for the event (not a dialog: the calendar keys must work), and focus is in it', () => {
    setup();
    const card = screen.getByRole('group', { name: 'Event: Football' });
    expect(card).toHaveFocus();
    expect(card).toHaveStyle({ width: '360px' });
  });

  it('closes on a press outside, but not inside, on a menu it opened, or on a block', () => {
    const onClose = setup();
    fireEvent.pointerDown(screen.getByText('inside'));
    fireEvent.pointerDown(screen.getByTestId('menu'));
    fireEvent.pointerDown(screen.getByTestId('event-block'));
    expect(onClose).not.toHaveBeenCalled();
    fireEvent.pointerDown(screen.getByText('outside'));
    expect(onClose).toHaveBeenCalledWith(false);
  });

  it('closes with Close and asks for focus to go back to the block', () => {
    const onClose = setup();
    fireEvent.click(screen.getByRole('button', { name: 'Close' }));
    expect(onClose).toHaveBeenCalledWith(true);
  });
});
