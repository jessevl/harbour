/**
 * @file threadMenu.test.ts
 * @description The thread row's menu as a list: the order and keys of its items, Mute or Unmute, Wake now for a waiting thread, Spam, Block sender and Delete only where they make sense, Archive or Back to Inbox, Show under only for the Inbox with the current chip checked, a folder list that appears once the folders are loaded, Share or Stop sharing, and that each item runs its action.
 * Used by: the test run.
 */
import { describe, expect, it, vi } from 'vitest';
import type { MailFolder, ThreadRow } from '@/api/mailTypes';
import { threadMenu, type ThreadMenuActions } from './threadMenu';

const row = (over: Partial<ThreadRow> = {}): ThreadRow => ({
  id: 't1',
  account: 'a1',
  subject: 'Sports day',
  who: 'De Berkhof',
  participants: [],
  count: 1,
  unread: true,
  lastDate: '2026-11-04T08:00:00Z',
  snippet: '',
  chip: '',
  chipManual: false,
  inbox: true,
  folders: [],
  hasAttachments: false,
  findings: {} as ThreadRow['findings'],
  muted: false,
  draft: false,
  flagged: false,
  home: false,
  snoozedUntil: '',
  woke: false,
  ...over,
});
const folder = (id: string, name: string, role: MailFolder['role'] = ''): MailFolder => ({ id, account: 'a1', path: name, name, role, indexed: true, count: 0, parent: '' });
const actions = (): ThreadMenuActions => ({ open: vi.fn(), reply: vi.fn(), flags: vi.fn(), archive: vi.fn(), snooze: vi.fn(), pickSnooze: vi.fn(), wake: vi.fn(), mute: vi.fn(), move: vi.fn(), chip: vi.fn(), moveHome: vi.fn(), makeEvent: vi.fn(), print: vi.fn(), block: vi.fn() });
const ids = (items: { id: string }[]) => items.map((i) => i.id);

describe('threadMenu', () => {
  it('lists an Inbox thread top to bottom with the keys the mail page binds', () => {
    const items = threadMenu(row(), { folders: [folder('f1', 'Receipts')], actions: actions() });
    expect(ids(items)).toEqual(['open', 'reply', 'reply-all', 'forward', 'read', 'star', 'archive', 'move', 'chip-inbox', 'chip-updates', 'mute', 'make-event', 'print', 'spam', 'delete']);
    expect(items.filter((i) => i.hint).map((i) => `${i.id}:${i.hint}`)).toEqual(['reply:R', 'reply-all:A', 'forward:F', 'archive:E', 'mute:M']);
    expect(items.find((i) => i.id === 'delete')?.variant).toBe('danger');
  });

  it('says read or unread, and star or remove star, from the thread', () => {
    const items = threadMenu(row({ unread: false, flagged: true }), { folders: undefined, actions: actions() });
    expect(items.find((i) => i.id === 'read')?.label).toBe('Mark as unread');
    expect(items.find((i) => i.id === 'star')?.label).toBe('Remove star');
  });

  it('offers Move to Home mailbox only where it is allowed, and it moves the thread', () => {
    const a = actions();
    expect(ids(threadMenu(row(), { folders: undefined, actions: a }))).not.toContain('home');
    const item = threadMenu(row(), { folders: undefined, actions: a, canHome: true }).find((i) => i.id === 'home');
    expect(item?.label).toBe('Move to Home mailbox');
    item?.onClick();
    expect(a.moveHome).toHaveBeenCalled();
  });

  it('checks Inbox or Updates under Show in, and has them only for the Inbox', () => {
    const updates = threadMenu(row({ chip: 'updates' }), { folders: undefined, actions: actions() });
    expect(updates.filter((i) => i.checked).map((i) => i.id)).toEqual(['chip-updates']);
    expect(updates.find((i) => i.id === 'chip-inbox')?.heading).toBe('Show in');
    expect(ids(updates).filter((id) => id.startsWith('chip-'))).toEqual(['chip-inbox', 'chip-updates']);
    expect(threadMenu(row({ chip: '' }), { folders: undefined, actions: actions() }).filter((i) => i.checked).map((i) => i.id)).toEqual(['chip-inbox']);
    const archived = threadMenu(row({ inbox: false }), { folders: undefined, actions: actions() });
    expect(ids(archived)).not.toContain('chip-inbox');
    expect(ids(archived)).not.toContain('archive');
    expect(archived.find((i) => i.id === 'inbox')?.label).toBe('Back to Inbox');
  });

  it('offers Back to Inbox only where the thread has been outside Sent and Drafts', () => {
    const roleFolder = (id: string, role: MailFolder['role']): MailFolder => ({ ...folder(id, id), role });
    const known = [roleFolder('fs', 'sent'), roleFolder('fa', 'archive'), roleFolder('fd', 'drafts')];
    // Mail of one's own in Sent: it never was in the Inbox, in the box or in a search.
    expect(ids(threadMenu(row({ inbox: false, folders: ['fs'] }), { folders: known, place: 'sent', actions: actions() }))).not.toContain('inbox');
    expect(ids(threadMenu(row({ inbox: false, folders: ['fs'] }), { folders: undefined, place: 'sent', actions: actions() }))).not.toContain('inbox');
    expect(ids(threadMenu(row({ inbox: false, folders: ['fs'] }), { folders: known, actions: actions() }))).not.toContain('inbox');
    // An archived conversation with a reply in Sent, seen from Sent, can go back.
    expect(ids(threadMenu(row({ inbox: false, folders: ['fs', 'fa'] }), { folders: known, place: 'sent', actions: actions() }))).toContain('inbox');
    expect(ids(threadMenu(row({ inbox: false, folders: ['fa'] }), { folders: known, place: 'archive', actions: actions() }))).toContain('inbox');
    // Delete is still there in Sent.
    expect(ids(threadMenu(row({ inbox: false, folders: ['fs'] }), { folders: known, place: 'sent', actions: actions() }))).toContain('delete');
  });

  it('offers the account folders under Move to folder once they are loaded, and leaves the item out before', () => {
    expect(ids(threadMenu(row(), { folders: undefined, actions: actions() }))).not.toContain('move');
    const items = threadMenu(row(), { folders: [folder('f1', 'Receipts'), folder('f9', 'Other'), { ...folder('x', 'Elsewhere'), account: 'a2' }], actions: actions() });
    expect((items.find((i) => i.id === 'move')?.children ?? []).map((c) => c.label)).toEqual(['Other', 'Receipts']);
  });

  it('runs the action of each item', () => {
    const a = actions();
    const items = threadMenu(row(), { folders: [folder('f1', 'Receipts')], actions: a });
    const run = (id: string) => items.find((i) => i.id === id)?.onClick();
    run('reply-all');
    run('archive');
    run('chip-updates');
    run('spam');
    run('delete');
    run('make-event');
    run('print');
    items.find((i) => i.id === 'move')?.children?.[0]?.onClick();
    expect(a.reply).toHaveBeenCalledWith('reply-all');
    expect(a.archive).toHaveBeenCalled();
    expect(a.chip).toHaveBeenCalledWith('updates');
    expect(a.move).toHaveBeenCalledWith({ to: 'spam' });
    expect(a.move).toHaveBeenCalledWith({ to: 'trash' });
    expect(a.move).toHaveBeenCalledWith({ folder: 'f1', name: 'Receipts' });
    expect(a.makeEvent).toHaveBeenCalled();
    expect(a.print).toHaveBeenCalled();
  });

  it('offers Snooze with its ready times and a picker for an Inbox thread, and runs them', () => {
    const a = actions();
    const now = new Date('2026-11-05T09:00:00+01:00');
    const items = threadMenu(row(), { folders: undefined, actions: a, snooze: { now, tz: 'Europe/Amsterdam' } });
    expect(ids(items).slice(5, 9)).toEqual(['star', 'archive', 'snooze', 'chip-inbox']);
    const kids = items.find((i) => i.id === 'snooze')?.children ?? [];
    expect(kids.map((c) => c.label)).toEqual(['Later today 18:00', 'Tomorrow 07:30', 'Saturday 09:00', 'Monday 07:30', 'Pick a time…']);
    kids[1]?.onClick();
    kids[4]?.onClick();
    expect(a.snooze).toHaveBeenCalledWith('2026-11-06T07:30:00+01:00');
    expect(a.pickSnooze).toHaveBeenCalled();
  });

  it('leaves Snooze out of a thread that is not in the Inbox and not waiting, and keeps it for one that waits', () => {
    const ctx = { folders: undefined, actions: actions(), snooze: { now: new Date(), tz: 'Europe/Amsterdam' } };
    expect(ids(threadMenu(row({ inbox: false }), ctx))).not.toContain('snooze');
    expect(ids(threadMenu(row({ inbox: false, snoozedUntil: '2026-11-09T07:30:00+01:00' }), ctx))).toContain('snooze');
  });

  it('offers Select, after Open, only where the caller gives a way to start selecting (a phone)', () => {
    expect(ids(threadMenu(row(), { folders: undefined, actions: actions() }))).not.toContain('select');
    const a = { ...actions(), select: vi.fn() };
    const items = threadMenu(row(), { folders: undefined, actions: a });
    expect(ids(items).slice(0, 3)).toEqual(['open', 'select', 'reply']);
    items.find((i) => i.id === 'select')?.onClick();
    expect(a.select).toHaveBeenCalled();
  });
});

describe('threadMenu: mute, Wake now and the place', () => {
  it('mutes or unmutes from the thread’s state', () => {
    const a = actions();
    const item = threadMenu(row(), { folders: undefined, actions: a }).find((i) => i.id === 'mute');
    expect(item?.label).toBe('Mute');
    item?.onClick();
    expect(a.mute).toHaveBeenCalled();
    expect(threadMenu(row({ muted: true }), { folders: undefined, actions: a }).find((i) => i.id === 'mute')?.label).toBe('Unmute');
  });

  it('offers Wake now under Snooze for a thread that waits, and not for one that does not', () => {
    const a = actions();
    const snooze = { now: new Date('2026-11-05T09:00:00+01:00'), tz: 'Europe/Amsterdam' };
    const waiting = threadMenu(row({ inbox: false, snoozedUntil: '2026-11-09T07:30:00+01:00' }), { folders: undefined, actions: a, snooze });
    const kids = waiting.find((i) => i.id === 'snooze')?.children ?? [];
    expect(kids.map((c) => c.label).at(-1)).toBe('Wake now');
    kids.at(-1)?.onClick();
    expect(a.wake).toHaveBeenCalled();
    const fresh = threadMenu(row(), { folders: undefined, actions: a, snooze });
    expect((fresh.find((i) => i.id === 'snooze')?.children ?? []).map((c) => c.id)).not.toContain('snooze-wake');
  });

  it('leaves Spam out of Sent, Drafts and Spam, and Delete out of Trash', () => {
    const at = (place: 'sent' | 'drafts' | 'spam' | 'trash' | 'inbox' | 'folder') => ids(threadMenu(row({ inbox: place === 'inbox' }), { folders: undefined, actions: actions(), place })).filter((id) => id === 'spam' || id === 'delete');
    expect(at('sent')).toEqual(['delete']);
    expect(at('drafts')).toEqual(['delete']);
    expect(at('spam')).toEqual(['delete']);
    expect(at('trash')).toEqual(['spam']);
    expect(at('inbox')).toEqual(['spam', 'delete']);
    expect(at('folder')).toEqual(['spam', 'delete']);
    const trash = threadMenu(row({ inbox: false }), { folders: undefined, actions: actions(), place: 'trash' });
    expect(trash.find((i) => i.id === 'spam')?.divider).toBe(true);
  });
});

describe('threadMenu: Block sender', () => {
  const people = [
    { name: 'Jelle', address: 'jelle@x.test', me: true, card: '', hue: null },
    { name: 'Zoe Zee', address: 'zoe@x.test', me: false, card: '', hue: null },
  ];

  it('names the sender, sits between Spam and Delete, and asks through its action', () => {
    const a = actions();
    const items = threadMenu(row({ participants: people }), { folders: undefined, actions: a, place: 'inbox' });
    expect(ids(items).slice(-3)).toEqual(['spam', 'block', 'delete']);
    const block = items.find((i) => i.id === 'block');
    expect(block?.label).toBe('Block Zoe Zee…');
    expect(block?.line).toBe('shield');
    block?.onClick();
    expect(a.block).toHaveBeenCalled();
  });

  it('is left out in Sent and Drafts, and for a thread only the person wrote', () => {
    expect(ids(threadMenu(row({ participants: people }), { folders: undefined, actions: actions(), place: 'sent' }))).not.toContain('block');
    expect(ids(threadMenu(row({ participants: people }), { folders: undefined, actions: actions(), place: 'drafts' }))).not.toContain('block');
    expect(ids(threadMenu(row({ participants: people.slice(0, 1) }), { folders: undefined, actions: actions() }))).not.toContain('block');
    expect(ids(threadMenu(row({ participants: people }), { folders: undefined, actions: actions(), place: 'spam' }))).toContain('block');
  });
});

describe('threadMenu: icons', () => {
  it('gives every item and every submenu item a line icon', () => {
    const missing = (items: { id: string; line?: string; children?: { id: string; line?: string }[] }[]): string[] => items.flatMap((i) => [...(i.line ? [] : [i.id]), ...missing(i.children ?? [])]);
    const a = actions();
    a.select = vi.fn();
    const ctx = { folders: [folder('f1', 'Receipts')], actions: a, canHome: true, snooze: { now: new Date('2026-11-04T08:00:00Z'), tz: 'Europe/Amsterdam' } };
    expect(missing(threadMenu(row(), ctx))).toEqual([]);
    expect(missing(threadMenu(row({ unread: false, flagged: true, inbox: false }), ctx))).toEqual([]);
  });
});
