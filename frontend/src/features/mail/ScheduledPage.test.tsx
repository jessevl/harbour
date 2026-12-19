/**
 * @file ScheduledPage.test.tsx
 * @description A list that could not be read says so with Try again instead of "Nothing is scheduled"; Open draft on a mail that did not go opens the row's own draft and does not cancel the row; Cancel and edit on a waiting row still cancels it to get the draft back; who a row goes to reads as Drafts says it, from the row's draft (a home as its members), else from the outbox's names.
 */
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { Draft, OutboxRow } from '@/api/composeTypes';
import { ScheduledPage } from './ScheduledPage';

const undoSend = vi.hoisted(() => vi.fn());
const navigate = vi.hoisted(() => vi.fn());
const rows = vi.hoisted(() => ({ current: [] as OutboxRow[], drafts: [] as Draft[], failed: false }));
const loadLists = vi.hoisted(() => vi.fn());
vi.mock('@/api/composeApi', () => ({ undoSend }));
vi.mock('@tanstack/react-router', () => ({ useNavigate: () => navigate }));
vi.mock('@frameer/components', () => ({ toastError: vi.fn() }));
vi.mock('@frameer/shell/parts', async (original) => ({ ...(await original<object>()), StageCrumb: () => null }));
vi.mock('./MailStatusLine', () => ({ MailStatusLine: () => null }));

vi.mock('@/stores/householdStore', () => ({ useHouseholdStore: (pick: (s: unknown) => unknown) => pick({ household: null }) }));
vi.mock('@/stores/composeStore', () => ({
  useComposeStore: Object.assign((pick: (s: unknown) => unknown) => pick({ outbox: rows.current, drafts: rows.drafts, draftsLoaded: true, listsFailed: rows.failed }), { getState: () => ({ loadLists, retry: vi.fn() }) }),
}));

const row = (extra: Partial<OutboxRow>): OutboxRow => ({ id: 'o1', account: 'a', draft: 'd1', subject: 'Play date', to: ['Wil'], sendAt: null, undoUntil: '', state: 'failed', error: 'refused', ...extra });

beforeEach(() => {
  vi.clearAllMocks();
  rows.drafts = [];
  rows.failed = false;
});

describe('ScheduledPage', () => {
  it('opens a failed row’s own draft without cancelling the row', async () => {
    rows.current = [row({})];
    render(<ScheduledPage />);
    fireEvent.click(screen.getByRole('button', { name: 'Open draft' }));
    await waitFor(() => expect(navigate).toHaveBeenCalledWith({ to: '/mail/compose/$draftId', params: { draftId: 'd1' } }));
    expect(undoSend).not.toHaveBeenCalled();
  });

  it('cancels a waiting scheduled row to get its draft back', async () => {
    undoSend.mockResolvedValue('d2');
    rows.current = [row({ state: 'waiting', sendAt: '2026-11-16T07:30:00+01:00' })];
    render(<ScheduledPage />);
    fireEvent.click(screen.getByRole('button', { name: 'Cancel and edit' }));
    await waitFor(() => expect(navigate).toHaveBeenCalledWith({ to: '/mail/compose/$draftId', params: { draftId: 'd2' } }));
    expect(undoSend).toHaveBeenCalledWith('o1');
  });

  it('says who a row goes to as Drafts does: first names, a home as its members', () => {
    const home = { name: 'The de Vries home', address: '', card: '', home: 'urn:uuid:1', members: [{ name: 'Wil de Vries', address: 'wil@x.nl', role: 'parent' }, { name: 'Silke de Vries', address: 'silke@x.nl', role: 'parent' }] };
    rows.drafts = [{ id: 'd1', account: 'a', thread: '', kind: 'new', to: [home], cc: [], bcc: [], subject: 'Play date', body: { text: '', html: '' }, attachments: [], savedAt: '', providerSavedAt: '', version: 1, writer: 'u', savedBy: 'u' }];
    rows.current = [row({ to: ['wil@x.nl', 'silke@x.nl'] }), row({ id: 'o2', draft: 'gone', to: ['Koos Bakker'] })];
    render(<ScheduledPage />);
    expect(screen.getByText('Wil and Silke')).toBeTruthy();
    expect(screen.getByText('Koos')).toBeTruthy();
  });

  it('says the list could not be loaded, with Try again, instead of looking empty', () => {
    rows.current = [];
    rows.failed = true;
    render(<ScheduledPage />);
    expect(screen.queryByTestId('scheduled-empty')).toBeNull();
    expect(screen.getByTestId('scheduled-failed')).toHaveTextContent('What is scheduled could not be loaded.');
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(loadLists).toHaveBeenCalled();
  });
});
