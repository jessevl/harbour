/**
 * @file ThreadRow.test.tsx
 * @description A list row on its one grid: at rest the end column has the time, the paperclip and a kept star; while the pointer is on the row the person's quick actions (kept on the person, the defaults until they choose) take that column's place, leaving out what the row has no use for there, and never on a phone. The account tag appears only for the Home mailbox and secondary accounts; Compact is one line, Comfortable three lines.
 */
import { fireEvent, render, screen } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { QuickActionChoice } from '@/api/types';
import type { ThreadRow } from '@/api/mailTypes';
import type { Place } from '@/lib/mailSelection';
import { useAuthStore } from '@/stores/authStore';
import { useHouseholdStore } from '@/stores/householdStore';
import { useMailAccountsStore } from '@/stores/mailAccountsStore';
import { useMailPrefs } from '@/stores/mailPrefsStore';
import { useMailSelectionStore } from '@/stores/mailSelectionStore';
import { ThreadRow as Row } from './ThreadRow';

const mail = vi.hoisted(() => ({ archive: vi.fn(() => Promise.resolve()), move: vi.fn(() => Promise.resolve()), setFlags: vi.fn(() => Promise.resolve()), prefetch: vi.fn() }));
vi.mock('@/stores/mailStore', () => ({ useMailStore: { getState: () => mail } }));
vi.mock('@frameer/components', () => ({ ChromeIcon: () => <span />, toastSuccess: vi.fn(), toastError: vi.fn(), useContextMenu: () => ({ triggerProps: {}, open: () => false, close: () => undefined, isOpen: false, menu: null }) }));
vi.mock('@frameer/icons/LineIcon', () => ({ LineIcon: () => <span /> }));
vi.mock('@frameer/shell/AppLink', () => ({ AppLink: (p: { href: string; children: React.ReactNode; className?: string; title?: string }) => <a href={p.href} className={p.className} title={p.title}>{p.children}</a> }));
vi.mock('@/api/mailApi', () => ({ listFolders: vi.fn(() => Promise.resolve([])), subscribeMail: vi.fn(() => () => undefined) }));

const row = (over: Partial<ThreadRow> = {}): ThreadRow => ({ id: 't1', account: 'own', subject: 'Subject', who: 'Mila', participants: [], count: 1, unread: false, flagged: false, inbox: true, snoozedUntil: '', chip: '', folders: [], lastDate: '2026-11-09T08:00:00+01:00', snippet: 'The snippet', ...over }) as ThreadRow;
const show = (r: ThreadRow, { phone = false, current = false, place }: { phone?: boolean; current?: boolean; place?: Place } = {}) =>
  render(<ul><Row row={r} href="/mail/inbox/t1" current={current} today="2026-11-09" order={{ current: ['t1'] }} selectable phone={phone} place={place} /></ul>);
const account = (id: string, home: boolean, name: string) => ({ id, home, name, address: `${id}@example.org` }) as never;
const hover = () => fireEvent.pointerEnter(screen.getByTestId('thread-row'));
const tray = () => screen.queryByRole('group', { name: 'Quick actions for Subject' });
const trayLabels = () => [...(tray()?.querySelectorAll('button') ?? [])].map((b) => b.getAttribute('aria-label'));

function choose(choice: QuickActionChoice): void {
  useAuthStore.setState({ me: { id: 'me', email: 'me@example.org', name: 'Me', initial: 'M' } });
  useHouseholdStore.setState({ household: { id: 'h', name: 'Home', timeZone: 'Europe/Amsterdam', people: [{ id: 'me', name: 'Me', initial: 'M', hue: 'blue', role: 'adult', admin: true, email: '', hasSignIn: true, birthDate: '', schoolGroup: '', quickActions: choice }] } });
}

beforeEach(() => {
  vi.clearAllMocks();
  useMailPrefs.setState({ listDensity: 'comfortable' });
  useMailSelectionStore.setState({ ids: [], anchor: null, selecting: false });
  useMailAccountsStore.setState({ accounts: [account('own', false, 'Jelle'), account('home', true, 'Home')], folders: { own: [] } });
  useAuthStore.setState({ me: null });
  useHouseholdStore.setState({ household: null });
});

describe('the end column', () => {
  it('has the time, the paperclip of a thread with an attachment and a kept star, in both densities', () => {
    const { unmount } = show(row({ hasAttachments: true, flagged: true }));
    expect(document.querySelector('[data-time]')).toHaveTextContent('08:00');
    expect(screen.getByTestId('row-attach')).toBeInTheDocument();
    expect(screen.getByTestId('row-starred')).toBeInTheDocument();
    unmount();
    useMailPrefs.setState({ listDensity: 'compact' });
    const again = show(row({ hasAttachments: true }));
    expect(screen.getByTestId('row-attach')).toBeInTheDocument();
    expect(screen.queryByTestId('row-starred')).toBeNull();
    again.unmount();
    show(row({ hasAttachments: false }));
    expect(screen.queryByTestId('row-attach')).toBeNull();
  });
});

describe('quick actions', () => {
  it('wait for the pointer, then take the end column’s place: the defaults, then the menu', () => {
    show(row({ unread: true }));
    expect(tray()).toBeNull();
    hover();
    expect(trayLabels()).toEqual(['Archive', 'Mark as read', 'Snooze', 'Delete', 'Actions for Subject']);
    expect(document.querySelector('[data-time]')).toBeNull();
    fireEvent.pointerLeave(screen.getByTestId('thread-row'));
    expect(tray()).toBeNull();
    expect(document.querySelector('[data-time]')).not.toBeNull();
  });
  it('are the person’s own choice, and run on the row', () => {
    choose({ hover: ['star', 'spam'], swipeRight: null, swipeLeft: null });
    show(row());
    hover();
    expect(trayLabels()).toEqual(['Star', 'Spam', 'Actions for Subject']);
    fireEvent.click(screen.getByRole('button', { name: 'Star' }));
    expect(mail.setFlags).toHaveBeenCalledWith('t1', { flagged: true });
    fireEvent.click(screen.getByRole('button', { name: 'Spam' }));
    expect(mail.move).toHaveBeenCalledWith('t1', { to: 'spam' });
  });
  it('leave out what the row has no use for in its place, and say what Read does now', () => {
    show(row(), { place: 'trash' });
    hover();
    expect(trayLabels()).not.toContain('Delete');
    expect(trayLabels()).toContain('Mark as unread');
  });
  it('archive an Inbox thread', () => {
    show(row());
    hover();
    fireEvent.click(screen.getByRole('button', { name: 'Archive' }));
    expect(mail.archive).toHaveBeenCalledWith('t1');
  });
  it('can be none at all: the menu stays', () => {
    choose({ hover: [], swipeRight: null, swipeLeft: null });
    show(row());
    hover();
    expect(trayLabels()).toEqual(['Actions for Subject']);
  });
  it('are on the open thread’s row too', () => {
    show(row(), { current: true });
    hover();
    expect(trayLabels()).toEqual(['Archive', 'Mark as unread', 'Snooze', 'Delete', 'Actions for Subject']);
  });
  it('are not on a phone, which swipes instead', () => {
    show(row(), { phone: true });
    hover();
    expect(tray()).toBeNull();
  });
});

describe('the avatar, which is also the checkbox', () => {
  it('shows a checkbox once something is selected', () => {
    useMailSelectionStore.setState({ ids: ['t1'] });
    show(row());
    expect(screen.getByRole('checkbox', { name: 'Select Subject' })).toBeChecked();
    expect(screen.getByTestId('thread-row')).toHaveAttribute('data-selected', 'true');
  });
  it('puts the checkbox in the avatar’s place, with no room kept for it beside the avatar', () => {
    show(row());
    const box = screen.getByRole('checkbox', { name: 'Select Subject' });
    const lead = box.closest('[data-lead]');
    expect(lead?.querySelector('[data-avatar], [aria-hidden]')).not.toBeNull();
    expect(document.querySelectorAll('[data-lead]')).toHaveLength(1);
    // The link starts with the words: the lead stands before it, not as an extra column inside.
    expect(screen.getByRole('link').firstElementChild).toHaveAttribute('data-words');
  });
  it('selects when the checkbox is pressed', () => {
    show(row());
    fireEvent.click(screen.getByRole('checkbox', { name: 'Select Subject' }));
    expect(useMailSelectionStore.getState().ids).toEqual(['t1']);
  });
  it('keeps the avatar inside the link on a phone until Select mode', () => {
    const { unmount } = show(row(), { phone: true });
    expect(screen.queryByRole('checkbox')).toBeNull();
    expect(screen.getByRole('link').querySelector('[data-lead]')).not.toBeNull();
    unmount();
    useMailSelectionStore.setState({ selecting: true });
    show(row(), { phone: true });
    expect(screen.getByRole('checkbox', { name: 'Select Subject' })).not.toBeChecked();
    expect(screen.getByRole('link').querySelector('[data-lead]')).toBeNull();
  });
  it('moves the unread dot to the time', () => {
    show(row({ unread: true }));
    expect(screen.getByTestId('row-unread').nextElementSibling).toHaveAttribute('data-time');
  });
});

describe('the account tag', () => {
  it('is not on the main account, is on the Home mailbox', () => {
    const { unmount } = show(row());
    expect(screen.queryByTestId('row-account')).toBeNull();
    unmount();
    show(row({ account: 'home' }));
    expect(screen.getByTestId('row-account')).toHaveTextContent('Home mailbox');
  });
});

describe('density', () => {
  const words = () => document.querySelector('[data-words]');
  it('is one line when compact: sender, then subject and snippet together, then the time', () => {
    useMailPrefs.setState({ listDensity: 'compact' });
    show(row());
    expect(words()?.textContent).toBe('MilaSubject — The snippet');
    expect(document.querySelector('[data-time]')).toHaveTextContent('08:00');
    expect(screen.getByRole('checkbox', { name: 'Select Subject' })).toBeInTheDocument();
  });
  it('has no blank line when there is no snippet: the row is as tall as what it shows', () => {
    show(row({ snippet: '' }));
    expect(words()?.children).toHaveLength(2);
  });
  it('has three lines on a desktop when comfortable: who, the subject, then the preview in the muted ink', () => {
    show(row());
    const lines = words()?.children;
    expect(lines).toHaveLength(3);
    expect(lines?.[1]).toHaveTextContent(/^Subject$/);
    expect(lines?.[2]).toHaveTextContent('The snippet');
    expect(lines?.[2]?.className).toContain('text-[var(--ink-2)]');
  });
  it('keeps the preview on a line of its own on a phone', () => {
    show(row(), { phone: true });
    expect(words()?.children).toHaveLength(3);
  });
  it('says the full date as the row’s tooltip, since the quick actions cover the date', () => {
    show(row({ lastDate: '2026-11-05T08:00:00+01:00' }));
    expect(screen.getByRole('link').getAttribute('title')).toBe('Thu 5 Nov, 08:00');
  });
});
