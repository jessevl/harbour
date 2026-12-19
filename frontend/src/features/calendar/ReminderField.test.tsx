/**
 * @file ReminderField.test.tsx
 * @description The Reminders row of the event panels: one choice for each reminder, Remove and Add a reminder, a reminder another app set shown in words in its choice, an absolute one shown and kept, and the line that says what the calendar will give a new event.
 */
import { fireEvent, render, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import type { Reminder } from '@/api/davTypes';
import { ReminderField } from './ReminderField';

const r = (trigger: string, id = 'a', related: Reminder['related'] = 'start'): Reminder => ({ id, trigger, related });

describe('ReminderField', () => {
  it('adds the calendar default first and removes a reminder', () => {
    const onChange = vi.fn();
    const { rerender } = render(<ReminderField value={[]} onChange={onChange} allDay={false} preferred="-PT15M" />);
    fireEvent.click(screen.getByRole('button', { name: 'Add a reminder' }));
    expect(onChange.mock.calls[0]?.[0]).toMatchObject([{ trigger: '-PT15M', related: 'start' }]);
    expect(onChange.mock.calls[0]?.[0][0].id).not.toBe('');

    rerender(<ReminderField value={[r('-PT15M', 'x'), r('-P1D', 'y')]} onChange={onChange} allDay={false} />);
    fireEvent.click(screen.getByRole('button', { name: 'Remove reminder 1' }));
    expect(onChange).toHaveBeenLastCalledWith([r('-P1D', 'y')]);
  });

  it('shows what another app set in words and keeps an absolute reminder as it is', () => {
    render(<ReminderField value={[r('-PT45M', 'p'), r('2026-11-12T07:00:00Z', 'q')]} onChange={vi.fn()} allDay={false} />);
    expect(screen.getByText('45 minutes before')).toBeInTheDocument();
    expect(screen.getByText('At a set time')).toBeInTheDocument();
    expect(screen.getAllByRole('button', { name: /Remove reminder/ })).toHaveLength(2);
  });

  it('offers the all-day choices for an all-day event', () => {
    render(<ReminderField value={[r('-PT15H')]} onChange={vi.fn()} allDay />);
    expect(screen.getByText('The day before at 09:00')).toBeInTheDocument();
  });

  it('says what the calendar will give a new event', () => {
    render(<ReminderField value={[]} onChange={vi.fn()} allDay={false} inherit="15 minutes before" />);
    expect(screen.getByTestId('reminder-default')).toHaveTextContent('Calendar default: 15 minutes before');
  });
});
