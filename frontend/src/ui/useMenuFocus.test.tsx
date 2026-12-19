/**
 * @file useMenuFocus.test.tsx
 * @description The menu button's keys (WAI-ARIA): opening puts the focus on the first item (ArrowUp on the button: the last), the arrows move and wrap, Home and End go to the ends, Escape closes and gives the focus back to the button (and marks the key handled), choosing an item gives it back too, and an item swapped for a field keeps the focus in the menu.
 */
import { act, fireEvent, render, screen } from '@testing-library/react';
import { useRef, useState } from 'react';
import { describe, expect, it, vi } from 'vitest';
import { useMenuFocus } from './useMenuFocus';

function Menu({ onEscape }: { onEscape?: (handled: boolean) => void }) {
  const [open, setOpen] = useState(false);
  const [picking, setPicking] = useState(false);
  const box = useRef<HTMLSpanElement>(null);
  useMenuFocus({ open, onOpen: () => setOpen(true), onClose: () => setOpen(false), box });
  return (
    <div onKeyDown={(event) => event.key === 'Escape' && onEscape?.(event.defaultPrevented)}>
      <span ref={box}>
        <button type="button" aria-haspopup="menu" aria-expanded={open} onClick={() => setOpen((o) => !o)}>
          Snooze
        </button>
        {open ? (
          <div role="menu" aria-label="Snooze">
            <button type="button" role="menuitem" onClick={() => setOpen(false)}>
              Tomorrow
            </button>
            <button type="button" role="menuitem" onClick={() => setOpen(false)}>
              Monday
            </button>
            {picking ? (
              <input aria-label="Pick a time" />
            ) : (
              <button type="button" role="menuitem" onClick={() => setPicking(true)}>
                Pick a time…
              </button>
            )}
          </div>
        ) : null}
      </span>
    </div>
  );
}

const button = () => screen.getByRole('button', { name: 'Snooze' });
const item = (name: string) => screen.getByRole('menuitem', { name });

describe('useMenuFocus', () => {
  it('puts the focus on the first item and moves it with the arrows, Home and End', () => {
    render(<Menu />);
    act(() => button().focus());
    fireEvent.click(button());
    expect(item('Tomorrow')).toHaveFocus();
    fireEvent.keyDown(item('Tomorrow'), { key: 'ArrowDown' });
    expect(item('Monday')).toHaveFocus();
    fireEvent.keyDown(item('Monday'), { key: 'End' });
    expect(item('Pick a time…')).toHaveFocus();
    fireEvent.keyDown(item('Pick a time…'), { key: 'ArrowDown' });
    expect(item('Tomorrow')).toHaveFocus();
    fireEvent.keyDown(item('Tomorrow'), { key: 'ArrowUp' });
    expect(item('Pick a time…')).toHaveFocus();
    fireEvent.keyDown(item('Pick a time…'), { key: 'Home' });
    expect(item('Tomorrow')).toHaveFocus();
  });

  it('opens on ArrowUp at the last item and on ArrowDown at the first', () => {
    render(<Menu />);
    act(() => button().focus());
    fireEvent.keyDown(button(), { key: 'ArrowUp' });
    expect(item('Pick a time…')).toHaveFocus();
    fireEvent.keyDown(item('Pick a time…'), { key: 'Escape' });
    fireEvent.keyDown(button(), { key: 'ArrowDown' });
    expect(item('Tomorrow')).toHaveFocus();
  });

  it('closes on Escape with the focus back on the button, and marks the key handled', () => {
    const onEscape = vi.fn();
    render(<Menu onEscape={onEscape} />);
    act(() => button().focus());
    fireEvent.click(button());
    fireEvent.keyDown(item('Tomorrow'), { key: 'Escape' });
    expect(screen.queryByRole('menu')).toBeNull();
    expect(button()).toHaveFocus();
    expect(onEscape).toHaveBeenCalledWith(true);
  });

  it('gives the focus back to the button after a choice', () => {
    render(<Menu />);
    fireEvent.click(button());
    fireEvent.click(item('Monday'));
    expect(screen.queryByRole('menu')).toBeNull();
    expect(button()).toHaveFocus();
  });

  it('keeps the focus in the menu when an item is swapped for a field', async () => {
    render(<Menu />);
    fireEvent.click(button());
    act(() => item('Pick a time…').focus());
    fireEvent.click(item('Pick a time…'));
    await vi.waitFor(() => expect(screen.getByRole('textbox', { name: 'Pick a time' })).toHaveFocus());
  });
});
