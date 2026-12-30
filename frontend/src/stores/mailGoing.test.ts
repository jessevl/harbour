/**
 * @file mailGoing.test.ts
 * @description Which list answers still hold a thread that is on its way out: every one while the action runs, the ones asked for before it ended, none asked for later; only of the list the thread leaves; and none after a failure.
 */
import { describe, expect, it } from 'vitest';
import type { ThreadRow } from '@/api/mailTypes';
import { Going } from './mailGoing';

const inbox = { kind: 'box', box: 'inbox', chip: 'inbox' } as const;
const updates = { kind: 'box', box: 'inbox', chip: 'updates' } as const;
const archive = { kind: 'box', box: 'archive', chip: 'inbox' } as const;
const rows = ['a', 'b'].map((id) => ({ id }) as ThreadRow);
const ids = (list: ThreadRow[]) => list.map((r) => r.id);

describe('Going', () => {
  it('hides a thread from lists asked for before its action ended, not from later ones', () => {
    const going = new Going();
    const early = going.stamp();
    const mark = going.begin('a', inbox);
    const during = going.stamp();
    expect(ids(going.rows(rows, inbox, during))).toEqual(['b']);
    expect(ids(going.rows(rows, inbox))).toEqual(['b']);
    going.end('a', mark);
    expect(ids(going.rows(rows, inbox, early))).toEqual(['b']);
    expect(ids(going.rows(rows, inbox, during))).toEqual(['b']);
    expect(ids(going.rows(rows, inbox, going.stamp()))).toEqual(['a', 'b']);
  });

  it('hides it from the Inbox and Updates alike, never from another box', () => {
    const going = new Going();
    going.begin('a', inbox);
    expect(ids(going.rows(rows, updates))).toEqual(['b']);
    expect(ids(going.rows(rows, archive))).toEqual(['a', 'b']);
  });

  it('forgets an action that failed, and an older action does not end a newer one', () => {
    const going = new Going();
    const first = going.begin('a', inbox);
    const second = going.begin('a', inbox);
    going.end('a', first);
    going.cancel('a', first);
    expect(ids(going.rows(rows, inbox))).toEqual(['b']);
    going.cancel('a', second);
    expect(ids(going.rows(rows, inbox, 0))).toEqual(['a', 'b']);
  });
});
