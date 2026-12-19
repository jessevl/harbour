/**
 * @file SenderCard.test.tsx
 * @description The sender's card: it opens after 400 ms of hover without taking the focus, opens on a press with the focus inside, closes with Escape (focus back on the name), shows the book and home or "Not in your contacts" with Add to contacts, and searches or writes from the sender's address.
 */
import { act, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { Participant } from '@/api/mailTypes';
import { SenderCard } from './SenderCard';

const nav = vi.hoisted(() => ({ navigate: vi.fn() }));
const lib = vi.hoisted(() => ({ lookUpSender: vi.fn(), addSender: vi.fn(() => Promise.resolve()) }));
vi.mock('@tanstack/react-router', () => ({ useNavigate: () => nav.navigate }));
vi.mock('@/lib/senderCard', () => lib);
vi.mock('@frameer/components', () => ({ toastError: vi.fn(), toastSuccess: vi.fn() }));
vi.mock('@/ui/PersonAvatar', () => ({ PersonAvatar: () => <span /> }));

const wil: Participant = { name: 'Wil de Vries', address: 'wil@x.test', me: false, card: '', hue: null };
const none = { card: '', book: '', home: '', writable: [{ id: 'fam', label: 'Family book' }, { id: 'mine', label: 'Only mine' }] };

beforeEach(() => {
  vi.useFakeTimers();
  nav.navigate.mockClear();
  lib.lookUpSender.mockResolvedValue(none);
});
afterEach(() => vi.useRealTimers());

const show = (person = wil) => render(<SenderCard person={person}>Wil</SenderCard>);

describe('SenderCard', () => {
  it('opens after 400 ms of hover and leaves the focus where it was', async () => {
    show();
    fireEvent.pointerEnter(screen.getByTestId('sender-trigger'), { pointerType: 'mouse' });
    act(() => void vi.advanceTimersByTime(399));
    expect(screen.queryByTestId('sender-card')).toBeNull();
    await act(async () => void vi.advanceTimersByTime(2));
    expect(screen.getByTestId('sender-card')).toBeInTheDocument();
    expect(document.activeElement).toBe(document.body);
  });
  it('opens on a press with the focus inside, and Escape closes it with the focus back on the name', async () => {
    show();
    await act(async () => void fireEvent.click(screen.getByTestId('sender-trigger')));
    expect(screen.getByTestId('sender-card')).toContainElement(document.activeElement as HTMLElement);
    fireEvent.keyDown(document, { key: 'Escape' });
    expect(screen.queryByTestId('sender-card')).toBeNull();
    expect(document.activeElement).toBe(screen.getByTestId('sender-trigger'));
  });
  it('says who is not in the contacts and asks which book to add to', async () => {
    show();
    await act(async () => void fireEvent.click(screen.getByTestId('sender-trigger')));
    expect(screen.getByTestId('sender-card-book')).toHaveTextContent('Not in your contacts');
    fireEvent.click(screen.getByRole('button', { name: 'Add to contacts' }));
    await act(async () => void fireEvent.click(screen.getByRole('button', { name: 'Add to Only mine' })));
    expect(lib.addSender).toHaveBeenCalledWith('mine', 'Wil de Vries', 'wil@x.test');
    expect(screen.getByTestId('sender-card-book')).toHaveTextContent('In your own contacts');
  });
  it('names the book and the home of a known sender', async () => {
    lib.lookUpSender.mockResolvedValue({ ...none, card: 'c1', book: 'Family book', home: 'The de Vries home' });
    show();
    await act(async () => void fireEvent.click(screen.getByTestId('sender-trigger')));
    expect(screen.getByTestId('sender-card-book')).toHaveTextContent('In the Family book · The de Vries home');
    expect(screen.queryByRole('button', { name: /Add to/ })).toBeNull();
  });
  it('searches their mail and writes to them', async () => {
    show();
    await act(async () => void fireEvent.click(screen.getByTestId('sender-trigger')));
    fireEvent.click(screen.getByRole('button', { name: 'Search their mail' }));
    expect(nav.navigate).toHaveBeenCalledWith({ to: '/mail/search', search: { q: '', from: 'wil@x.test' } });
    await act(async () => void fireEvent.click(screen.getByTestId('sender-trigger')));
    fireEvent.click(screen.getByRole('button', { name: 'Write a mail' }));
    expect(nav.navigate).toHaveBeenLastCalledWith({ to: '/mail/compose', search: { to: 'mailto:wil@x.test' } });
  });
  it('opens nothing for yourself', () => {
    show({ ...wil, me: true });
    expect(screen.queryByTestId('sender-trigger')).toBeNull();
  });
});
