/**
 * @file deviceMail.test.ts
 * @description Mail on the device: a body is sealed (the stored bytes hold no readable text, the key cannot be exported) and opens again; the cap drops the least recently opened bodies first, by count and by size; a body goes with its thread when the thread is removed, when it leaves every cached list on a refetch, and when its account is removed; emptying clears everything and the key; a list and a thread round-trip.
 */
import { beforeEach, describe, expect, it } from 'vitest';
import type { MessageBody, ThreadDetail, ThreadRow } from '@/api/mailTypes';
import { offlineDb } from '../offlineDb';
import { deviceMailUsage, dropAccount, dropThreads, emptyDeviceMail, loadBox, loadThread, MAX_BODIES, MAX_BODY_BYTES, openBody, saveBox, saveThread, sealBody } from './deviceMail';

function body(text: string, id = 'm'): MessageBody {
  return { id, format: 'text', html: '', text, quoted: { folded: false }, images: { remote: 0, blocked: false, sender: '' }, trackers: { pixels: 0, links: 0 }, attachments: [], cached: true, unsubscribe: null, height: 100, truncated: false };
}

function row(id: string, account = 'a'): ThreadRow {
  return { id, account, subject: `Subject ${id}`, who: id, participants: [], count: 1, unread: true, lastDate: '2026-11-09T08:12:00+01:00', snippet: '', chip: '', chipManual: false, inbox: true, folders: ['inbox'], hasAttachments: false, findings: { offered: 0, accepted: 0, kinds: [], line: '' }, muted: false, draft: false, flagged: false, home: false, snoozedUntil: '', woke: false };
}

const detail = (id: string): ThreadDetail => ({ thread: row(id), messages: [], findings: [], events: [] });

beforeEach(async () => {
  await emptyDeviceMail();
});

describe('sealed bodies', () => {
  it('seals a body and opens it again, and the stored bytes hold no readable text', async () => {
    await sealBody('m1', 't1', 'a', body('The school trip costs forty euros'));
    expect(await openBody('m1')).toEqual(body('The school trip costs forty euros'));
    const stored = await offlineDb.mailBodies.get('m1');
    expect(stored).toBeDefined();
    const bytes = new Uint8Array(stored?.data ?? new ArrayBuffer(0));
    expect(new TextDecoder().decode(bytes)).not.toContain('school trip');
    expect(stored?.iv.byteLength).toBe(12);
  });

  it('keeps the key non-extractable', async () => {
    await sealBody('m1', 't1', 'a', body('x'));
    const record = await offlineDb.meta.get('mailKey');
    const key = record?.value as CryptoKey;
    expect(key.extractable).toBe(false);
    await expect(crypto.subtle.exportKey('raw', key)).rejects.toThrow();
  });

  it('answers nothing for a body it never held', async () => {
    expect(await openBody('nope')).toBeUndefined();
  });

  it('cannot read a copy after the key is gone', async () => {
    await sealBody('m1', 't1', 'a', body('x'));
    await offlineDb.meta.delete('mailKey');
    await emptyKeyCacheOnly();
    expect(await openBody('m1')).toBeUndefined();
  });
});

/** Forgets the key held in memory without touching the tables (a reload of the page). */
async function emptyKeyCacheOnly(): Promise<void> {
  const rows = await offlineDb.mailBodies.toArray();
  await emptyDeviceMail();
  await offlineDb.mailBodies.bulkPut(rows);
}

describe('the cap', () => {
  it('drops the least recently opened bodies past 500, and reading one counts as opening it', async () => {
    for (let i = 0; i < MAX_BODIES; i += 1) await sealBody(`m${i}`, `t${i}`, 'a', body('x', `m${i}`));
    await offlineDb.mailBodies.update('m0', { openedAt: 1 });
    await offlineDb.mailBodies.update('m1', { openedAt: 2 });
    await openBody('m0');
    await sealBody('new', 'tn', 'a', body('y', 'new'));
    expect(await offlineDb.mailBodies.count()).toBe(MAX_BODIES);
    expect(await openBody('m1')).toBeUndefined();
    expect(await openBody('m0')).toBeDefined();
    expect(await openBody('new')).toBeDefined();
  });

  it('drops the oldest bodies until the size is under 25 MB', async () => {
    const big = 'x'.repeat(10 * 1024 * 1024);
    await sealBody('a', 't', 'a', body(big, 'a'));
    await offlineDb.mailBodies.update('a', { openedAt: 1 });
    await sealBody('b', 't', 'a', body(big, 'b'));
    await offlineDb.mailBodies.update('b', { openedAt: 2 });
    await sealBody('c', 't', 'a', body(big, 'c'));
    expect(await openBody('a')).toBeUndefined();
    expect(await openBody('b')).toBeDefined();
    expect(await openBody('c')).toBeDefined();
    expect((await deviceMailUsage()).bytes).toBeLessThanOrEqual(MAX_BODY_BYTES);
  });

  it('keeps no body that is bigger than the cap itself', async () => {
    await sealBody('huge', 't', 'a', body('x'.repeat(MAX_BODY_BYTES + 1), 'huge'));
    expect(await openBody('huge')).toBeUndefined();
  });
});

describe('following the provider', () => {
  it('drops a thread and its bodies when its messages are removed', async () => {
    await saveThread(detail('t1'));
    await sealBody('m1', 't1', 'a', body('one', 'm1'));
    await sealBody('m2', 't2', 'a', body('two', 'm2'));
    await dropThreads(['t1']);
    expect(await loadThread('t1')).toBeUndefined();
    expect(await openBody('m1')).toBeUndefined();
    expect(await openBody('m2')).toBeDefined();
  });

  it('drops a thread that left the list on a refetch, unless another cached list still has it', async () => {
    await saveBox('box:inbox:all', { rows: [row('t1'), row('t2'), row('t3')], next: '' });
    await saveBox('box:inbox:family', { rows: [row('t3')], next: '' });
    for (const t of ['t1', 't2', 't3']) {
      await saveThread(detail(t));
      await sealBody(`m-${t}`, t, 'a', body(t, `m-${t}`));
    }
    await saveBox('box:inbox:all', { rows: [row('t2')], next: '' });
    expect(await loadThread('t1')).toBeUndefined();
    expect(await openBody('m-t1')).toBeUndefined();
    expect(await loadThread('t2')).toBeDefined();
    expect(await loadThread('t3')).toBeDefined();
  });

  it('keeps a thread that was opened from elsewhere when the first refetch of a list has nothing to compare', async () => {
    await saveThread(detail('t9'));
    await saveBox('box:inbox:all', { rows: [row('t1')], next: '' });
    expect(await loadThread('t9')).toBeDefined();
  });

  it('forgets an account\'s threads and bodies, and the lists', async () => {
    await saveBox('box:inbox:all', { rows: [row('t1', 'a'), row('t2', 'b')], next: '' });
    await saveThread(detail('t1'));
    await saveThread({ ...detail('t2'), thread: row('t2', 'b') });
    await sealBody('m1', 't1', 'a', body('one', 'm1'));
    await sealBody('m2', 't2', 'b', body('two', 'm2'));
    await dropAccount('a');
    expect(await loadBox('box:inbox:all')).toBeUndefined();
    expect(await loadThread('t1')).toBeUndefined();
    expect(await openBody('m1')).toBeUndefined();
    expect(await loadThread('t2')).toBeDefined();
    expect(await openBody('m2')).toBeDefined();
  });
});

describe('lists and threads', () => {
  it('keeps a list\'s first page and a thread, sealed', async () => {
    await saveBox('box:inbox:all', { rows: [row('t1')], next: 'cursor' });
    await saveThread(detail('t1'));
    expect(await loadBox('box:inbox:all')).toEqual({ rows: [row('t1')], next: 'cursor' });
    expect((await loadThread('t1'))?.thread.subject).toBe('Subject t1');
    const stored = await offlineDb.mailThreads.get('t1');
    expect(new TextDecoder().decode(new Uint8Array(stored?.data ?? new ArrayBuffer(0)))).not.toContain('Subject');
  });
});

describe('emptying', () => {
  it('clears every table and the key, and the device seals again under a new key afterwards', async () => {
    await saveBox('box:inbox:all', { rows: [row('t1')], next: '' });
    await saveThread(detail('t1'));
    await sealBody('m1', 't1', 'a', body('one', 'm1'));
    await emptyDeviceMail();
    expect(await offlineDb.mailBoxes.count()).toBe(0);
    expect(await offlineDb.mailThreads.count()).toBe(0);
    expect(await offlineDb.mailBodies.count()).toBe(0);
    expect(await offlineDb.meta.get('mailKey')).toBeUndefined();
    await sealBody('m2', 't2', 'a', body('two', 'm2'));
    expect(await openBody('m2')).toBeDefined();
  });
});
