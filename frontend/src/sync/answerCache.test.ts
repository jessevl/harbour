/**
 * @file answerCache.test.ts
 * @description The device's kept answers: a put is read back with its version, a put under the same key replaces it, the table holds at most 200 entries and drops the oldest first, clearing forgets everything, and the database is at version 2.
 */
import { beforeEach, describe, expect, it } from 'vitest';
import { clearAnswers, getAnswer, MAX_ANSWERS, putAnswer } from './answerCache';
import { offlineDb } from './offlineDb';

beforeEach(async () => {
  await offlineDb.answers.clear();
});

describe('the answer cache', () => {
  it('is part of the database from version 2 on (version 3 adds the sealed mail tables, version 4 the sealed drafts)', () => {
    expect(offlineDb.verno).toBe(4);
    expect(offlineDb.tables.map((t) => t.name)).toContain('answers');
  });

  it('reads back what was put, with its version, and replaces on a second put', async () => {
    expect(await getAnswer('household')).toBeUndefined();
    await putAnswer('household', { name: 'Home' }, 'v1');
    expect(await getAnswer('household')).toMatchObject({ version: 'v1', body: { name: 'Home' } });
    await putAnswer('household', { name: 'Casa' }, 'v2');
    expect(await getAnswer('household')).toMatchObject({ version: 'v2', body: { name: 'Casa' } });
    expect(await offlineDb.answers.count()).toBe(1);
  });

  it('keeps at most 200 entries and drops the oldest first', async () => {
    await offlineDb.answers.bulkPut(Array.from({ length: MAX_ANSWERS }, (_, i) => ({ key: `k${i}`, version: '', body: i, fetchedAt: 1000 + i })));
    await putAnswer('new', 'fresh');
    expect(await offlineDb.answers.count()).toBe(MAX_ANSWERS);
    expect(await getAnswer('k0')).toBeUndefined();
    expect(await getAnswer('k1')).toBeDefined();
    expect(await getAnswer('new')).toMatchObject({ body: 'fresh' });
  });

  it('forgets everything on clear', async () => {
    await putAnswer('a', 1);
    await clearAnswers();
    expect(await offlineDb.answers.count()).toBe(0);
  });
});
