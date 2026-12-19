/**
 * @file DragPopover.test.tsx
 * @description The popover's all-day form: the days in words, no hours or free and busy, Save writes a date start and an exclusive date end, and More options carries the last day to the full panel. Its hours: a slot dragged to the bottom of the day ends at 00:00 the next day (never T24:00) and says so, and a To before From ends the next day.
 * Used by: the test run.
 */
import { fireEvent, render, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { registerHarbourIcons } from '@/icons/harbourIcons';
import { DragPopover } from './DragPopover';

registerHarbourIcons();

function setup(endDay: string) {
  const onSave = vi.fn();
  const onMore = vi.fn();
  render(<DragPopover days={{ day: '2026-11-11', endDay }} people={[]} tz="Europe/Amsterdam" onSave={onSave} onMore={onMore} onClose={vi.fn()} />);
  fireEvent.change(screen.getByLabelText('Title'), { target: { value: 'Camp' } });
  return { onSave, onMore };
}

describe('the all-day form of the drag popover', () => {
  it('saves three days as a date start and the day after the last as the end', () => {
    const { onSave } = setup('2026-11-13');
    expect(screen.getByRole('dialog', { name: 'New event' })).toHaveTextContent('Wed 11 – Fri 13 Nov');
    fireEvent.click(screen.getByRole('button', { name: /^Save/ }));
    expect(onSave).toHaveBeenCalledWith({ summary: 'Camp', start: { date: '2026-11-11' }, end: { date: '2026-11-14' } });
  });

  it('saves one day with the next day as its end', () => {
    const { onSave } = setup('2026-11-11');
    fireEvent.click(screen.getByRole('button', { name: /^Save/ }));
    expect(onSave).toHaveBeenCalledWith({ summary: 'Camp', start: { date: '2026-11-11' }, end: { date: '2026-11-12' } });
  });

  it('hands the days to the full panel with All day on', () => {
    const { onMore } = setup('2026-11-13');
    fireEvent.click(screen.getByRole('button', { name: 'More options' }));
    expect(onMore).toHaveBeenCalledWith({ title: 'Camp', day: '2026-11-11', endDay: '2026-11-13', from: null, to: null, for: [], location: '', rrule: '', calendar: 'personal' });
  });
});

describe('the hours of the drag popover', () => {
  function slot(from: number, to: number) {
    const onSave = vi.fn();
    const onMore = vi.fn();
    render(<DragPopover slot={{ day: '2026-11-11', from, to }} people={[]} tz="Europe/Amsterdam" onSave={onSave} onMore={onMore} onClose={vi.fn()} />);
    fireEvent.change(screen.getByLabelText('Title'), { target: { value: 'Late' } });
    return { onSave, onMore };
  }

  it('ends a slot dragged to the bottom of the day at 00:00 the next day, and says so', () => {
    const { onSave, onMore } = slot(23 * 60, 1440);
    expect(screen.getByLabelText('To')).toHaveValue('00:00');
    expect(screen.getByTestId('next-day')).toHaveTextContent('next day');
    fireEvent.click(screen.getByRole('button', { name: /^Save/ }));
    expect(onSave).toHaveBeenCalledWith({ summary: 'Late', start: { dateTime: '2026-11-11T23:00:00', tzid: 'Europe/Amsterdam' }, end: { dateTime: '2026-11-12T00:00:00', tzid: 'Europe/Amsterdam' } });
    fireEvent.click(screen.getByRole('button', { name: 'More options' }));
    expect(onMore).toHaveBeenCalledWith(expect.objectContaining({ from: 23 * 60, to: 1440 }));
  });

  it('takes a To before From as the next day: a night shift', () => {
    const { onSave } = slot(22 * 60, 23 * 60);
    expect(screen.queryByTestId('next-day')).toBeNull();
    const to = screen.getByLabelText('To');
    fireEvent.change(to, { target: { value: '06:00' } });
    fireEvent.blur(to);
    expect(screen.getByTestId('next-day')).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: /^Save/ }));
    expect(onSave).toHaveBeenCalledWith(expect.objectContaining({ end: { dateTime: '2026-11-12T06:00:00', tzid: 'Europe/Amsterdam' } }));
  });
});
