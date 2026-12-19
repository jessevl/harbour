/**
 * @file FreeTimes.test.tsx
 * @description Free times in the compose bar: the popover names who (you and the adults on To and Cc as toggles) and the length, previews the sentence the server wrote, asks again when either changes, inserts the text and closes, and says "No time when you're all free in the next week." when there is none.
 */
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { Person } from '@/api/types';
import { FreeTimes } from './FreeTimes';

const freeTimes = vi.fn();
vi.mock('@/api/composeApi', () => ({ freeTimes: (...args: unknown[]) => freeTimes(...args) }));
vi.mock('@frameer/icons/LineIcon', () => ({ LineIcon: () => null }));

const person = (id: string, name: string, role: Person['role'], email: string): Person => ({ id, name, initial: name.charAt(0), hue: 'blue', role, admin: false, email, hasSignIn: true, birthDate: '', schoolGroup: '' });
const people = [person('jelle', 'Jelle Smit', 'adult', 'jelle@x.test'), person('mila', 'Mila Smit', 'adult', 'mila@x.test'), person('nina', 'Nina Smit', 'kid', 'nina@x.test')];

function mount(onInsert = vi.fn(), addresses = ['mila@x.test', 'wil@y.test', 'nina@x.test']) {
  render(<FreeTimes people={people} addresses={addresses} me="jelle" tz="Europe/Amsterdam" draft="d1" onInsert={onInsert} />);
  fireEvent.click(screen.getByRole('button', { name: /Free times/ }));
  return onInsert;
}

beforeEach(() => freeTimes.mockReset());

describe('FreeTimes', () => {
  it('has a button with words and a title, and opens the popover with who and how long', async () => {
    freeTimes.mockResolvedValue({ slots: [], text: 'I’m free on Tuesday.' });
    mount();
    expect(screen.getByRole('button', { name: /Free times/ }).getAttribute('title')).toBe('Insert when you’re all free');
    expect(screen.getByRole('dialog', { name: 'Insert when you’re all free' })).toBeTruthy();
    const who = screen.getByRole('group', { name: 'Who' });
    expect(who.textContent).toBe('YouMila');
    expect(screen.getByRole('button', { name: '1 hour' }).getAttribute('aria-pressed')).toBe('true');
    await waitFor(() => expect(freeTimes).toHaveBeenCalledWith(expect.objectContaining({ minutes: 60, days: 7, people: ['mila'], draft: 'd1' })));
  });

  it('previews, asks again for another length or without a person, and inserts', async () => {
    freeTimes.mockResolvedValue({ slots: [], text: 'I’m free on Tuesday.' });
    const onInsert = mount();
    await waitFor(() => expect(screen.getByTestId('free-preview').textContent).toBe('I’m free on Tuesday.'));
    fireEvent.click(screen.getByRole('button', { name: '2 hours' }));
    await waitFor(() => expect(freeTimes).toHaveBeenLastCalledWith(expect.objectContaining({ minutes: 120 })));
    fireEvent.click(screen.getByRole('button', { name: 'Mila' }));
    await waitFor(() => expect(freeTimes).toHaveBeenLastCalledWith(expect.objectContaining({ minutes: 120, people: [] })));
    await waitFor(() => expect((screen.getByRole('button', { name: 'Insert' }) as HTMLButtonElement).disabled).toBe(false));
    fireEvent.click(screen.getByRole('button', { name: 'Insert' }));
    expect(onInsert).toHaveBeenCalledWith('I’m free on Tuesday.');
    expect(screen.queryByRole('dialog')).toBeNull();
  });

  it('says so when there is no time, and cannot insert', async () => {
    freeTimes.mockResolvedValue({ slots: [], text: '' });
    const onInsert = mount();
    await waitFor(() => expect(screen.getByTestId('free-preview').textContent).toBe('No time when you’re all free in the next week.'));
    expect((screen.getByRole('button', { name: 'Insert' }) as HTMLButtonElement).disabled).toBe(true);
    expect(onInsert).not.toHaveBeenCalled();
  });
});
