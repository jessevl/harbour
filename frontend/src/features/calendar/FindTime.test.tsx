/**
 * @file FindTime.test.tsx
 * @description Find a time: the button opens the stretches by day for the people on the event, the length, 14 days and Workdays only change the question, an empty answer says so, and choosing a stretch gives the day and the start and end for the chosen length.
 */
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { getFreeSlots } from '@/api/calendarApi';
import type { Person } from '@/api/types';
import { registerHarbourIcons } from '@/icons/harbourIcons';
import { FindTime } from './FindTime';

vi.mock('@/api/calendarApi', () => ({ getFreeSlots: vi.fn() }));
registerHarbourIcons();

const person = (id: string, name: string): Person => ({ id, name, initial: name.charAt(0), hue: 'blue', role: 'adult', admin: false, email: '', hasSignIn: true, birthDate: '', schoolGroup: '' });
const people = [person('j', 'Jelle'), person('m', 'Mila')];
const slots = [
  { start: '2099-11-10T09:00:00+01:00', end: '2099-11-10T12:00:00+01:00' },
  { start: '2099-11-10T14:30:00+01:00', end: '2099-11-10T20:00:00+01:00' },
  { start: '2099-11-11T08:00:00+01:00', end: '2099-11-11T20:00:00+01:00' },
];

function open(onPick = vi.fn()) {
  render(<FindTime day="2099-11-10" who={['j']} people={people} tz="Europe/Amsterdam" minutes={60} onPick={onPick} />);
  fireEvent.click(screen.getByRole('button', { name: 'Find a time' }));
  return onPick;
}

beforeEach(() => {
  vi.mocked(getFreeSlots).mockReset();
  vi.mocked(getFreeSlots).mockResolvedValue(slots);
});

describe('FindTime', () => {
  it('asks for the event people and length from the event day, and lists the stretches by day', async () => {
    open();
    await screen.findAllByTestId('free-slot');
    expect(getFreeSlots).toHaveBeenCalledWith({ from: '2099-11-10', days: 7, minutes: 60, people: ['j'], workdays: false });
    expect(screen.getByText('Tuesday 10 November')).toBeInTheDocument();
    expect(screen.getByText('Wednesday 11 November')).toBeInTheDocument();
    expect(screen.getAllByTestId('free-slot')).toHaveLength(3);
  });

  it('starts from everyone the event is for when that changed after it mounted', async () => {
    const view = render(<FindTime day="2099-11-10" who={['j']} people={people} tz="Europe/Amsterdam" minutes={60} onPick={vi.fn()} />);
    view.rerender(<FindTime day="2099-11-10" who={['j', 'm']} people={people} tz="Europe/Amsterdam" minutes={60} onPick={vi.fn()} />);
    fireEvent.click(screen.getByRole('button', { name: 'Find a time' }));
    await waitFor(() => expect(getFreeSlots).toHaveBeenLastCalledWith(expect.objectContaining({ people: ['j', 'm'] })));
  });

  it('choosing a stretch gives its start and the chosen length', async () => {
    const onPick = open();
    fireEvent.click((await screen.findAllByTestId('free-slot'))[1] as HTMLElement);
    expect(onPick).toHaveBeenCalledWith('2099-11-10', 14 * 60 + 30, 15 * 60 + 30);
  });

  it('asks again for 14 days, for workdays only and with another person', async () => {
    open();
    await screen.findAllByTestId('free-slot');
    fireEvent.click(screen.getByRole('button', { name: '14 days' }));
    await waitFor(() => expect(getFreeSlots).toHaveBeenLastCalledWith(expect.objectContaining({ days: 14 })));
    fireEvent.click(screen.getByRole('switch', { name: 'Workdays only' }));
    await waitFor(() => expect(getFreeSlots).toHaveBeenLastCalledWith(expect.objectContaining({ workdays: true })));
    fireEvent.click(screen.getByRole('button', { name: /Mila/ }));
    await waitFor(() => expect(getFreeSlots).toHaveBeenLastCalledWith(expect.objectContaining({ people: ['j', 'm'] })));
  });

  it('says so when nothing is free, and when it cannot look', async () => {
    vi.mocked(getFreeSlots).mockResolvedValueOnce([]);
    open();
    expect(await screen.findByText('No free time of that length in these days.')).toBeInTheDocument();
    vi.mocked(getFreeSlots).mockRejectedValueOnce(new Error('offline'));
    fireEvent.click(screen.getByRole('button', { name: '14 days' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('Could not look');
  });
});
