/**
 * @file useCalendarTools.test.tsx
 * @description The calendar's bar tools: one period group (previous, title, next, Today), a view menu with an icon for each view and a check on the current one, New event, and no event search.
 */
import { fireEvent, render, renderHook, screen, within } from '@testing-library/react';

import { describe, expect, it, vi } from 'vitest';
import { registerHarbourIcons } from '@/icons/harbourIcons';
import { useCalendarTools } from './useCalendarTools';

registerHarbourIcons();

function setup(view: 'week' | 'month' = 'week') {
  const handlers = { onView: vi.fn(), onPrev: vi.fn(), onNext: vi.fn(), onToday: vi.fn(), onNew: vi.fn() };
  const { result } = renderHook(() => useCalendarTools({ view, period: view, titles: ['9 – 15 Nov 2026'], ...handlers }));
  render(<>{result.current.map((tool) => <div key={tool.id}>{tool.node}</div>)}</>);
  return handlers;
}

describe('useCalendarTools', () => {
  it('has the period group, the view menu and New event, and no search field', () => {
    setup();
    const group = screen.getByRole('group', { name: 'Period' });
    expect(within(group).getByText('9 – 15 Nov 2026')).toBeInTheDocument();
    expect(within(group).getByRole('button', { name: 'Previous week' })).toBeInTheDocument();
    expect(within(group).getByRole('button', { name: 'Next week' })).toBeInTheDocument();
    expect(within(group).getByRole('button', { name: 'Today' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'View: Week' })).toHaveAttribute('aria-haspopup', 'menu');
    expect(screen.getByRole('button', { name: 'New event' })).toBeInTheDocument();
    expect(screen.queryByRole('searchbox')).toBeNull();
  });

  it('runs previous, next and Today', () => {
    const h = setup();
    fireEvent.click(screen.getByRole('button', { name: 'Previous week' }));
    fireEvent.click(screen.getByRole('button', { name: 'Next week' }));
    fireEvent.click(screen.getByRole('button', { name: 'Today' }));
    expect([h.onPrev, h.onNext, h.onToday].map((f) => f.mock.calls.length)).toEqual([1, 1, 1]);
  });

  it('lists the six views in a menu, the current one checked, and switches on a choice', () => {
    const h = setup('month');
    fireEvent.click(screen.getByRole('button', { name: 'View: Month' }));
    const menu = screen.getByRole('menu');
    expect(within(menu).getAllByRole('menuitemradio').map((i) => i.textContent)).toEqual(['Day', 'Week', 'Month', 'Lanes', 'Year', 'Agenda']);
    expect(within(menu).getByRole('menuitemradio', { name: 'Month' })).toHaveAttribute('aria-checked', 'true');
    fireEvent.click(within(menu).getByRole('menuitemradio', { name: 'Agenda' }));
    expect(h.onView).toHaveBeenCalledWith('agenda');
  });
});
