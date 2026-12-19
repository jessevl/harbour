/**
 * @file mailFlow.test.ts
 * @description Working through mail: the next thread after the open one leaves (below, else above, never one that leaves with it), J and K from the last position once nothing is open, and where Undo of Spam or Trash puts a thread back.
 */
import { describe, expect, it } from 'vitest';
import type { MailFolder } from '@/api/mailTypes';
import { nextAfterLeaving, returnTarget, stepFrom } from './mailFlow';

const rows = (...ids: string[]) => ids.map((id) => ({ id }));
const folder = (id: string, account: string, name: string, role: MailFolder['role'] = ''): MailFolder => ({ id, account, path: name, name, role, indexed: true, count: 0, parent: '' });

describe('nextAfterLeaving', () => {
  it('opens the one below, and the one above at the end', () => {
    expect(nextAfterLeaving(rows('a', 'b', 'c'), 'b', ['b'])).toBe('c');
    expect(nextAfterLeaving(rows('a', 'b', 'c'), 'c', ['c'])).toBe('b');
  });

  it('skips the threads that leave with it', () => {
    expect(nextAfterLeaving(rows('a', 'b', 'c', 'd'), 'b', ['b', 'c'])).toBe('d');
    expect(nextAfterLeaving(rows('a', 'b', 'c', 'd'), 'c', ['b', 'c', 'd'])).toBe('a');
  });

  it('has nothing to open when no thread stays, or when the open one was not listed', () => {
    expect(nextAfterLeaving(rows('a'), 'a', ['a'])).toBeNull();
    expect(nextAfterLeaving(rows('a', 'b'), 'z', ['z'])).toBeNull();
  });
});

describe('stepFrom', () => {
  it('starts at the top when nothing was read in the list', () => {
    expect(stepFrom(rows('a', 'b'), null, 1)).toBe('a');
    expect(stepFrom([], null, 1)).toBeNull();
  });

  it('steps from the last thread read when it is still listed', () => {
    expect(stepFrom(rows('a', 'b', 'c'), { id: 'b', index: 1 }, 1)).toBe('c');
    expect(stepFrom(rows('a', 'b', 'c'), { id: 'b', index: 1 }, -1)).toBe('a');
    expect(stepFrom(rows('a', 'b', 'c'), { id: 'c', index: 2 }, 1)).toBe('c');
  });

  it('takes the row now in its place (J) or the one above it (K) when the last thread left', () => {
    expect(stepFrom(rows('a', 'c', 'd'), { id: 'b', index: 1 }, 1)).toBe('c');
    expect(stepFrom(rows('a', 'c', 'd'), { id: 'b', index: 1 }, -1)).toBe('a');
    expect(stepFrom(rows('a', 'b'), { id: 'z', index: 5 }, 1)).toBe('b');
  });
});

describe('returnTarget', () => {
  const folders = [folder('ji', 'j', 'INBOX', 'inbox'), folder('ja', 'j', 'Archive', 'archive'), folder('js', 'j', 'School'), folder('jj', 'j', 'Junk', 'junk'), folder('ha', 'h', 'Archief', 'archive')];

  it('puts Inbox mail back in the Inbox, and anything with no list known', () => {
    expect(returnTarget({ inbox: true, account: 'j' }, { kind: 'folder', folder: 'js' }, folders)).toEqual({ to: 'inbox' });
    expect(returnTarget({ inbox: false, account: 'j' }, null, folders)).toEqual({ to: 'inbox' });
  });

  it('puts mail back in the folder on screen, and Spam back in Spam', () => {
    expect(returnTarget({ inbox: false, account: 'j' }, { kind: 'folder', folder: 'js' }, folders)).toEqual({ folder: 'js', name: 'School' });
    expect(returnTarget({ inbox: false, account: 'j' }, { kind: 'box', box: 'spam' }, folders)).toEqual({ to: 'spam' });
    expect(returnTarget({ inbox: false, account: 'j' }, { kind: 'folder', folder: 'jj' }, folders)).toEqual({ to: 'spam' });
  });

  it('puts mail from the Archive box back in its own account’s Archive', () => {
    expect(returnTarget({ inbox: false, account: 'h' }, { kind: 'box', box: 'archive' }, folders)).toEqual({ folder: 'ha', name: 'Archief' });
    expect(returnTarget({ inbox: false, account: 'x' }, { kind: 'box', box: 'archive' }, folders)).toEqual({ to: 'inbox' });
  });

  it('puts the person’s own mail deleted from Sent back in its account’s Sent', () => {
    const withSent = [...folders, folder('js1', 'j', 'Sent', 'sent')];
    expect(returnTarget({ inbox: false, account: 'j' }, { kind: 'box', box: 'sent' }, withSent)).toEqual({ folder: 'js1', name: 'Sent' });
    expect(returnTarget({ inbox: false, account: 'j' }, { kind: 'box', box: 'sent' }, folders)).toEqual({ to: 'inbox' });
  });

  it('brings mail from elsewhere (Snoozed) back to the Inbox', () => {
    expect(returnTarget({ inbox: false, account: 'j' }, { kind: 'box', box: 'snoozed' }, folders)).toEqual({ to: 'inbox' });
  });
});
