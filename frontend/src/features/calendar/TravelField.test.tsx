/**
 * @file TravelField.test.tsx
 * @description The Travel time choice: its choices, "Leave 08:10" under it, a value from a phone kept in the list, and the change it reports; and the hatched lead-in's size.
 */
import { describe, expect, it, vi } from 'vitest';
import { fireEvent, render, screen } from '@testing-library/react';
import type { Instance } from '@/api/davTypes';
import { TravelField } from './TravelField';
import { leadsInto } from '@/lib/travel';
import { TravelLeadIn, TravelLeadOver } from './TravelLeadIn';
import { layoutDay } from './layout';

describe('TravelField', () => {
  it('lists none to 1 h 30, says when to leave and reports a change', () => {
    const onChange = vi.fn();
    render(<TravelField value={45} start="08:55" onChange={onChange} />);
    expect(screen.getByTestId('leave-words').textContent).toBe('Leave 08:10');
    fireEvent.click(screen.getByRole('combobox', { name: 'Travel time' }));
    expect(screen.getAllByRole('option').map((o) => o.textContent)).toEqual(['None', '15 min', '30 min', '45 min', '1 h', '1 h 30']);
    fireEvent.click(screen.getByRole('option', { name: '1 h 30' }));
    expect(onChange).toHaveBeenCalledWith(90);
  });

  it('keeps a phone’s odd value in the list and says nothing for none', () => {
    const { rerender } = render(<TravelField value={20} start="09:00" onChange={() => undefined} />);
    fireEvent.click(screen.getByRole('combobox', { name: 'Travel time' }));
    expect(screen.getAllByRole('option').map((o) => o.textContent)).toContain('20 min');
    rerender(<TravelField value={0} start="09:00" onChange={() => undefined} />);
    expect(screen.queryByTestId('leave-words')).toBeNull();
  });
});

describe('TravelLeadIn', () => {
  const at = (travel?: number) => ({ key: 'k', summary: 'Dentist', start: '2026-11-10T09:00:00+01:00', end: '2026-11-10T10:00:00+01:00', allDay: false, hue: 'blue', for: [], ...(travel ? { travel } : {}) }) as unknown as Instance;
  it('draws a strip as tall as the travel above the event', () => {
    const placed = layoutDay([at(60)], '2026-11-10')[0];
    if (!placed) throw new Error('none');
    render(<TravelLeadIn placed={placed} />);
    const strip = screen.getByTestId('travel-lead-in');
    expect(strip.style.height).toBe('50px');
    expect(strip.getAttribute('aria-label')).toBe('Travel 1 h before Dentist');
  });
  it('draws nothing without travel', () => {
    const placed = layoutDay([at()], '2026-11-10')[0];
    if (!placed) throw new Error('none');
    render(<TravelLeadIn placed={placed} />);
    expect(screen.queryByTestId('travel-lead-in')).toBeNull();
  });
});

describe('TravelLeadOver', () => {
  const early = { key: 'early', allDay: false, hue: 'blue', for: [], status: 'confirmed', summary: 'Flight', start: '2026-11-11T00:15:00+01:00', end: '2026-11-11T02:00:00+01:00', travel: 30 } as unknown as Instance;
  it('is found on the day before and drawn at the foot of its column', () => {
    expect(leadsInto([early], '2026-11-10').map((i) => i.key)).toEqual(['early']);
    expect(leadsInto([early], '2026-11-11')).toEqual([]);
    render(<TravelLeadOver instance={early} />);
    const strip = screen.getByTestId('travel-lead-over');
    expect(strip.style.top).toBe('1187.5px');
    expect(strip.getAttribute('aria-label')).toBe('Travel 30 min before Flight, the next day');
  });
});
