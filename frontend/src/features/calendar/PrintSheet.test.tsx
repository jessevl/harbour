/**
 * @file PrintSheet.test.tsx
 * @description The printed week and month: a sheet on the body with a day section for each day (7 or 42), events with time, title and initials, no app chrome; the print dialog opens once and, after it, the sheet's body mark and the sheet go; the View menu offers Print only for Week, Lanes, Month and Year.
 */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { act, render, screen } from '@testing-library/react';
import type { Instance } from '@/api/davTypes';
import type { Person } from '@/api/types';
import { daysFrom } from '@/lib/calendarDates';
import { printLabel } from '@/lib/printSheet';
import { PrintSheet } from './PrintSheet';

const people = [{ id: 'j', name: 'Jelle', initial: 'J', hue: 'blue', role: 'adult' }] as unknown as Person[];
const lunch = { key: 'k', summary: 'Lunch', start: '2026-11-10T12:00:00+01:00', end: '2026-11-10T13:00:00+01:00', allDay: false, for: ['j'], lanes: ['j'] } as unknown as Instance;

beforeEach(() => {
  vi.useFakeTimers();
  vi.spyOn(window, 'print').mockImplementation(() => undefined);
});
afterEach(() => {
  vi.useRealTimers();
  vi.restoreAllMocks();
});

describe('PrintSheet', () => {
  it('prints a week as seven days with times, titles and initials, then goes after the dialog', () => {
    const onDone = vi.fn();
    render(<PrintSheet mode="week" days={daysFrom('2026-11-09', 7)} from="2026-11-09" to="2026-11-16" anchor="2026-11-10" instances={[lunch]} people={people} holidays={[]} birthdays={[]} onDone={onDone} />);
    expect(screen.getAllByTestId('print-day')).toHaveLength(7);
    expect(screen.getByRole('heading', { level: 1 }).textContent).toBe('9 to 15 November 2026');
    expect(screen.getByText('Lunch').closest('li')?.textContent).toContain('12:00–13:00');
    expect(screen.getByText('(J)')).toBeInTheDocument();
    expect(document.body.dataset.printing).toBe('calendar');
    act(() => {
      vi.advanceTimersByTime(60);
    });
    expect(window.print).toHaveBeenCalledTimes(1);
    act(() => {
      window.dispatchEvent(new Event('afterprint'));
    });
    expect(onDone).toHaveBeenCalledTimes(1);
    expect(document.body.dataset.printing).toBeUndefined();
  });

  it('prints a month of six weeks titled by its month', () => {
    render(<PrintSheet mode="month" days={daysFrom('2026-10-26', 42)} from="2026-10-26" to="2026-12-07" anchor="2026-11-10" instances={[]} people={people} holidays={[]} birthdays={[]} onDone={vi.fn()} />);
    expect(screen.getAllByTestId('print-day')).toHaveLength(42);
    expect(screen.getByRole('heading', { level: 1 }).textContent).toBe('November 2026');
  });
});

describe('the Print item', () => {
  it('is offered for Week, Lanes, Month and Year only', () => {
    expect(printLabel('week')).toBe('Print the week');
    expect(printLabel('lanes')).toBe('Print the week');
    expect(printLabel('month')).toBe('Print the month');
    expect(printLabel('year')).toBe('Print the month');
    expect(printLabel('day')).toBeNull();
    expect(printLabel('agenda')).toBeNull();
  });
});
