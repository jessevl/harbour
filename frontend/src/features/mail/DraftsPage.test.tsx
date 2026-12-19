/**
 * @file DraftsPage.test.tsx
 * @description Drafts tells loading, a list that could not be read (with Try again) and no drafts apart, and calls a draft without a subject "(No subject)".
 */
import { fireEvent, render, screen } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { Draft } from '@/api/composeTypes';
import { DraftsPage } from './DraftsPage';

const state = vi.hoisted(() => ({ drafts: [] as Draft[], draftsLoaded: true, listsFailed: false }));
const loadLists = vi.hoisted(() => vi.fn());
vi.mock('@frameer/shell/parts', async (original) => ({ ...(await original<object>()), StageCrumb: () => null }));
vi.mock('./MailStatusLine', () => ({ MailStatusLine: () => null }));
vi.mock('@/lib/useOpenDraft', () => ({ useOpenDraft: () => ({ open: vi.fn(), startNew: vi.fn() }) }));
vi.mock('@/stores/mePerson', () => ({ useMePerson: () => null }));
vi.mock('@/stores/householdStore', () => ({ useHouseholdStore: (pick: (s: unknown) => unknown) => pick({ household: null }), selectPerson: () => null }));
vi.mock('@/stores/composeStore', () => ({
  useComposeStore: Object.assign((pick: (s: unknown) => unknown) => pick(state), { getState: () => ({ loadLists }) }),
}));

const draft = (over: Partial<Draft> = {}): Draft => ({ id: 'd1', account: 'a', thread: '', kind: 'new', to: [], cc: [], bcc: [], subject: '', body: { text: 'Hello', html: '' }, attachments: [], savedAt: '', providerSavedAt: '', version: 1, writer: 'u', savedBy: 'u', ...over });

beforeEach(() => {
  vi.clearAllMocks();
  Object.assign(state, { drafts: [], draftsLoaded: true, listsFailed: false });
});

describe('DraftsPage', () => {
  it('has one heading on a phone: the page title is the bar\'s, the page\'s own is for screen readers only', () => {
    render(<DraftsPage />);
    expect(screen.getAllByRole('heading', { name: 'Drafts' })).toHaveLength(1);
    expect(screen.getByRole('heading', { name: 'Drafts' }).className).toContain('max-md:sr-only');
  });

  it('says it is loading before the list is known', () => {
    state.draftsLoaded = false;
    render(<DraftsPage />);
    expect(screen.getByRole('status')).toHaveTextContent('Loading your drafts…');
  });

  it('says the drafts could not be loaded, with Try again, instead of "No drafts"', () => {
    state.listsFailed = true;
    render(<DraftsPage />);
    expect(screen.queryByTestId('drafts-empty')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(loadLists).toHaveBeenCalled();
  });

  it('says "No drafts" when there are none, and "(No subject)" for a draft without one', () => {
    const { unmount } = render(<DraftsPage />);
    expect(screen.getByTestId('drafts-empty')).toBeInTheDocument();
    unmount();
    state.drafts = [draft()];
    render(<DraftsPage />);
    expect(screen.getByTestId('draft-row')).toHaveTextContent('(No subject)');
  });
});
