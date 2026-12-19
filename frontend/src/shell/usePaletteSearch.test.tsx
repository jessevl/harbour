/**
 * @file usePaletteSearch.test.tsx
 * @description Nothing is asked while typing: a burst of keystrokes inside the pause sends one request per source, a single letter sends none, an answer for an older query is dropped, a failing source leaves the others, and contacts, actions, events and mail the device holds answer at once without any request (the server's answer is added under them).
 */
import { act, renderHook } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { warmPaletteIndex } from './paletteIndex';
import { PAUSE_MS, usePaletteSearch } from './usePaletteSearch';

const searchMail = vi.fn();
const searchEvents = vi.fn();
vi.mock('@/api/mailApi', () => ({ searchMail: (...a: unknown[]) => searchMail(...a) }));
vi.mock('@/api/calendarSearchApi', () => ({ searchEvents: (...a: unknown[]) => searchEvents(...a) }));
vi.mock('@/api/contactsApi', () => ({ getBooks: () => Promise.resolve([]) }));
vi.mock('@/sync/dav/contactsOperations', () => ({ refreshBook: () => Promise.resolve(0) }));
vi.mock('@/sync/offlineDb', () => ({
  offlineDb: {
    cards: { toArray: () => Promise.resolve([{ id: 'c1', name: { full: 'Zoe de Vries' } }]) },
    windows: { toArray: () => Promise.resolve([{ payload: { instances: [{ key: 'e1/1', object: 'e1', summary: 'Football', start: '2999-01-02T17:00:00+01:00', end: '', allDay: false, status: 'confirmed' }] } }]) },
  },
}));
vi.mock('@/sync/mail/deviceMail', () => ({ loadRecentThreads: () => Promise.resolve([{ id: 'tl', subject: 'Football schedule', who: 'Coach', participants: [], snippet: '', lastDate: '2026-11-01', draft: false }]) }));

const hit = { thread: 't1', message: 'm1', subject: 'Sports day', from: { name: 'Koos', address: 'k@x.example' }, date: '', snippet: '', where: [], hasAttachments: false };

beforeEach(() => {
  vi.useFakeTimers();
  searchMail.mockReset().mockResolvedValue({ hits: [hit], provider: 'done' });
  searchEvents.mockReset().mockResolvedValue({ hits: [], next: '' });
});
afterEach(() => vi.useRealTimers());

describe('usePaletteSearch', () => {
  it('answers events and mail from the device before the pause, then adds the server answer', async () => {
    // The idle preloader has read the device before the first open.
    await warmPaletteIndex();
    const { result } = renderHook(() => usePaletteSearch('football'));
    await act(() => vi.advanceTimersByTimeAsync(130));
    expect(searchMail).not.toHaveBeenCalled();
    expect(result.current.rows.map((r) => r.id)).toEqual(expect.arrayContaining(['event-e1', 'mail-tl']));
    expect(result.current.searching).toBe(true);
    await act(() => vi.advanceTimersByTimeAsync(40));
    const ids = result.current.rows.map((r) => r.id);
    expect(ids).toEqual(expect.arrayContaining(['event-e1', 'mail-tl', 'mail-t1']));
    expect(ids.indexOf('mail-tl')).toBeLessThan(ids.indexOf('mail-t1'));
    expect(result.current.searching).toBe(false);
  });

  it('sends one request per source for a burst of typing, after the pause', async () => {
    const { result, rerender } = renderHook(({ q }) => usePaletteSearch(q), { initialProps: { q: '' } });
    for (const q of ['s', 'sp', 'spo', 'spor']) {
      rerender({ q });
      await act(() => vi.advanceTimersByTimeAsync(PAUSE_MS - 50));
    }
    expect(searchMail).not.toHaveBeenCalled();
    expect(searchEvents).not.toHaveBeenCalled();
    await act(() => vi.advanceTimersByTimeAsync(100));
    expect(searchMail).toHaveBeenCalledTimes(1);
    expect(searchEvents).toHaveBeenCalledTimes(1);
    expect(searchEvents).toHaveBeenCalledWith({ q: 'spor', when: 'upcoming', limit: 5 });
    expect(result.current.rows.map((r) => r.id)).toContain('mail-t1');
    expect(result.current.searching).toBe(false);
  });

  it('asks nothing for one letter, and answers actions and contacts at once', async () => {
    const { result } = renderHook(() => usePaletteSearch('z'));
    await act(() => vi.advanceTimersByTimeAsync(1000));
    expect(searchMail).not.toHaveBeenCalled();
    expect(result.current.rows.map((r) => r.id)).toContain('contact-c1');
  });

  it('keeps the other sources when one fails', async () => {
    searchEvents.mockRejectedValue(new Error('down'));
    const { result } = renderHook(() => usePaletteSearch('sports'));
    await act(() => vi.advanceTimersByTimeAsync(PAUSE_MS + 10));
    expect(result.current.rows.map((r) => r.id)).toContain('mail-t1');
    expect(result.current.searching).toBe(false);
  });

  it('drops the rows of an older query', async () => {
    const { result, rerender } = renderHook(({ q }) => usePaletteSearch(q), { initialProps: { q: 'sports' } });
    await act(() => vi.advanceTimersByTimeAsync(PAUSE_MS + 10));
    expect(result.current.rows.map((r) => r.id)).toContain('mail-t1');
    rerender({ q: 'sportsx' });
    expect(result.current.rows.map((r) => r.id)).not.toContain('mail-t1');
  });
});
