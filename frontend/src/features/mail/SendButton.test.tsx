/**
 * @file SendButton.test.tsx
 * @description Send later's "Pick a time": a day field and a time field (no native control), a press inside the day's popover keeps the menu open, a time too soon is said and not sent, and a time a day or two ahead goes out as an instant.
 */
import { describe, expect, it, vi } from 'vitest';
import { fireEvent, render, screen } from '@testing-library/react';
import { addDays, nowIn } from '@/lib/calendarDates';
import { pickDay, typeTime } from '@/test/pickers';
import { registerHarbourIcons } from '@/icons/harbourIcons';
import { SendButton } from './SendButton';

registerHarbourIcons();
const TZ = 'Europe/Amsterdam';

function openPicker() {
  const onSend = vi.fn();
  render(<SendButton tz={TZ} disabled={false} onSend={onSend} />);
  fireEvent.click(screen.getByRole('button', { name: 'Send later' }));
  fireEvent.click(screen.getByRole('menuitem', { name: 'Pick a time…' }));
  return onSend;
}

describe('SendButton, Pick a time', () => {
  it('shows a day field and a time field, not a native datetime-local input', () => {
    openPicker();
    expect(document.querySelector('input[type="datetime-local"]')).toBeNull();
    expect(screen.getByRole('group', { name: 'Pick a time' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /^Day/ })).toBeInTheDocument();
    expect(screen.getByLabelText('Time')).toBeInTheDocument();
  });

  it('schedules a time two days ahead as an instant, keeping the menu open while the day is picked', () => {
    const onSend = openPicker();
    pickDay('Day', addDays(nowIn(TZ).date, 2));
    expect(screen.getByRole('menu', { name: 'Send later' })).toBeInTheDocument();
    typeTime('Time', '07:30');
    fireEvent.click(screen.getByRole('button', { name: 'Send then' }));
    expect(onSend).toHaveBeenCalledTimes(1);
    expect(onSend.mock.calls[0]?.[0]).toMatchObject({ at: expect.stringMatching(/T07:30:00\+0[12]:00$/) as string });
  });

  it('says so when no time is picked', () => {
    const onSend = openPicker();
    fireEvent.click(screen.getByRole('button', { name: 'Send then' }));
    expect(screen.getByRole('alert')).toHaveTextContent('Pick a time at least a minute ahead');
    expect(onSend).not.toHaveBeenCalled();
  });
});

describe('SendButton, headings and focus', () => {
  it('heads the first group "Send later" and the second "Remind me if no reply in"', () => {
    render(<SendButton tz={TZ} disabled={false} onSend={vi.fn()} />);
    fireEvent.click(screen.getByRole('button', { name: 'Send later' }));
    const menu = screen.getByRole('menu', { name: 'Send later' });
    expect(menu).toHaveTextContent(/^Send later/);
    expect(menu).toHaveTextContent('Remind me if no reply in');
  });

  it('gives the focus back to the editor after a choice, so Ctrl+Enter sends', () => {
    vi.useFakeTimers();
    render(
      <div>
        <div contentEditable suppressContentEditableWarning aria-label="Message" role="textbox" tabIndex={0} />
        <SendButton tz={TZ} disabled={false} onSend={vi.fn()} />
      </div>,
    );
    fireEvent.click(screen.getByRole('button', { name: 'Send later' }));
    fireEvent.click(screen.getAllByRole('menuitem')[0] as HTMLElement);
    vi.runAllTimers();
    expect(document.activeElement).toBe(screen.getByRole('textbox', { name: 'Message' }));
    vi.useRealTimers();
  });
});
