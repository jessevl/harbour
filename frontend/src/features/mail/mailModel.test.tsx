/**
 * @file mailModel.test.tsx
 * @description The simpler mail model without a server: the Move menu offers the Inbox and Updates with "Always for this sender" and moves to a folder, a row's star and read buttons write the thread's flags, and Rules lists the built-in rule with the person's own (a rule that keeps mail in the Inbox says so) and moves them up and down, and marks a block, which Unblock deletes.
 */
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import type { ReactNode } from 'react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { MailAccount, MailFolder, MailRule, ThreadRow as Row } from '@/api/mailTypes';
import type { QuickActionChoice } from '@/api/types';
import { useAuthStore } from '@/stores/authStore';
import { useHouseholdStore } from '@/stores/householdStore';
import { useMailAccountsStore } from '@/stores/mailAccountsStore';
import { MoveMenu } from './MoveMenu';
import { RulesPage } from './RulesPage';
import { ThreadRow } from './ThreadRow';

const api = vi.hoisted(() => ({
  listFolders: vi.fn(),
  listAccounts: vi.fn(),
  subscribeMail: vi.fn(() => () => undefined),
  threadAction: vi.fn(),
  setThreadFlags: vi.fn(),
  getBox: vi.fn(),
  getFolderThreads: vi.fn(),
  getThread: vi.fn(),
  listRules: vi.fn(),
  orderRules: vi.fn(),
  patchRule: vi.fn(),
  deleteRule: vi.fn(),
  createFolder: vi.fn(),
}));
vi.mock('@/api/mailApi', () => api);
vi.mock('@/api/calendarApi', () => ({ responseStatus: () => null }));
vi.mock('@frameer/components', () => ({
  toastSuccess: vi.fn(),
  toastError: vi.fn(),
  ChromeIcon: () => <span />,
  // A row's menu is not under test here (threadMenu.test.ts and the e2e spec cover it).
  useContextMenu: () => ({ triggerProps: {}, open: () => false, close: () => undefined, isOpen: false, menu: null }),
  // The chip choice of a rule is not under test here.
  Select: () => null,
}));
vi.mock('@frameer/icons/LineIcon', () => ({ LineIcon: () => <span /> }));
vi.mock('@frameer/shell/AppLink', () => ({ AppLink: ({ href, children, ...rest }: { href: string; children: ReactNode }) => <a href={href} {...rest}>{children}</a> }));
vi.mock('@tanstack/react-router', () => ({ useLocation: () => ({ pathname: '/mail/inbox' }), useNavigate: () => vi.fn() }));
vi.mock('@frameer/shell/parts', async (original) => ({ ...(await original<object>()), StageCrumb: () => null }));

function account(id: string, over: Partial<MailAccount> = {}): MailAccount {
  return { id, address: `${id}@harbour.test`, name: id, owner: 'u', home: false, protocol: 'imap', auth: 'password', imap: null, smtp: null, state: 'ok', error: '', lastSyncAt: '', progress: null, lan: false, signature: '', signatureHtml: '', aliases: [], ...over };
}

function folder(id: string, acc: string, name: string, role: MailFolder['role'] = '', indexed = true): MailFolder {
  return { id, account: acc, path: name, name, role, indexed, count: 2, parent: '' };
}

function row(over: Partial<Row> = {}): Row {
  return { id: 't1', account: 'j', subject: 'Newsletter', who: 'School', participants: [], count: 1, unread: true, lastDate: '2026-11-09T08:12:00+01:00', snippet: '', chip: '', chipManual: false, inbox: true, folders: ['inbox'], hasAttachments: false, findings: { offered: 0, accepted: 0, kinds: [], line: '' }, muted: false, draft: false, flagged: false, home: false, snoozedUntil: '', woke: false, ...over };
}

/** The signed-in person has chosen `hover` for the row's tray (kept on the person, stores/myQuickActions). */
function chooseQuickActions(hover: QuickActionChoice['hover']): void {
  useAuthStore.setState({ me: { id: 'me', email: 'me@harbour.test', name: 'Me', initial: 'M' } });
  useHouseholdStore.setState({ household: { id: 'h', name: 'Home', timeZone: 'Europe/Amsterdam', people: [{ id: 'me', name: 'Me', initial: 'M', hue: 'blue', role: 'adult', admin: true, email: '', hasSignIn: true, birthDate: '', schoolGroup: '', quickActions: { hover, swipeRight: null, swipeLeft: null } }] } });
}

function rule(id: string, over: Partial<MailRule> = {}): MailRule {
  return { id, owner: 'u', account: '', order: 1, name: id, builtin: '', match: { from: [], listId: '', subject: '', automated: false, family: false }, action: { chip: 'updates', folder: '', to: '' }, enabled: true, ...over };
}

beforeEach(() => {
  vi.clearAllMocks();
  api.threadAction.mockResolvedValue(undefined);
  api.getBox.mockResolvedValue({ threads: [], next: '' });
  api.getThread.mockRejectedValue(new Error('not open'));
  useMailAccountsStore.setState({ accounts: [account('j', { name: 'Jelle' }), account('h', { home: true, owner: '' })], picked: '', folders: {} });
});

describe('moving a thread', () => {
  it('moves to Updates with "Always for this sender", and to a folder', async () => {
    useMailAccountsStore.setState({ folders: { j: [folder('ji', 'j', 'INBOX', 'inbox'), folder('ja', 'j', 'Archive', 'archive'), folder('js', 'j', 'School')] } });
    render(<MoveMenu thread={row()} toolClass="" />);
    fireEvent.click(screen.getByRole('button', { name: 'Move' }));
    expect(screen.getAllByRole('menuitemradio').map((item) => item.textContent)).toEqual(['Inbox' + 'now', 'Updates']);
    expect(screen.getByRole('menuitemradio', { name: /Inbox/ })).toHaveAttribute('aria-checked', 'true');
    fireEvent.click(screen.getByRole('checkbox', { name: 'Always for this sender' }));
    fireEvent.click(screen.getByRole('menuitemradio', { name: /Updates/ }));
    await waitFor(() => expect(api.threadAction).toHaveBeenCalledWith('t1', 'chip', { chip: 'updates', always: true }));

    fireEvent.click(screen.getByRole('button', { name: 'Move' }));
    const items = screen.getAllByRole('menuitem').map((item) => item.textContent);
    expect(items).toEqual(['Archive', 'School', 'Move to Home mailbox', 'Spam', 'Trash']);
    fireEvent.click(screen.getByRole('menuitem', { name: 'School' }));
    await waitFor(() => expect(api.threadAction).toHaveBeenCalledWith('t1', 'move', { folder: 'js' }));
  });

  it('leaves Spam out in Sent and Spam, and Trash out in Trash', () => {
    useMailAccountsStore.setState({ folders: { j: [folder('js', 'j', 'School')] } });
    const ends = (place: 'sent' | 'spam' | 'trash') => {
      const { unmount } = render(<MoveMenu thread={row({ inbox: false })} place={place} toolClass="" />);
      fireEvent.click(screen.getByRole('button', { name: 'Move' }));
      const items = screen.getAllByRole('menuitem').map((item) => item.textContent).filter((t) => t === 'Spam' || t === 'Trash');
      unmount();
      return items;
    };
    expect(ends('sent')).toEqual(['Trash']);
    expect(ends('spam')).toEqual(['Trash']);
    expect(ends('trash')).toEqual(['Spam']);
  });
});

describe('star and read on a row', () => {
  it('says which mailbox the thread is in when there is more than one, and nothing with one', () => {
    const { unmount } = render(
      <ul>
        <ThreadRow row={row({ account: 'h' })} href="/mail/inbox/t1" current={false} today="2026-11-09" order={{ current: [] }} selectable={false} phone={false} />
      </ul>,
    );
    expect(screen.getByTestId('row-account')).toHaveTextContent('Home mailbox');
    unmount();
    useMailAccountsStore.setState({ accounts: [account('j')] });
    render(
      <ul>
        <ThreadRow row={row()} href="/mail/inbox/t1" current={false} today="2026-11-09" order={{ current: [] }} selectable={false} phone={false} />
      </ul>,
    );
    expect(screen.queryByTestId('row-account')).toBeNull();
  });

  it('stars the thread and marks it read from the hover tray, outside the row’s link', async () => {
    chooseQuickActions(['star', 'read']);
    render(
      <ul>
        <ThreadRow row={row()} href="/mail/inbox/t1" current={false} today="2026-11-09" order={{ current: [] }} selectable={false} phone={false} />
      </ul>,
    );
    fireEvent.pointerEnter(screen.getByTestId('thread-row'));
    const link = screen.getByRole('link');
    const star = screen.getByRole('button', { name: 'Star' });
    expect(link).not.toContainElement(star);
    expect(star).toHaveAttribute('aria-pressed', 'false');
    fireEvent.click(star);
    await waitFor(() => expect(api.setThreadFlags).toHaveBeenCalledWith('t1', { flagged: true }));
    fireEvent.click(screen.getByRole('button', { name: 'Mark as read' }));
    await waitFor(() => expect(api.setThreadFlags).toHaveBeenCalledWith('t1', { seen: true }));
  });

  it('keeps Updates quiet and offers to take the star off (the same name, pressed) and mark unread', () => {
    chooseQuickActions(['star', 'read']);
    render(
      <ul>
        <ThreadRow row={row({ chip: 'updates', flagged: true, unread: false })} href="/mail/inbox/t1" current={false} today="2026-11-09" order={{ current: [] }} selectable={false} phone={false} />
      </ul>,
    );
    fireEvent.pointerEnter(screen.getByTestId('thread-row'));
    expect(screen.getByRole('button', { name: 'Star' })).toHaveAttribute('aria-pressed', 'true');
    expect(screen.getByRole('button', { name: 'Mark as unread' })).toBeInTheDocument();
    expect(screen.getByText('School').className).toContain('font-medium');
  });
});

describe('Rules', () => {
  it('lists the built-in rule beside the person’s own and the Home mailbox’s, says Inbox for one that keeps mail there, and moves one down', async () => {
    const updates = rule('u1', { name: 'Automated and bulk mail', builtin: 'updates', order: 1, match: { from: [], listId: '', subject: '', automated: true, family: false } });
    const family = rule('u2', { name: 'School', order: 2, match: { from: ['@school.example'], listId: '', subject: '', automated: false, family: false }, action: { chip: 'inbox', folder: '', to: '' } });
    const mine = rule('r1', { name: 'From news@school.example', order: 0, match: { from: ['news@school.example'], listId: '', subject: '', automated: false, family: false } });
    const home = rule('h1', { owner: '', account: 'h', name: 'Automated and bulk mail', builtin: 'updates' });
    api.listRules.mockResolvedValue([updates, family, mine, home]);
    api.orderRules.mockResolvedValue([updates, mine, family, home]);
    render(<RulesPage />);
    const yours = await screen.findByRole('region', { name: 'Your rules' });
    const rows = within(yours).getAllByTestId('rule');
    expect(rows.map((r) => r.querySelector('p')?.textContent)).toEqual(['From news@school.example', 'Automated and bulk mailBuilt-in', 'School']);
    expect(within(yours).getByText('From @school.example → Inbox')).toBeInTheDocument();
    expect(within(yours).getByText('Automated and bulk mail → Updates')).toBeInTheDocument();
    expect(within(yours).getByText('From news@school.example → Updates')).toBeInTheDocument();
    expect(within(yours).queryByRole('button', { name: 'Delete Automated and bulk mail' })).not.toBeInTheDocument();
    expect(within(yours).getByRole('button', { name: 'Delete From news@school.example' })).toBeInTheDocument();
    expect(within(yours).getByRole('button', { name: 'Move From news@school.example up' })).toBeDisabled();
    expect(screen.getByRole('region', { name: 'Home mailbox' })).toBeInTheDocument();
    fireEvent.click(within(yours).getByRole('button', { name: 'Move Automated and bulk mail down' }));
    await waitFor(() => expect(api.orderRules).toHaveBeenCalledWith(['r1', 'u2', 'u1']));
  });

  it('marks a block and unblocks it by deleting the rule', async () => {
    const block = rule('b1', { name: 'Block zoe@x.example', order: 0, match: { from: ['zoe@x.example'], listId: '', subject: '', automated: false, family: false }, action: { chip: '', folder: '', to: 'spam' } });
    api.listRules.mockResolvedValue([block, rule('u1', { name: 'Automated and bulk mail', builtin: 'updates', order: 1 })]);
    api.deleteRule.mockResolvedValue(undefined);
    render(<RulesPage />);
    const yours = await screen.findByRole('region', { name: 'Your rules' });
    expect(within(yours).getByText('Blocked')).toBeInTheDocument();
    expect(within(yours).getByText('From zoe@x.example → Spam')).toBeInTheDocument();
    fireEvent.click(within(yours).getByRole('button', { name: 'Unblock zoe@x.example' }));
    await waitFor(() => expect(api.deleteRule).toHaveBeenCalledWith('b1'));
    await waitFor(() => expect(screen.queryByText('Blocked')).not.toBeInTheDocument());
  });

  it('turns off a built-in rule', async () => {
    const updates = rule('u1', { name: 'Automated and bulk mail', builtin: 'updates' });
    api.listRules.mockResolvedValue([updates]);
    api.patchRule.mockResolvedValue({ ...updates, enabled: false });
    render(<RulesPage />);
    fireEvent.click(await screen.findByRole('checkbox', { name: 'Automated and bulk mail is on' }));
    await waitFor(() => expect(api.patchRule).toHaveBeenCalledWith('u1', { enabled: false }));
    await waitFor(() => expect(screen.getByRole('checkbox', { name: 'Automated and bulk mail is on' })).not.toBeChecked());
  });
});
