/**
 * @file PhoneNewEvent.test.tsx
 * @description The phone's new-event sheet: it has the Zone and Travel rows of the desktop panel (not for an all-day event), and the event it saves carries the travel and the zone.
 */
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import type { Person } from '@/api/types';
import { registerHarbourIcons } from '@/icons/harbourIcons';
import { PhoneNewEvent } from './PhoneNewEvent';

registerHarbourIcons();

const person = (id: string, name: string, role: Person['role']): Person => ({ id, name, initial: name.charAt(0), hue: 'blue', role, admin: false, email: '', hasSignIn: true, birthDate: '', schoolGroup: '' });
const household = [person('jelle', 'Jelle', 'adult'), person('tim', 'Tim', 'kid')];

const more = () => fireEvent.click(screen.getByRole('button', { name: /^More options/ }));

const sheet = (onSave = vi.fn(() => Promise.resolve()), people: readonly Person[] = []) => {
  render(<PhoneNewEvent day="2026-11-10" today="2026-11-10" tz="Europe/Amsterdam" people={people} onSave={onSave} onClose={() => undefined} />);
  return onSave;
};

describe('PhoneNewEvent', () => {
  it('has Zone and Travel rows, and none of them for an all-day event', () => {
    sheet();
    more();
    expect(screen.getByTestId('zone-row').textContent).toContain('Same as the household');
    expect(screen.getByTestId('travel-row')).toBeInTheDocument();
    fireEvent.click(screen.getByRole('switch', { name: 'All day' }));
    expect(screen.queryByTestId('zone-row')).toBeNull();
    expect(screen.queryByTestId('travel-row')).toBeNull();
    expect(screen.queryByText('Zone')).toBeNull();
  });

  it('saves the travel and the event in its own zone', async () => {
    const onSave = sheet();
    fireEvent.change(screen.getByLabelText('Title'), { target: { value: 'Call' } });
    more();
    fireEvent.change(screen.getByLabelText('Time zone'), { target: { value: 'America/New_York' } });
    fireEvent.click(screen.getByRole('combobox', { name: 'Travel time' }));
    fireEvent.click(screen.getByRole('option', { name: '30 min' }));
    fireEvent.click(screen.getByRole('button', { name: 'Add' }));
    await waitFor(() => expect(onSave).toHaveBeenCalled());
    const [event] = onSave.mock.calls[0] as unknown as [{ travel: number; start: { dateTime: string; tzid: string } }];
    expect(event.travel).toBe(30);
    expect(event.start).toEqual({ dateTime: '2026-11-10T09:00:00', tzid: 'America/New_York' });
  });

  it('takes the zone typed in the line: "Call 9am ET" is 09:00 New York', async () => {
    const onSave = sheet();
    fireEvent.change(screen.getByLabelText('Title'), { target: { value: 'Call Tue 9am ET' } });
    fireEvent.click(screen.getByRole('button', { name: 'Add' }));
    await waitFor(() => expect(onSave).toHaveBeenCalled());
    const [event] = onSave.mock.calls[0] as unknown as [{ summary: string; start: { dateTime: string; tzid: string } }];
    expect(event.summary).toBe('Call');
    expect(event.start.tzid).toBe('America/New_York');
    expect(event.start.dateTime.slice(11)).toBe('09:00:00');
  });

  it('shrinks the title to the title as the line is understood, and keeps what was understood as chips', async () => {
    const onSave = sheet(undefined, household);
    const title = screen.getByLabelText('Title');
    fireEvent.change(title, { target: { value: 'Dentist ' } });
    expect(screen.queryByRole('list', { name: 'What was understood' })).toBeNull();
    fireEvent.change(title, { target: { value: 'Dentist Tim ' } });
    expect(title).toHaveValue('Dentist ');
    fireEvent.change(title, { target: { value: 'Dentist Fri 9:00 ' } });
    const chips = screen.getByRole('list', { name: 'What was understood' });
    expect(chips).toHaveTextContent('Tim');
    expect(chips).toHaveTextContent('09:00');
    expect(title).toHaveValue('Dentist ');
    fireEvent.click(screen.getByRole('button', { name: 'Add' }));
    await waitFor(() => expect(onSave).toHaveBeenCalled());
    const [event] = onSave.mock.calls[0] as unknown as [{ summary: string; for: string[]; start: { dateTime: string } }];
    expect(event.summary).toBe('Dentist');
    expect(event.for).toEqual(['tim']);
    expect(event.start.dateTime).toMatch(/T09:00:00$/);
  });

  it('focuses the title and reads "Dentist Tim Tue 15:30" into Tim, Tuesday and 15:30', async () => {
    const onSave = sheet(undefined, household);
    const title = screen.getByLabelText('Title');
    expect(title).toHaveFocus();
    fireEvent.change(title, { target: { value: 'Dentist Tim Tue 15:30' } });
    const chips = screen.getByRole('list', { name: 'What was understood' });
    expect(chips).toHaveTextContent('Tim');
    expect(chips).toHaveTextContent('15:30');
    // The understood words leave the title: it is only "Dentist" now.
    expect(title).toHaveValue('Dentist ');
    fireEvent.click(screen.getByRole('button', { name: 'Add' }));
    await waitFor(() => expect(onSave).toHaveBeenCalled());
    const [event] = onSave.mock.calls[0] as unknown as [{ summary: string; for: string[]; start: { dateTime: string } }];
    expect(event.summary).toBe('Dentist');
    expect(event.for).toEqual(['tim']);
    expect(event.start.dateTime).toMatch(/T15:30:00$/);
  });

  it('says in words what the Family and Your calendar choice means', () => {
    sheet();
    // The one default: nobody else on it, so it is mine.
    expect(screen.getByTestId('calendar-words')).toHaveTextContent('Only my calendar');
    fireEvent.click(screen.getByRole('button', { name: 'Family' }));
    expect(screen.getByTestId('calendar-words')).toHaveTextContent('Family calendar — everyone at home sees it');
  });
});
