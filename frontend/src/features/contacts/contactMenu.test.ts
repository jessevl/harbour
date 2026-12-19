/**
 * @file contactMenu.test.ts
 * @description A contact's menu: Open always; Write a mail and the copies only for what the card has (the preferred address and number first); Move to… with the card's folder checked, and Delete, only in a book that may be changed; a read-only book's card has Open and the copies.
 * Used by: the test run.
 */
import { describe, expect, it, vi } from 'vitest';
import type { Recipient } from '@/api/composeTypes';
import type { Card } from '@/api/davTypes';
import { contactMenu } from './contactMenu';

const card = (over: Partial<Card> = {}): Card => ({
  id: 'c1',
  book: 'b',
  folder: 'f1',
  href: '',
  uid: '',
  etag: '',
  version: '',
  homes: [],
  updated: '',
  kind: 'individual',
  name: { full: 'Sam Visser' },
  emails: [{ value: 'old@example.org' }, { value: 'sam@example.org', pref: true }],
  phones: [{ value: '+31 6 1234 5678' }],
  ...over,
});
const folders = [
  { id: 'f1', name: 'Family' },
  { id: 'f2', name: 'School' },
];
const sam: Recipient[] = [{ name: 'Sam Visser', address: 'sam@example.org', card: '', home: '', members: [] }];
const actions = () => ({ open: vi.fn(), write: vi.fn(), call: vi.fn(), copy: vi.fn(), move: vi.fn(), remove: vi.fn() });
const ids = (items: { id: string }[]) => items.map((i) => i.id);

describe('contactMenu', () => {
  it('has the full list for a card with an address and a number in a book that may be changed', () => {
    const a = actions();
    const items = contactMenu(card(), { folders, writable: true, to: sam, actions: a });
    expect(ids(items)).toEqual(['open', 'write', 'call', 'copy-email', 'copy-phone', 'move', 'delete']);
    items.find((i) => i.id === 'write')?.onClick();
    items.find((i) => i.id === 'call')?.onClick();
    items.find((i) => i.id === 'copy-email')?.onClick();
    items.find((i) => i.id === 'copy-phone')?.onClick();
    expect(a.write).toHaveBeenCalledWith(sam);
    expect(a.call).toHaveBeenCalledWith('+31 6 1234 5678');
    expect(a.copy).toHaveBeenNthCalledWith(1, 'sam@example.org', 'The email address');
    expect(a.copy).toHaveBeenNthCalledWith(2, '+31 6 1234 5678', 'The phone number');
  });

  it('checks the card folder under Move to, and Delete is danger', () => {
    const items = contactMenu(card(), { folders, writable: true, to: sam, actions: actions() });
    expect((items.find((i) => i.id === 'move')?.children ?? []).map((c) => `${c.label}:${c.checked}`)).toEqual(['Family:true', 'School:false']);
    expect(items.find((i) => i.id === 'delete')?.variant).toBe('danger');
  });

  it('leaves out what the card does not have', () => {
    expect(ids(contactMenu(card({ emails: [], phones: [] }), { folders, writable: true, to: [], actions: actions() }))).toEqual(['open', 'move', 'delete']);
    expect(ids(contactMenu(card({ emails: [] }), { folders: [], writable: true, to: [], actions: actions() }))).toEqual(['open', 'call', 'copy-phone', 'delete']);
  });

  it('writes to a home as its home chip, which has no address of its own', () => {
    const a = actions();
    const home: Recipient[] = [{ name: 'The Visser home', address: '', card: '', home: 'uh', members: [{ name: 'Sam Visser', address: 'sam@example.org', role: 'parent' }] }];
    const items = contactMenu(card({ kind: 'group', emails: [], phones: [] }), { folders, writable: true, to: home, actions: a });
    expect(ids(items)).toEqual(['open', 'write', 'move', 'delete']);
    items.find((i) => i.id === 'write')?.onClick();
    expect(a.write).toHaveBeenCalledWith(home);
  });

  it('leaves out Move and Delete for a read-only book', () => {
    expect(ids(contactMenu(card(), { folders, writable: false, to: sam, actions: actions() }))).toEqual(['open', 'write', 'call', 'copy-email', 'copy-phone']);
  });
});

describe('contactMenu: icons', () => {
  it('gives every item and every folder a line icon', () => {
    const items = contactMenu(card(), { folders, writable: true, to: sam, actions: actions() });
    expect([...items, ...items.flatMap((i) => i.children ?? [])].filter((i) => !i.line).map((i) => i.id)).toEqual([]);
  });
});
