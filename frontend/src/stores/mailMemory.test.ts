/**
 * @file mailMemory.test.ts
 * @description Mail's memory: the LRU keeps its cap and drops the least recently read first, an update changes entries without making them recent, and the changes on their way are laid over answers until the latest of a thread ends, and a refresh keeps the objects of the rows that did not change (the same array when none did).
 */
import { describe, expect, it } from 'vitest';
import type { ThreadRow } from '@/api/mailTypes';
import { Lru, patchRows, Pending, reuseRows } from './mailMemory';

const row = (id: string): ThreadRow => ({ id, account: 'a', subject: id, who: id, participants: [], count: 1, unread: true, lastDate: '', snippet: '', chip: '', chipManual: false, inbox: true, folders: [], hasAttachments: false, findings: { offered: 0, accepted: 0, kinds: [], line: '' }, muted: false, draft: false, flagged: false, home: false, snoozedUntil: '', woke: false });

describe('Lru', () => {
  it('drops the least recently read past its cap', () => {
    const lru = new Lru<number>(2);
    lru.set('a', 1);
    lru.set('b', 2);
    lru.get('a');
    lru.set('c', 3);
    expect(lru.size).toBe(2);
    expect(lru.has('a')).toBe(true);
    expect(lru.has('b')).toBe(false);
  });

  it('changes entries in place without making them recent', () => {
    const lru = new Lru<number>(2);
    lru.set('a', 1);
    lru.set('b', 2);
    lru.update((v) => v * 10);
    lru.set('c', 3);
    expect(lru.get('a')).toBeUndefined();
    expect(lru.get('b')).toBe(20);
  });
});

describe('Pending', () => {
  it('lays the latest change over an answer until that change ends', () => {
    const pending = new Pending();
    const first = pending.begin('t1', { flagged: true });
    const second = pending.begin('t1', { unread: false });
    expect(pending.row(row('t1'))).toMatchObject({ flagged: true, unread: false });
    expect(pending.end('t1', first)).toBe(false);
    expect(pending.rows([row('t1'), row('t2')])[0]).toMatchObject({ flagged: true });
    expect(pending.end('t1', second)).toBe(true);
    expect(pending.row(row('t1')).flagged).toBe(false);
  });

  it('leaves the rows alone when the thread is not among them', () => {
    const rows = [row('a')];
    expect(patchRows(rows, 'b', (r) => r)).toBe(rows);
  });
});

describe('reuseRows', () => {
  it('keeps the held object of every row that did not change, and the held array when none did', () => {
    const held = [row('a'), row('b')];
    const same = reuseRows(held, [{ ...row('a') }, { ...row('b') }]);
    expect(same).toBe(held);
  });

  it('replaces only the rows that changed, in the new order', () => {
    const held = [row('a'), row('b'), row('c')];
    const next = reuseRows(held, [{ ...row('c') }, { ...row('b'), unread: false }, { ...row('a') }]);
    expect(next[0]).toBe(held[2]);
    expect(next[1]).not.toBe(held[1]);
    expect(next[1]?.unread).toBe(false);
    expect(next[2]).toBe(held[0]);
  });

  it('sees a change inside an array or an object of a row', () => {
    const held = [row('a')];
    const changed = { ...row('a'), findings: { offered: 1, accepted: 0, kinds: ['event' as const], line: 'x' } };
    expect(reuseRows(held, [changed])[0]).toBe(changed);
  });
});
