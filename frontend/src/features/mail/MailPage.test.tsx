/**
 * @file MailPage.test.tsx
 * @description The mail page: the phone's Mail tab has a search field under its title that opens the same results page as the desktop's, a folder is named by its name in the crumb and on the phone, not "Folder", and on a phone Write a mail is the tab bar's create button.
 */
import { fireEvent, render, screen } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { MailFolder } from '@/api/mailTypes';
import { useMailAccountsStore } from '@/stores/mailAccountsStore';
import { MailPage } from './MailPage';

const shell = vi.hoisted(() => ({ mobile: false, params: {} as Record<string, string>, crumb: vi.fn(), navigate: vi.fn(), create: vi.fn() }));
vi.mock('@frameer/shell/useShellMode', () => ({ useIsMobile: () => shell.mobile }));
vi.mock('@tanstack/react-router', () => ({ useParams: () => shell.params, useNavigate: () => shell.navigate }));
vi.mock('@frameer/shell/parts', () => ({
  StageCrumb: ({ label }: { label: string | null }) => {
    shell.crumb(label);
    return null;
  },
  useStageTools: () => undefined,
  useStageCreate: shell.create,
  PaneSeparator: () => null,
}));
vi.mock('@/api/mailApi', () => ({ subscribeMail: vi.fn(() => () => undefined), getBox: vi.fn(() => new Promise(() => undefined)), getFolderThreads: vi.fn(() => new Promise(() => undefined)) }));
vi.mock('@frameer/icons/LineIcon', () => ({ LineIcon: () => <span /> }));
vi.mock('./ThreadList', () => ({ ThreadList: ({ head }: { head?: React.ReactNode }) => <>{head}</> }));
vi.mock('./MailSelectionPill', () => ({ MailSelectionPill: () => null }));
vi.mock('./MailStatusLine', () => ({ MailStatusLine: () => null }));
vi.mock('./MailPane', () => ({ WriteMailButton: () => <button type="button" aria-label="Write a mail" /> }));
vi.mock('./ThreadPane', () => ({ ThreadPane: () => <p>The open thread</p> }));

const school: MailFolder = { id: 'f9', account: 'a', path: 'School', name: 'School', role: '', indexed: true, count: 0, parent: '' };

beforeEach(() => {
  vi.clearAllMocks();
  shell.mobile = false;
  shell.params = {};
  useMailAccountsStore.setState({ folders: { a: [school] } });
});

describe('MailPage', () => {
  it('gives the phone’s Mail tab a search field that opens the search results', () => {
    shell.mobile = true;
    shell.params = { box: 'inbox' };
    render(<MailPage />);
    const field = screen.getByRole('searchbox', { name: 'Search mail' });
    fireEvent.change(field, { target: { value: 'sports day' } });
    fireEvent.submit(screen.getByRole('search'));
    expect(shell.navigate).toHaveBeenCalledWith({ to: '/mail/search', search: expect.objectContaining({ q: 'sports day' }) });
  });

  it('names a folder by its name in the crumb, and on a phone names Write a mail for the tab bar', () => {
    shell.params = { folderId: 'f9' };
    const { unmount } = render(<MailPage />);
    expect(shell.crumb).toHaveBeenLastCalledWith('School');
    // The desktop writes from the pane's plus: no create action.
    expect(shell.create).toHaveBeenLastCalledWith(null);
    unmount();
    shell.mobile = true;
    render(<MailPage />);
    // The search row is the search alone; writing is the tab bar's create button.
    expect(shell.create).toHaveBeenLastCalledWith(expect.objectContaining({ label: 'Write a mail' }));
    expect(screen.queryByRole('button', { name: 'Write a mail' })).toBeNull();
  });

  it('keeps the list mounted, inert, under an open thread on a phone, and shows it again when the thread goes', () => {
    shell.mobile = true;
    shell.params = { box: 'inbox', threadId: 't1' };
    const { rerender } = render(<MailPage />);
    expect(screen.getByRole('searchbox', { name: 'Search mail' })).toBeInTheDocument();
    expect(screen.getByTestId('phone-list')).toHaveAttribute('inert');
    expect(screen.getByTestId('phone-thread')).toHaveAttribute('data-open-thread', 't1');
    expect(screen.getByText('The open thread')).toBeInTheDocument();
    shell.params = { box: 'inbox' };
    const before = screen.getByRole('searchbox', { name: 'Search mail' });
    rerender(<MailPage />);
    // The same list element, not a new one: nothing was mounted again.
    expect(screen.getByRole('searchbox', { name: 'Search mail' })).toBe(before);
    expect(screen.getByTestId('phone-list')).not.toHaveAttribute('inert');
    expect(screen.queryByTestId('phone-thread')).toBeNull();
  });
});
