/**
 * @file MailAccountTree.test.tsx
 * @description The mail sidebar's Accounts and Pinned sections without a server: folders open under their account one at a time, the account of the current folder opens by itself, Right and Left open and close, subfolders fold, hiding leaves "2 hidden accounts" that shows them again, Find a folder past 20 folders opens the first match with Enter, pins add the account when two names clash, and a folder is made at the provider.
 */
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import type { ReactNode } from 'react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { MailAccount, MailFolder } from '@/api/mailTypes';
import { useMailAccountsStore } from '@/stores/mailAccountsStore';
import { useMailPaneStore } from '@/stores/mailPaneStore';
import { MailAccounts } from './MailAccountTree';
import { PinnedFolders } from './PinnedFolders';

const api = vi.hoisted(() => ({
  listFolders: vi.fn(),
  listAccounts: vi.fn(),
  subscribeMail: vi.fn(() => () => undefined),
  createFolder: vi.fn(),
  patchFolder: vi.fn(),
  deleteFolder: vi.fn(),
}));
const router = vi.hoisted(() => ({ pathname: '/mail/inbox', navigate: vi.fn() }));
vi.mock('@/api/mailApi', () => api);
vi.mock('@/api/calendarApi', () => ({ responseStatus: () => null }));
vi.mock('@frameer/icons/LineIcon', () => ({ LineIcon: () => <span /> }));
vi.mock('@frameer/shell/AppLink', () => ({ AppLink: ({ href, children, ...rest }: { href: string; children: ReactNode }) => <a href={href} {...rest}>{children}</a> }));
vi.mock('@tanstack/react-router', () => ({ useLocation: () => ({ pathname: router.pathname }), useNavigate: () => router.navigate }));

function account(id: string, name: string, over: Partial<MailAccount> = {}): MailAccount {
  return { id, address: `${id}@harbour.test`, name, owner: 'u', home: false, protocol: 'imap', auth: 'password', imap: null, smtp: null, state: 'ok', error: '', lastSyncAt: '', progress: null, lan: false, signature: '', signatureHtml: '', aliases: [], ...over };
}

function folder(id: string, acc: string, name: string, over: Partial<MailFolder> = {}): MailFolder {
  return { id, account: acc, path: name, name, role: '', indexed: true, count: 2, parent: '', ...over };
}

const FOLDERS: Record<string, MailFolder[]> = {
  j: [folder('ji', 'j', 'INBOX', { role: 'inbox' }), folder('js', 'j', 'School'), folder('jt', 'j', 'Trips', { parent: 'js' }), folder('jr', 'j', 'Receipts')],
  w: [folder('wi', 'w', 'INBOX', { role: 'inbox' }), folder('wr', 'w', 'Receipts')],
  h: [folder('hi', 'h', 'INBOX', { role: 'inbox' })],
};

beforeEach(() => {
  vi.clearAllMocks();
  router.pathname = '/mail/inbox';
  window.localStorage.clear();
  useMailPaneStore.setState({ person: '', folded: {}, open: '', openFolders: {}, pins: [], hidden: [] });
  api.listFolders.mockImplementation((acc: string) => Promise.resolve(FOLDERS[acc] ?? []));
  useMailAccountsStore.setState({ accounts: [account('j', 'Jelle'), account('w', 'Work'), account('h', 'Home', { home: true, owner: '' })], picked: '', folders: {} });
});

describe('the Accounts section', () => {
  it('opens one account at a time to its folders', async () => {
    render(<ul><MailAccounts /></ul>);
    fireEvent.click(screen.getByRole('button', { name: /Jelle/ }));
    const list = await screen.findByRole('list', { name: 'Folders of Jelle' });
    expect(within(list).getByRole('link', { name: /Inbox/ })).toHaveAttribute('href', '/mail/folders/ji');
    expect(within(list).getByRole('button', { name: 'New folder' })).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: /Work/ }));
    expect(screen.queryByRole('list', { name: 'Folders of Jelle' })).toBeNull();
    expect(await screen.findByRole('list', { name: 'Folders of Work' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /Jelle/ })).toHaveAttribute('aria-expanded', 'false');
  });

  it('opens the account of the current folder by itself, with the path to it, in coral', async () => {
    router.pathname = '/mail/folders/jt';
    render(<ul><MailAccounts /></ul>);
    const list = await screen.findByRole('list', { name: 'Folders of Jelle' });
    expect(within(list).getByRole('link', { name: /Trips/ })).toHaveAttribute('aria-current', 'page');
    expect(within(list).getByRole('button', { name: 'Close School' })).toHaveAttribute('aria-expanded', 'true');
  });

  it('folds subfolders under their parent, closed until opened', async () => {
    render(<ul><MailAccounts /></ul>);
    fireEvent.click(screen.getByRole('button', { name: /Jelle/ }));
    const list = await screen.findByRole('list', { name: 'Folders of Jelle' });
    expect(within(list).queryByRole('link', { name: /Trips/ })).toBeNull();
    fireEvent.click(within(list).getByRole('button', { name: 'Open School' }));
    expect(within(list).getByRole('link', { name: /Trips/ })).toBeInTheDocument();
  });

  it('opens with Right and closes with Left on an account and on a parent folder', async () => {
    render(<ul><MailAccounts /></ul>);
    const jelle = screen.getByRole('button', { name: /Jelle/ });
    fireEvent.keyDown(jelle, { key: 'ArrowRight' });
    const list = await screen.findByRole('list', { name: 'Folders of Jelle' });
    const school = within(list).getByRole('button', { name: 'Open School' });
    fireEvent.keyDown(school, { key: 'ArrowRight' });
    expect(within(list).getByRole('link', { name: /Trips/ })).toBeInTheDocument();
    fireEvent.keyDown(school, { key: 'ArrowLeft' });
    expect(within(list).queryByRole('link', { name: /Trips/ })).toBeNull();
    fireEvent.keyDown(jelle, { key: 'ArrowLeft' });
    expect(screen.queryByRole('list', { name: 'Folders of Jelle' })).toBeNull();
  });

  it('hides accounts from the sidebar and shows them again from "2 hidden accounts"', () => {
    useMailPaneStore.setState({ hidden: ['w', 'h'] });
    render(<ul><MailAccounts /></ul>);
    expect(screen.getByRole('button', { name: /Jelle/ })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /Work/ })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: /2 hidden accounts/ }));
    expect(screen.getByRole('button', { name: /Work/ })).toBeInTheDocument();
    expect(screen.queryByText('2 hidden accounts')).toBeNull();
  });

  it('hides an account from its right-click menu', async () => {
    render(<ul><MailAccounts /></ul>);
    fireEvent.contextMenu(screen.getByRole('button', { name: /Work/ }));
    fireEvent.click(await screen.findByRole('menuitem', { name: 'Hide from the sidebar' }));
    await waitFor(() => expect(screen.queryByRole('button', { name: /Work/ })).toBeNull());
    expect(screen.getByText('1 hidden account')).toBeInTheDocument();
  });

  it('adds Find a folder past 20 folders, and Enter opens the first match', async () => {
    const many = Array.from({ length: 21 }, (_, i) => folder(`m${i}`, 'j', i === 7 ? 'Receipts 2025' : `Box ${i}`));
    api.listFolders.mockImplementation((acc: string) => Promise.resolve(acc === 'j' ? many : (FOLDERS[acc] ?? [])));
    render(<ul><MailAccounts /></ul>);
    const field = await screen.findByRole('searchbox', { name: 'Find a folder' });
    fireEvent.change(field, { target: { value: 'receipts' } });
    expect(screen.getAllByRole('link').map((a) => a.getAttribute('href'))).toEqual(['/mail/folders/m7', '/mail/folders/wr']);
    expect(screen.getByText('Work')).toBeInTheDocument();
    fireEvent.keyDown(field, { key: 'Enter' });
    expect(router.navigate).toHaveBeenCalledWith({ to: '/mail/folders/$folderId', params: { folderId: 'm7' } });
  });

  it('has no Find a folder with 20 folders or fewer', async () => {
    render(<ul><MailAccounts /></ul>);
    await waitFor(() => expect(api.listFolders).toHaveBeenCalledTimes(3));
    expect(screen.queryByRole('searchbox')).toBeNull();
  });

  it('makes a folder at the provider, inside a parent when asked', async () => {
    api.createFolder.mockResolvedValue(folder('n', 'j', 'Sports'));
    useMailPaneStore.setState({ open: 'j' });
    render(<ul><MailAccounts /></ul>);
    const list = await screen.findByRole('list', { name: 'Folders of Jelle' });
    fireEvent.click(within(list).getByRole('button', { name: 'New folder' }));
    fireEvent.change(screen.getByRole('textbox', { name: 'Name of the new folder' }), { target: { value: 'Sports' } });
    fireEvent.click(screen.getByRole('button', { name: 'Make' }));
    await waitFor(() => expect(api.createFolder).toHaveBeenCalledWith('j', 'Sports', ''));

    fireEvent.contextMenu(within(list).getByRole('link', { name: /School/ }));
    fireEvent.click(await screen.findByRole('menuitem', { name: 'New folder inside…' }));
    fireEvent.change(screen.getByRole('textbox', { name: 'Name of the new folder' }), { target: { value: 'Camp' } });
    fireEvent.click(screen.getByRole('button', { name: 'Make' }));
    await waitFor(() => expect(api.createFolder).toHaveBeenCalledWith('j', 'Camp', 'js'));
  });
});

describe('the Pinned section', () => {
  it('lists pins in the order pinned and adds the account where two names clash', async () => {
    useMailPaneStore.setState({ pins: ['wr', 'js', 'jr'] });
    render(<ul><PinnedFolders /></ul>);
    await waitFor(() => expect(screen.getAllByRole('link')).toHaveLength(3));
    expect(screen.getAllByRole('link').map((a) => a.textContent)).toEqual(['Receipts · Work2', 'School2', 'Receipts · Jelle2']);
  });

  it('pins from a folder’s menu and unpins from a pinned row', async () => {
    useMailPaneStore.setState({ open: 'j' });
    render(<ul><MailAccounts /></ul>);
    const list = await screen.findByRole('list', { name: 'Folders of Jelle' });
    fireEvent.contextMenu(within(list).getByRole('link', { name: /Receipts/ }));
    fireEvent.click(await screen.findByRole('menuitem', { name: 'Pin to the top' }));
    expect(useMailPaneStore.getState().pins).toEqual(['jr']);
    fireEvent.click(within(list).getByRole('button', { name: 'Unpin Receipts' }));
    expect(useMailPaneStore.getState().pins).toEqual([]);
  });
});
