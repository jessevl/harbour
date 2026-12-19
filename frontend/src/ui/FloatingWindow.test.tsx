/**
 * @file FloatingWindow.test.tsx
 * @description The floating window's keys and focus: Escape minimises it and gives the focus back to what opened it (the Restore button when that is gone), an Escape something inside took (a menu, a field) or an open popup inside leaves it open, Restore puts the focus back where it was in the content, and closing gives the focus back to what opened it.
 */
import { act, fireEvent, render, screen } from '@testing-library/react';
import { useState } from 'react';
import { describe, expect, it } from 'vitest';
import { FloatingWindow } from './FloatingWindow';

function Harness({ inside }: { inside?: React.ReactNode }) {
  const [open, setOpen] = useState(false);
  const [minimised, setMinimised] = useState(false);
  return (
    <>
      <button type="button" onClick={() => setOpen(true)}>
        New mail
      </button>
      {open ? (
        <FloatingWindow title="New message" minimised={minimised} onMinimise={() => setMinimised((m) => !m)} onExpand={() => undefined} onClose={() => setOpen(false)}>
          <input aria-label="To" autoFocus />
          <input aria-label="Subject" />
          {inside}
        </FloatingWindow>
      ) : null}
    </>
  );
}

function openWindow(inside?: React.ReactNode) {
  render(<Harness inside={inside} />);
  const opener = screen.getByRole('button', { name: 'New mail' });
  act(() => opener.focus());
  fireEvent.click(opener);
  return opener;
}

describe('FloatingWindow', () => {
  it('minimises on Escape and gives the focus back to what opened it', () => {
    const opener = openWindow();
    expect(screen.getByRole('textbox', { name: 'To' })).toHaveFocus();
    fireEvent.keyDown(screen.getByRole('textbox', { name: 'To' }), { key: 'Escape' });
    expect(screen.getByTestId('floating-window')).toHaveAttribute('data-minimised', 'true');
    expect(opener).toHaveFocus();
  });

  it('restores with the focus where it was', () => {
    openWindow();
    const subject = screen.getByRole('textbox', { name: 'Subject' });
    act(() => subject.focus());
    fireEvent.click(screen.getByRole('button', { name: 'Minimise' }));
    fireEvent.click(screen.getByRole('button', { name: 'Restore' }));
    expect(screen.getByTestId('floating-window')).toHaveAttribute('data-minimised', 'false');
    expect(subject).toHaveFocus();
  });

  it('leaves an Escape that something inside took, or that an open popup needs', () => {
    openWindow(
      <>
        <input aria-label="Link" onKeyDown={(event) => event.key === 'Escape' && event.preventDefault()} />
        <button type="button" aria-haspopup="dialog" aria-expanded="false">
          Free times
        </button>
      </>,
    );
    fireEvent.keyDown(screen.getByRole('textbox', { name: 'Link' }), { key: 'Escape' });
    expect(screen.getByTestId('floating-window')).toHaveAttribute('data-minimised', 'false');
    screen.getByRole('button', { name: 'Free times' }).setAttribute('aria-expanded', 'true');
    fireEvent.keyDown(screen.getByRole('textbox', { name: 'To' }), { key: 'Escape' });
    expect(screen.getByTestId('floating-window')).toHaveAttribute('data-minimised', 'false');
  });

  it('gives the focus back to what opened it on Close', () => {
    const opener = openWindow();
    const close = screen.getByRole('button', { name: 'Close' });
    act(() => close.focus());
    fireEvent.click(close);
    expect(screen.queryByTestId('floating-window')).toBeNull();
    expect(opener).toHaveFocus();
  });
});
