/**
 * @file dropRules.test.ts
 * @description The drop rules and the hint words: another account and the same folder are refused, the special folders map to their moves, a dinner swap writes the two days once each, an address is not added where it is.
 */
import { describe, expect, it } from 'vitest';
import type { Meal } from '@/api/davTypes';
import type { MailFolder } from '@/api/mailTypes';
import { addressHint, boxDrop, chipDrop, dinnerDrop, dinnerHint, folderDrop, homeDrop } from './dropRules';
import type { DraggedThread } from './payload';

const thread: DraggedThread = { id: 't1', account: 'a1', subject: 'Sports day', folders: ['f-inbox'], inbox: true, chip: '', home: false };
const folder = (patch: Partial<MailFolder>): MailFolder => ({ id: 'f1', account: 'a1', path: 'Receipts', name: 'Receipts', role: '', indexed: false, count: 0, parent: '', ...patch });
const meal = (id: string, date: string, dish: string): Meal => ({ id, date, dish, cook: 'p1', verb: 'cooks', anyone: false, noCooking: false, reason: '' });

describe('folderDrop', () => {
  it('moves to an ordinary folder of the same account', () => {
    expect(folderDrop(thread, folder({}))).toEqual({ move: { folder: 'f1', name: 'Receipts' }, hint: 'Move to Receipts', refused: false });
  });
  it('refuses another account in words', () => {
    expect(folderDrop(thread, folder({ account: 'a2' }))).toEqual({ hint: 'This folder is in another account', refused: true });
  });
  it('refuses the folder the thread is in', () => {
    expect(folderDrop({ ...thread, folders: ['f1'] }, folder({}))).toMatchObject({ refused: true, hint: 'Already in Receipts' });
  });
  it('refuses Sent and Drafts', () => {
    expect(folderDrop(thread, folder({ role: 'sent', name: 'Sent' })).refused).toBe(true);
    expect(folderDrop(thread, folder({ role: 'drafts', name: 'Drafts' })).refused).toBe(true);
  });
  it('maps Inbox, Junk and Trash to the account moves', () => {
    expect(folderDrop({ ...thread, inbox: false, folders: [] }, folder({ id: 'i', role: 'inbox', name: 'INBOX' }))).toMatchObject({ move: { to: 'inbox' } });
    expect(folderDrop(thread, folder({ role: 'junk' }))).toMatchObject({ move: { to: 'spam' } });
    expect(folderDrop(thread, folder({ role: 'trash' }))).toMatchObject({ move: { to: 'trash' } });
  });
});

describe('boxDrop and chipDrop', () => {
  it('moves to the Inbox only what is not in it', () => {
    expect(boxDrop({ ...thread, inbox: false }, 'inbox')).toEqual({ hint: 'Move to the Inbox', refused: false });
    expect(boxDrop(thread, 'inbox').refused).toBe(true);
  });
  it('archives only Inbox mail', () => {
    expect(boxDrop(thread, 'archive')).toEqual({ hint: 'Archive', refused: false });
    expect(boxDrop({ ...thread, inbox: false }, 'archive').refused).toBe(true);
    expect(boxDrop(thread, 'spam').hint).toBe('Move to Spam');
    expect(boxDrop(thread, 'trash').hint).toBe('Move to Trash');
  });
  it('puts Inbox mail under Updates and brings it back, never where it is already', () => {
    expect(chipDrop(thread, 'updates')).toEqual({ hint: 'Show under Updates', refused: false });
    expect(chipDrop(thread, 'inbox')).toEqual({ hint: 'Already in the Inbox', refused: true });
    expect(chipDrop({ ...thread, chip: 'updates' }, 'updates').refused).toBe(true);
    expect(chipDrop({ ...thread, chip: 'updates' }, 'inbox')).toEqual({ hint: 'Show in the Inbox', refused: false });
    expect(chipDrop({ ...thread, inbox: false }, 'updates').refused).toBe(true);
  });
});

describe('dinnerDrop', () => {
  const pasta = meal('m1', '2026-11-09', 'Pasta');
  const soup = meal('m2', '2026-11-10', 'Soup');
  it('swaps two dinners with two writes that keep each id on its own day', () => {
    const writes = dinnerDrop(pasta, soup, '2026-11-10');
    expect(writes).toHaveLength(2);
    expect(writes[0]).toMatchObject({ id: 'm1', input: { date: '2026-11-09', dish: 'Soup' } });
    expect(writes[1]).toMatchObject({ id: 'm2', input: { date: '2026-11-10', dish: 'Pasta' } });
  });
  it('moves to an empty day with one write', () => {
    expect(dinnerDrop(pasta, undefined, '2026-11-12')).toEqual([{ id: 'm1', input: expect.objectContaining({ date: '2026-11-12', dish: 'Pasta' }) }]);
  });
  it('does nothing on its own day', () => {
    expect(dinnerDrop(pasta, pasta, '2026-11-09')).toEqual([]);
    expect(dinnerHint(pasta, pasta, '2026-11-09', 'Mon 9 Nov').refused).toBe(true);
  });
  it('words a swap and a move', () => {
    expect(dinnerHint(pasta, soup, '2026-11-10', 'Tue 10 Nov').hint).toBe('Swap with Tue 10 Nov');
    expect(dinnerHint(pasta, undefined, '2026-11-12', 'Thu 12 Nov').hint).toBe('Move to Thu 12 Nov');
  });
});

describe('addressHint', () => {
  it('adds, moves and refuses', () => {
    expect(addressHint('cc', undefined, false, 'Koos')).toEqual({ hint: 'Add to Cc', refused: false });
    expect(addressHint('cc', 'to', false, 'Koos')).toEqual({ hint: 'Move to Cc', refused: false });
    expect(addressHint('to', 'to', false, 'Koos').refused).toBe(true);
    expect(addressHint('bcc', undefined, true, 'Koos').hint).toBe('Koos is already in Bcc');
  });
});

describe('homeDrop', () => {
  it('moves mail of a personal account into the Home mailbox', () => {
    expect(homeDrop(thread)).toEqual({ hint: 'Move to the Home mailbox', refused: false });
  });
  it('refuses a Home thread and a thread whose mail all stays (Sent, Drafts, Trash, Spam)', () => {
    expect(homeDrop({ ...thread, home: true }).refused).toBe(true);
    expect(homeDrop({ ...thread, folders: ['sent', 'trash'] }).refused).toBe(true);
    expect(homeDrop({ ...thread, folders: ['sent', 'inbox'] }).refused).toBe(false);
  });
});
