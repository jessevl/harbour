/**
 * @file NewEventPanel.test.tsx
 * @description The new-event panel with an end on the next day: a slot that reached the bottom of the day shows a day and a time for each end and creates an end at 00:00 the next day (never T24:00), and a To set before From in the one-day rows ends the next day.
 */
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import type { EventDraft } from '@/stores/calendarStore';
import { registerHarbourIcons } from '@/icons/harbourIcons';
import { NewEventPanel } from './NewEventPanel';

vi.mock('@/sync/dav/windows', () => ({ loadWindow: vi.fn(async () => ({ answer: { instances: [] } })) }));
registerHarbourIcons();

const draft = (over: Partial<EventDraft>): EventDraft => ({ title: 'Night shift', day: '2026-11-11', from: 22 * 60, to: 23 * 60, for: [], location: '', rrule: '', calendar: 'family', ...over });

function show(start: EventDraft) {
  const onCreate = vi.fn();
  const onChange = vi.fn();
  const view = render(<NewEventPanel draft={start} people={[]} tz="Europe/Amsterdam" onChange={onChange} onCreate={onCreate} onClose={vi.fn()} />);
  return { onCreate, onChange, view };
}

describe('a new event that ends on the next day', () => {
  it('shows a slot to the bottom of the day as ending at 00:00 the next day, and creates that', () => {
    const { onCreate } = show(draft({ from: 23 * 60, to: 1440 }));
    expect(screen.getByRole('group', { name: 'Starts' })).toBeInTheDocument();
    expect(screen.getByRole('group', { name: 'Ends' })).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: 'Create event' }));
    expect(onCreate).toHaveBeenCalledWith(expect.objectContaining({ start: { dateTime: '2026-11-11T23:00:00', tzid: 'Europe/Amsterdam' }, end: { dateTime: '2026-11-12T00:00:00', tzid: 'Europe/Amsterdam' } }), 'family');
  });

  it('takes a To before From as the next day', () => {
    const { onChange } = show(draft({}));
    const to = screen.getByLabelText('To');
    fireEvent.change(to, { target: { value: '06:00' } });
    fireEvent.blur(to);
    expect(onChange).toHaveBeenCalledWith(expect.objectContaining({ day: '2026-11-11', from: 22 * 60, to: 30 * 60 }));
  });
});

describe('a new event with a zone and travel time', () => {
  it('writes the typed times as the chosen zone\'s own clock (15:00 New York is 15:00 TZID, 21:00 here) and the travel minutes', () => {
    const { onCreate } = show(draft({ from: 15 * 60, to: 16 * 60, zone: 'America/New_York', travel: 45 }));
    fireEvent.click(screen.getByRole('button', { name: /^More/ }));
    expect(screen.getByTestId('zone-row')).toHaveTextContent('15:00 New York · 21:00 here');
    expect(screen.getByTestId('leave-words')).toHaveTextContent('Leave 14:15');
    fireEvent.click(screen.getByRole('button', { name: 'Create event' }));
    expect(onCreate).toHaveBeenCalledWith(expect.objectContaining({ start: { dateTime: '2026-11-11T15:00:00', tzid: 'America/New_York' }, end: { dateTime: '2026-11-11T16:00:00', tzid: 'America/New_York' }, travel: 45 }), 'family');
  });

  it('offers the travel choices and puts the choice in the draft; none writes nothing', () => {
    const { onChange, onCreate } = show(draft({}));
    fireEvent.click(screen.getByRole('button', { name: /^More/ }));
    fireEvent.click(screen.getByRole('combobox', { name: 'Travel time' }));
    fireEvent.click(screen.getByRole('option', { name: '30 min' }));
    expect(onChange).toHaveBeenCalledWith(expect.objectContaining({ travel: 30 }));
    fireEvent.click(screen.getByRole('button', { name: 'Create event' }));
    expect(onCreate.mock.calls[0]?.[0]).not.toHaveProperty('travel');
  });
});

describe('a new event with guests', () => {
  it('has a Guests field and creates the event with the guests it was given as invited', () => {
    const { onCreate } = show(draft({ from: 15 * 60, to: 16 * 60, guests: [{ email: 'priya@example.org', name: 'Priya' }] }));
    expect(screen.getByTestId('new-guests')).toHaveTextContent('Priya');
    fireEvent.click(screen.getByRole('button', { name: 'Create event' }));
    expect(onCreate).toHaveBeenCalledWith(expect.objectContaining({ attendees: [{ email: 'priya@example.org', name: 'Priya', partstat: 'needs-action', role: 'req-participant' }] }), 'family');
  });
});

describe('the calendar an event goes on', () => {
  it('says which calendar it is before saving', () => {
    show(draft({ calendar: 'personal' }));
    expect(screen.getByTestId('calendar-words')).toHaveTextContent('Your own calendar');
    cleanup();
    show(draft({ calendar: 'family' }));
    expect(screen.getByTestId('calendar-words')).toHaveTextContent('Family calendar');
  });
});
