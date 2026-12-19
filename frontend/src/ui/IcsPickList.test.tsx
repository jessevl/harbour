/**
 * @file IcsPickList.test.tsx
 * @description The pick list of a calendar file: nothing is added by showing it, the events not yet in the calendar start ticked, ticking changes what the button says and sends, the calendar chosen goes with it, and with nothing ticked the button is off. Without the Family default (the calendar's import) the first calendar given is chosen.
 */
import { fireEvent, render, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import type { IcsPick } from '@/lib/mailFindings';
import { IcsPickList } from './IcsPickList';

const picks: IcsPick[] = [
  { uid: 'a', title: 'Parents evening', when: 'Tue 24 Nov, 19:30 to 21:00', location: 'The hall', known: false, checked: true },
  { uid: 'b', title: 'Christmas break', when: 'Sat 19 Dec to Sun 3 Jan', location: '', known: false, checked: true },
  { uid: 'c', title: 'Gym', when: 'Wed 2 Sep, 08:30', location: '', known: true, checked: false },
];

function setup() {
  const onAdd = vi.fn();
  render(<IcsPickList picks={picks} calendars={[{ id: 'mine', name: 'Jelle' }]} busy={false} onAdd={onAdd} />);
  return onAdd;
}

describe('IcsPickList', () => {
  it('adds nothing by itself and starts with the new events ticked', () => {
    const onAdd = setup();
    expect(onAdd).not.toHaveBeenCalled();
    expect(screen.getByRole('checkbox', { name: /Parents evening/ })).toBeChecked();
    expect(screen.getByRole('checkbox', { name: /Gym/ })).not.toBeChecked();
    expect(screen.getByText(/In the calendar, adding updates it/)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Add 2 events' })).toBeEnabled();
  });

  it('sends the ticked events, for the Family calendar by default', () => {
    const onAdd = setup();
    fireEvent.click(screen.getByRole('checkbox', { name: /Christmas break/ }));
    fireEvent.click(screen.getByRole('checkbox', { name: /Gym/ }));
    fireEvent.click(screen.getByRole('button', { name: 'Add 2 events' }));
    expect(onAdd).toHaveBeenCalledWith(['a', 'c'], '');
  });

  it('is off with nothing ticked and comes back with Select all', () => {
    setup();
    fireEvent.click(screen.getByRole('button', { name: 'Select all' }));
    fireEvent.click(screen.getByRole('button', { name: 'Clear' }));
    expect(screen.getByRole('button', { name: 'Add 0 events' })).toBeDisabled();
    fireEvent.click(screen.getByRole('button', { name: 'Select all' }));
    expect(screen.getByRole('button', { name: 'Add 3 events' })).toBeEnabled();
  });

  it('chooses the first calendar given when Family is not the default (the calendar import)', () => {
    const onAdd = vi.fn();
    render(<IcsPickList picks={picks} calendars={[{ id: 'mine', name: 'Your calendar' }]} busy={false} onAdd={onAdd} familyDefault={false} />);
    fireEvent.click(screen.getByRole('button', { name: 'Add 2 events' }));
    expect(onAdd).toHaveBeenCalledWith(['a', 'b'], 'mine');
  });
});
