/**
 * @file mailSelection.test.ts
 * @description The selection rules: toggling, the Shift range from the anchor in either direction, all on the page, the cap of 100, pruning what left the list, and the bar's choices in the Inbox, Sent, Trash and Archive.
 */
import { describe, expect, it } from 'vitest';
import type { MailFolder, ThreadRow } from '@/api/mailTypes';
import { all, barChoices, canReturnToInbox, NO_SELECTION, placeOf, prune, range, SELECT_MAX, toggle } from './mailSelection';

const ORDER = ['a', 'b', 'c', 'd', 'e'];
const row = (patch: Partial<ThreadRow> = {}): ThreadRow => ({ inbox: true, snoozedUntil: '', ...patch }) as ThreadRow;

describe('toggle', () => {
  it('adds, then removes, and the toggled row is the anchor', () => {
    const one = toggle(NO_SELECTION, 'b');
    expect(one).toEqual({ ids: ['b'], anchor: 'b' });
    expect(toggle(one, 'd')).toEqual({ ids: ['b', 'd'], anchor: 'd' });
    expect(toggle(toggle(one, 'd'), 'b')).toEqual({ ids: ['d'], anchor: 'b' });
  });

  it('stops at the most one request takes', () => {
    const full = { ids: Array.from({ length: SELECT_MAX }, (_, i) => `t${i}`), anchor: 't0' };
    expect(toggle(full, 'more')).toBe(full);
  });
});

describe('range', () => {
  it('selects from the anchor down or up, both ends included, in list order', () => {
    const start = toggle(NO_SELECTION, 'b');
    expect(range(start, ORDER, 'd').ids).toEqual(['b', 'c', 'd']);
    expect(range(toggle(NO_SELECTION, 'd'), ORDER, 'b').ids).toEqual(['d', 'b', 'c']);
    expect(range(start, ORDER, 'd').anchor).toBe('d');
  });

  it('keeps what was selected and does not repeat it', () => {
    const s = toggle(toggle(NO_SELECTION, 'e'), 'a');
    expect(range(s, ORDER, 'c').ids).toEqual(['e', 'a', 'b', 'c']);
  });

  it('selects the row alone without an anchor, or when the anchor has left', () => {
    expect(range(NO_SELECTION, ORDER, 'c').ids).toEqual(['c']);
    expect(range({ ids: ['zz'], anchor: 'zz' }, ORDER, 'c').ids).toEqual(['zz', 'c']);
    expect(range(NO_SELECTION, ORDER, 'nope')).toBe(NO_SELECTION);
  });
});

describe('all and prune', () => {
  it('selects the page, up to the cap', () => {
    expect(all(ORDER).ids).toEqual(ORDER);
    expect(all(Array.from({ length: 150 }, (_, i) => `t${i}`)).ids).toHaveLength(SELECT_MAX);
    expect(all([])).toEqual(NO_SELECTION);
  });

  it('drops the threads that left the list and moves the anchor', () => {
    const s = { ids: ['a', 'b', 'c'], anchor: 'c' };
    expect(prune(s, ['a', 'b', 'c', 'd'])).toBe(s);
    expect(prune(s, ['a', 'b'])).toEqual({ ids: ['a', 'b'], anchor: 'b' });
    expect(prune(s, [])).toEqual(NO_SELECTION);
  });
});

describe('barChoices', () => {
  it('offers everything for Inbox mail', () => {
    expect(barChoices([row(), row()], 'inbox')).toEqual({ archive: true, inbox: false, move: true, star: true, read: true, snooze: true, trash: true });
  });

  it('offers no Archive, Snooze or moves in Sent, but still the star, read and Trash', () => {
    expect(barChoices([row({ inbox: false })], 'sent')).toEqual({ archive: false, inbox: false, move: false, star: true, read: true, snooze: false, trash: true });
  });

  it('offers no Trash in Trash, and Back to the Inbox instead of Archive', () => {
    const c = barChoices([row({ inbox: false })], 'trash');
    expect(c.trash).toBe(false);
    expect(c.archive).toBe(false);
    expect(c.inbox).toBe(true);
    expect(c.snooze).toBe(false);
  });

  it('lets a snoozed thread be snoozed again, and offers Archive when any selected thread is in the Inbox', () => {
    expect(barChoices([row({ inbox: false, snoozedUntil: '2026-11-09T07:30:00+01:00' })], 'snoozed')).toMatchObject({ snooze: true, inbox: false });
    expect(barChoices([row({ inbox: false }), row()], 'folder').archive).toBe(true);
  });
});

describe('placeOf', () => {
  const folders = [{ id: 'f1', role: 'junk' }, { id: 'f2', role: '' }, { id: 'f3', role: 'sent' }] as MailFolder[];
  it('names a box as itself and a folder by its role', () => {
    expect(placeOf({ kind: 'box', box: 'trash' }, folders)).toBe('trash');
    expect(placeOf({ kind: 'folder', folder: 'f1' }, folders)).toBe('spam');
    expect(placeOf({ kind: 'folder', folder: 'f2' }, folders)).toBe('folder');
    expect(placeOf({ kind: 'folder', folder: 'f3' }, folders)).toBe('sent');
    expect(placeOf({ kind: 'folder', folder: 'unloaded' }, folders)).toBe('folder');
  });
});

describe('canReturnToInbox', () => {
  const folder = (id: string, role: MailFolder['role']): MailFolder => ({ id, account: 'a', path: id, name: id, role, indexed: true, count: 0, parent: '' });
  const known = [folder('s', 'sent'), folder('d', 'drafts'), folder('r', 'archive'), folder('t', 'trash')];
  it('is for a thread with a message outside the Inbox, Sent and Drafts', () => {
    expect(canReturnToInbox({ inbox: true, folders: ['i'] }, 'inbox', known)).toBe(false);
    expect(canReturnToInbox({ inbox: false, folders: ['s'] }, 'sent', known)).toBe(false);
    expect(canReturnToInbox({ inbox: false, folders: ['s', 'd'] }, undefined, known)).toBe(false);
    expect(canReturnToInbox({ inbox: false, folders: ['s', 'r'] }, 'sent', known)).toBe(true);
    expect(canReturnToInbox({ inbox: false, folders: ['t'] }, 'trash', known)).toBe(true);
  });
  it('goes by the place when the folders are not known', () => {
    expect(canReturnToInbox({ inbox: false, folders: ['s'] }, 'sent', undefined)).toBe(false);
    expect(canReturnToInbox({ inbox: false, folders: ['x'] }, 'archive', undefined)).toBe(true);
    expect(canReturnToInbox({ inbox: false, folders: [] }, undefined, known)).toBe(true);
  });
});
