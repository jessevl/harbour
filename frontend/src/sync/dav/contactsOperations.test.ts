/**
 * @file contactsOperations.test.ts
 * @description The queued writes of the address book: moving a card shows on the device at once and queues a folder-only patch, a delete removes the card and queues the delete with its ETag, and the registered senders call the contacts API and take the book's changes after.
 */
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { Card } from '@/api/davTypes';
import { offlineDb, pendingOps } from '../offlineDb';

const api = vi.hoisted(() => ({ patchCard: vi.fn(async () => ({ card: {}, conflicts: [] })), deleteCard: vi.fn(async () => undefined), getChanges: vi.fn(async (book: string) => ({ book, modseq: 9, ruleEpoch: 1, reset: false, upserts: [], removed: [] })) }));
vi.mock('@/api/contactsApi', () => api);

import { queueCardDelete, queueCardEdit, queueMoveToFolder, registerContactSenders } from './contactsOperations';
import { sendOperation } from './send';

const card: Card = { id: 'c1', book: 'b1', folder: 'school', href: 'c1.vcf', uid: 'c1', etag: '"e1"', version: '4.0', homes: [], updated: '', kind: 'individual', name: { full: 'Koos Bakker' } };

beforeEach(async () => {
  await Promise.all([offlineDb.cards.clear(), offlineDb.queue.clear(), offlineDb.books.clear()]);
  vi.clearAllMocks();
  registerContactSenders();
  await offlineDb.cards.put({ ...card, sortName: 'koos bakker' });
});

describe('contacts operations', () => {
  it('moves a card to another folder on the device at once and queues a folder-only patch', async () => {
    await queueMoveToFolder(card, 'clubs');
    expect((await offlineDb.cards.get('c1'))?.folder).toBe('clubs');
    const [op] = await pendingOps();
    expect(op).toMatchObject({ op: 'card.patch', target: 'c1', body: { book: 'b1', folder: 'clubs' } });
    await sendOperation(op as NonNullable<typeof op>);
    expect(api.patchCard).toHaveBeenCalledWith('c1', { folder: 'clubs' });
    expect(api.getChanges).toHaveBeenCalledWith('b1', '');
  });

  it('shows an edit on the device at once and queues the changes for the server', async () => {
    const changes = { nickname: { from: '', to: 'Koos' } };
    await queueCardEdit(card, changes);
    expect((await offlineDb.cards.get('c1'))?.nickname).toBe('Koos');
    const [op] = await pendingOps();
    expect(op).toMatchObject({ op: 'card.patch', target: 'c1', body: { book: 'b1', changes } });
    await sendOperation(op as NonNullable<typeof op>);
    expect(api.patchCard).toHaveBeenCalledWith('c1', { changes });
    expect(api.getChanges).toHaveBeenCalledWith('b1', '');
  });

  it('deletes a card on the device and queues the delete with its ETag', async () => {
    await queueCardDelete(card);
    expect(await offlineDb.cards.get('c1')).toBeUndefined();
    const [op] = await pendingOps();
    expect(op).toMatchObject({ op: 'card.delete', target: 'c1', ifMatch: '"e1"' });
    await sendOperation(op as NonNullable<typeof op>);
    expect(api.deleteCard).toHaveBeenCalledWith('c1', { ifMatch: '"e1"' });
  });
});
