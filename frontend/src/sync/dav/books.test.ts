/**
 * @file books.test.ts
 * @description The contacts book sync: the first call asks with no position and stores the cards, the next asks with `modseq.ruleEpoch`, removals drop cards, `reset` replaces the book's copy, a full page asks again, and a book's cards come back in name order.
 */
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { BookChanges, Card } from '@/api/davTypes';
import { offlineDb } from '../offlineDb';
import { BOOK_PAGE, bookPosition, cardsOfBook, syncBook } from './books';

const card = (id: string, name: string, book = 'b1'): Card => ({ id, book, folder: '', href: `${id}.vcf`, uid: id, etag: '"e"', version: '4.0', homes: [], updated: '', kind: 'individual', name: { full: name } });
const answer = (over: Partial<BookChanges>): BookChanges => ({ book: 'b1', modseq: 1, ruleEpoch: 1, reset: false, upserts: [], removed: [], ...over });

beforeEach(async () => {
  await Promise.all([offlineDb.cards.clear(), offlineDb.books.clear()]);
});

describe('syncBook', () => {
  it('asks with no position the first time, stores the cards and the position, and asks with it the next time', async () => {
    const source = vi.fn(async () => answer({ modseq: 241, ruleEpoch: 1, reset: true, upserts: [card('c2', 'Wil de Vries'), card('c1', 'Anna Bakker')] }));
    expect(await syncBook('b1', source)).toBe(2);
    expect(source).toHaveBeenLastCalledWith('b1', '');
    expect(await bookPosition('b1')).toBe('241.1');
    expect((await cardsOfBook('b1')).map((c) => c.name.full)).toEqual(['Anna Bakker', 'Wil de Vries']);
    await syncBook('b1', async (_book, since) => {
      expect(since).toBe('241.1');
      return answer({ modseq: 242, removed: ['c2'], upserts: [card('c3', 'Opa Hans')] });
    });
    expect((await cardsOfBook('b1')).map((c) => c.id)).toEqual(['c1', 'c3']);
  });

  it('replaces the whole copy of the book when the server says reset, and leaves the other book alone', async () => {
    await offlineDb.cards.bulkPut([{ ...card('old', 'Old', 'b1'), sortName: 'old' }, { ...card('keep', 'Keep', 'b2'), sortName: 'keep' }]);
    await syncBook('b1', async () => answer({ reset: true, upserts: [card('new', 'New')] }));
    expect((await offlineDb.cards.toArray()).map((c) => c.id).sort()).toEqual(['keep', 'new']);
  });

  it('asks again while the answers are full pages', async () => {
    const page = Array.from({ length: BOOK_PAGE }, (_, i) => card(`p${i}`, `Person ${i}`));
    const source = vi.fn().mockResolvedValueOnce(answer({ modseq: 10, reset: true, upserts: page })).mockResolvedValueOnce(answer({ modseq: 11, upserts: [card('last', 'Last')] }));
    expect(await syncBook('b1', source)).toBe(BOOK_PAGE + 1);
    expect(source).toHaveBeenCalledTimes(2);
    expect(await offlineDb.cards.count()).toBe(BOOK_PAGE + 1);
  });
});
