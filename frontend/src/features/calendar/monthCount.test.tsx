/**
 * @file monthCount.test.tsx
 * @description The month's count by a day's number: the desktop month's numeral and the phone's month count a day's events only, never its care handoffs (which keep their own glyph), and say it in words; a day with handoffs and no events shows no count.
 */
import { render, screen, within } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import type { Instance } from '@/api/davTypes';
import { buildH3Range, h3Collections, H3_DEFAULT_PEOPLE } from '@/api/fixtures/h3Week';
import { registerHarbourIcons } from '@/icons/harbourIcons';
import { eventLooks } from './looks';
import { MonthView } from './MonthView';
import { PhoneMonth } from './PhoneMonth';

registerHarbourIcons();
const collections = h3Collections(H3_DEFAULT_PEOPLE);
const looks = eventLooks(buildH3Range(H3_DEFAULT_PEOPLE).instances, collections, H3_DEFAULT_PEOPLE.jelle);
const collection = collections[0]?.id ?? 'c';

const at = (key: string, day: string, extra: Partial<Instance> = {}): Instance => ({ key, object: key, collection, start: `${day}T09:00:00+01:00`, end: `${day}T10:00:00+01:00`, allDay: false, summary: key, for: [], ...extra }) as Instance;
// Tuesday: two events and two handoffs. Wednesday: a handoff only.
const instances = [at('dentist', '2026-11-10'), at('football', '2026-11-10'), at('drop', '2026-11-10', { handoff: 'drop' }), at('pick', '2026-11-10', { handoff: 'pick' }), at('drop2', '2026-11-11', { handoff: 'drop' })];

describe('the day count', () => {
  it('counts events, not care handoffs, in the desktop month', () => {
    render(<MonthView anchor="2026-11-10" instances={instances} birthdays={[]} people={[]} today="2026-11-20" onOpen={vi.fn()} onDay={vi.fn()} looks={looks} collections={collections} />);
    const tuesday = document.querySelector('[data-day="2026-11-10"]') as HTMLElement;
    expect(within(tuesday).getByTestId('day-count')).toHaveTextContent('2');
    expect(within(tuesday).getByTestId('day-count')).toHaveAttribute('title', '2 events');
    expect(within(document.querySelector('[data-day="2026-11-11"]') as HTMLElement).queryByTestId('day-count')).toBeNull();
  });

  it('counts events, not care handoffs, in the phone’s month', () => {
    render(<PhoneMonth anchor="2026-11-10" instances={instances} today="2026-11-20" onDay={vi.fn()} />);
    expect(screen.getByRole('button', { name: 'Tuesday 10 November, 2 events, open the day' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Wednesday 11 November, open the day' })).toBeInTheDocument();
  });
});
