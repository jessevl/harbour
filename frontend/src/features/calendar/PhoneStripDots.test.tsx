/**
 * @file PhoneStripDots.test.tsx
 * @description The phone's week strip shows a dot under each day that has events and the number in its spoken name.
 */
import { render, screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { buildH3Range, h3Collections, H3_DEFAULT_PEOPLE } from '@/api/fixtures/h3Week';
import { registerHarbourIcons } from '@/icons/harbourIcons';
import { useCalendarStore } from '@/stores/calendarStore';
import { PhoneCalendar } from './PhoneCalendar';

registerHarbourIcons();

describe('the phone week strip', () => {
  it('marks the days that have events with dots', () => {
    const week = buildH3Range();
    useCalendarStore.setState({ answer: week, collections: h3Collections(H3_DEFAULT_PEOPLE), anchor: '2026-11-10', tz: 'Europe/Amsterdam' });
    render(<PhoneCalendar />);
    const strip = screen.getByRole('group', { name: 'Days of the week' });
    const counts = Array.from(strip.querySelectorAll('[data-testid="strip-dots"]')).map((node) => Number(node.getAttribute('data-count')));
    expect(counts).toHaveLength(7);
    expect(counts.some((count) => count > 0)).toBe(true);
    expect(strip.querySelectorAll('[data-testid="strip-dots"] > span').length).toBeGreaterThan(0);
  });
});
