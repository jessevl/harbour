/**
 * @file paletteLocal.test.ts
 * @description What the palette finds on the device: the soonest upcoming instance of each event that matches (past and cancelled ones left out, title before place), recent threads by subject, sender or snippet (drafts left out), and the server's rows added under the device's without moving them.
 */
import { describe, expect, it } from 'vitest';
import type { Instance } from '@/api/davTypes';
import type { ThreadRow } from '@/api/mailTypes';
import { localEventRows, localMailRows, LOCAL_PER_GROUP, mergeGroup } from './paletteLocal';
import type { PaletteRow } from './paletteSearch';

const instance = (object: string, summary: string, start: string, extra: Partial<Instance> = {}): Instance =>
  ({ key: `${object}/${start}`, object, summary, start, end: start, allDay: false, status: 'confirmed', for: [], ...extra }) as Instance;

const thread = (id: string, subject: string, extra: Partial<ThreadRow> = {}): ThreadRow =>
  ({ id, subject, who: 'Koos', participants: [], snippet: '', lastDate: '2026-11-01T10:00:00+01:00', draft: false, ...extra }) as ThreadRow;

describe('localEventRows', () => {
  it('gives one row per event, from its soonest upcoming instance', () => {
    const rows = localEventRows(
      [instance('e1', 'Football', '2026-11-18T17:00:00+01:00'), instance('e1', 'Football', '2026-11-11T17:00:00+01:00'), instance('e1', 'Football', '2026-11-04T17:00:00+01:00')],
      'foot',
      '2026-11-09',
    );
    expect(rows).toHaveLength(1);
    expect(rows[0]).toMatchObject({ id: 'event-e1', group: 'Events', target: { kind: 'go', href: '/calendar?date=2026-11-11&event=e1' } });
  });

  it('leaves out cancelled events, finds a place, and ranks a title before a place', () => {
    const rows = localEventRows(
      [
        instance('a', 'Dentist', '2026-11-10T09:00:00+01:00', { location: 'Football club' }),
        instance('b', 'Football', '2026-11-12T09:00:00+01:00'),
        instance('c', 'Football camp', '2026-11-10T09:00:00+01:00', { status: 'cancelled' }),
      ],
      'football',
      '2026-11-09',
    );
    expect(rows.map((r) => r.id)).toEqual(['event-b', 'event-a']);
  });

  it('shows no more than the device share of a group', () => {
    const many = Array.from({ length: 9 }, (_, i) => instance(`e${i}`, `Football ${i}`, `2026-11-1${i}T09:00:00+01:00`));
    expect(localEventRows(many, 'football', '2026-11-09')).toHaveLength(LOCAL_PER_GROUP);
  });
});

describe('localMailRows', () => {
  it('finds threads by subject, sender and snippet, and skips drafts', () => {
    const rows = localMailRows(
      [thread('t1', 'Sports day'), thread('t2', 'Invoice', { snippet: 'about the sports day' }), thread('t3', 'Sports day (draft)', { draft: true }), thread('t4', 'Holiday')],
      'sports',
    );
    expect(rows.map((r) => r.id)).toEqual(['mail-t1', 'mail-t2']);
    expect(rows[0]?.target).toEqual({ kind: 'thread', thread: 't1', q: 'sports' });
  });
});

describe('mergeGroup', () => {
  const row = (id: string): PaletteRow => ({ id, group: 'Mail', label: id, detail: '', target: { kind: 'go', href: '/' } });
  it('keeps the device rows first and adds only the server rows not among them', () => {
    expect(mergeGroup([row('a'), row('b')], [row('b'), row('c'), row('d'), row('e'), row('f')]).map((r) => r.id)).toEqual(['a', 'b', 'c', 'd', 'e']);
  });
});
