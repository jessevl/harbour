/**
 * @file RecentlyDeleted.test.tsx
 * @description Recently deleted: rows say the title, when, the calendar and who deleted it; Restore brings an event back (the row goes, the windows are fetched again, a toast says so, and for an event with guests that they may have been told); a refused restore says why and keeps the row; Delete for good asks first and removes the row only after the answer; a list that could not be read says so with Try again; an empty list says what the page is for.
 */
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ClientResponseError } from 'pocketbase';
import { useToastStore } from '@frameer/components';
import { useConfirmStore } from '@frameer/stores/confirmStore';
import type { DeletedEvent } from '@/api/deletedApi';
import { forgetDeleted, listDeleted, restoreDeleted } from '@/api/deletedApi';
import type { CalCollection } from '@/api/davTypes';
import { useCalendarStore } from '@/stores/calendarStore';
import { refetchOpenWindows } from '@/sync/dav/windows';
import { RecentlyDeleted } from './RecentlyDeleted';

vi.mock('@/api/deletedApi', () => ({ listDeleted: vi.fn(), restoreDeleted: vi.fn(), forgetDeleted: vi.fn() }));
vi.mock('@/api/calendarApi', async (original) => ({ ...(await original<object>()), getCollections: vi.fn(async () => []) }));
vi.mock('@/sync/dav/windows', () => ({ refetchOpenWindows: vi.fn(async () => undefined) }));
vi.mock('@frameer/shell/parts', async (original) => ({ ...(await original<object>()), StageCrumb: () => null }));
vi.mock('@/stores/mePerson', () => ({ useMePerson: () => ({ id: 'me', role: 'adult' }) }));
vi.mock('@/stores/householdStore', () => ({
  useHouseholdStore: (pick: (s: unknown) => unknown) => pick({ household: { timeZone: 'Europe/Amsterdam', people: [{ id: 'mila', name: 'Mila' }] } }),
}));

const family = { id: 'fam', name: 'Family' } as CalCollection;
const event = (over: Partial<DeletedEvent> = {}): DeletedEvent => ({
  id: 'k1', object: 'o1', collection: 'fam', summary: 'Football', start: { dateTime: '2026-11-11T16:45:00', tzid: 'Europe/Amsterdam' }, allDay: false, repeats: false, guests: 0,
  deletedBy: 'mila', via: 'phone', deletedAt: '2026-11-03T09:00:00Z', ...over,
});
const lastToast = () => useToastStore.getState().toasts.at(-1);

beforeEach(() => {
  vi.clearAllMocks();
  useToastStore.setState({ toasts: [] });
  useCalendarStore.setState({ collections: [family] });
});

describe('RecentlyDeleted', () => {
  it('lists what went, and Restore brings it back', async () => {
    vi.mocked(listDeleted).mockResolvedValue([event()]);
    vi.mocked(restoreDeleted).mockResolvedValue({} as never);
    render(<RecentlyDeleted />);
    const row = await screen.findByTestId('deleted-row');
    expect(within(row).getByText('Football')).toBeInTheDocument();
    expect(within(row).getByText('Wed 11 Nov, 16:45 · Family')).toBeInTheDocument();
    expect(within(row).getByText('Deleted by Mila on a phone Tue 3 Nov 10:00')).toBeInTheDocument();
    fireEvent.click(within(row).getByRole('button', { name: 'Restore Football' }));
    await waitFor(() => expect(screen.queryByTestId('deleted-row')).not.toBeInTheDocument());
    expect(restoreDeleted).toHaveBeenCalledWith('k1');
    expect(refetchOpenWindows).toHaveBeenCalled();
    expect(lastToast()?.message).toBe('Football is back');
  });

  it('says guests may have been told, and keeps a row the server refused', async () => {
    vi.mocked(listDeleted).mockResolvedValue([event({ guests: 2 }), event({ id: 'k2', summary: 'Swim' })]);
    vi.mocked(restoreDeleted).mockResolvedValueOnce({} as never).mockRejectedValueOnce(new ClientResponseError({ status: 409, response: { message: 'This event is in the calendar again already.' } }));
    render(<RecentlyDeleted />);
    fireEvent.click(await screen.findByRole('button', { name: 'Restore Football' }));
    await waitFor(() => expect(lastToast()?.message).toBe('Football is back. If its guests were told it was cancelled, invite them again from the event.'));
    fireEvent.click(screen.getByRole('button', { name: 'Restore Swim' }));
    await waitFor(() => expect(lastToast()?.type).toBe('error'));
    expect(screen.getAllByTestId('deleted-row')).toHaveLength(1);
  });

  it('asks before Delete for good', async () => {
    vi.mocked(listDeleted).mockResolvedValue([event()]);
    vi.mocked(forgetDeleted).mockResolvedValue();
    render(<RecentlyDeleted />);
    fireEvent.click(await screen.findByRole('button', { name: 'Delete Football for good' }));
    expect(forgetDeleted).not.toHaveBeenCalled();
    const ask = useConfirmStore.getState();
    expect(ask).toMatchObject({ isOpen: true, title: 'Delete Football for good?', confirmLabel: 'Delete for good' });
    ask.confirm();
    await waitFor(() => expect(screen.queryByTestId('deleted-row')).not.toBeInTheDocument());
    expect(forgetDeleted).toHaveBeenCalledWith('k1');
  });

  it('says when the list could not be read, and tries again', async () => {
    vi.mocked(listDeleted).mockRejectedValueOnce(new Error('offline')).mockResolvedValueOnce([]);
    render(<RecentlyDeleted />);
    expect(await screen.findByTestId('deleted-failed')).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(await screen.findByTestId('deleted-empty')).toBeInTheDocument();
  });
});
