/**
 * @file YearView.test.tsx
 * @description The year on a phone: one month to a row so each day button is at least 44 px (the phone's tap size), and a day press opens that day.
 */
import { describe, expect, it, vi } from 'vitest';
import { fireEvent, render, screen } from '@testing-library/react';
import { registerHarbourIcons } from '@/icons/harbourIcons';
import { DEFAULT_TOGGLES } from '@/lib/calendarFilter';
import { YearView } from './YearView';

vi.mock('./useYearData', () => ({
  useYearData: () => ({ counts: new Map<string, number>([['2026-11-10', 2]]), holidays: new Map(), birthdays: new Map(), loading: false }),
}));
registerHarbourIcons();

describe('YearView on a phone', () => {
  it('lays the months one to a row with day buttons of at least 44 px', () => {
    const onDay = vi.fn();
    render(<YearView anchor="2026-11-10" today="2026-11-10" tz="Europe/Amsterdam" firstDay={1} collections={[]} toggles={DEFAULT_TOGGLES} onDay={onDay} onFocusDay={vi.fn()} />);
    const grid = screen.getByTestId('year-view');
    expect(grid.className).toContain('grid-cols-1');
    expect(grid.className).not.toContain(' grid-cols-2');
    const day = screen.getAllByRole('gridcell')[0];
    expect(day?.className).toContain('max-md:h-11');
    fireEvent.click(screen.getByRole('gridcell', { name: /Tuesday 10 November/ }));
    expect(onDay).toHaveBeenCalledWith('2026-11-10');
  });
});
