/**
 * @file connectors.test.ts
 * @description The pure helpers of the connector screens: which sources tilt the buoy (the server's words are kept), where the buoy leads, a connection's state in words, the purpose a Reconnect asks for, the words beside a kept calendar (gone from the provider's list), History's lines, a flow's problem sentence and the times.
 */
import { describe, expect, it } from 'vitest';
import type { Connector, HistoryEntry, Source } from '@/api/connectorsTypes';
import { collectionWords, connectedWords, connectorsOf, errorHref, historyLine, movingWords, purposeEmpty, purposeOf, sourcesToErrors, stateOf, whenWords, workFeedsOf } from './connectors';

const connector = (over: Partial<Connector> = {}): Connector => ({
  id: 'c1', user: 'mila', provider: 'microsoft', label: 'Outlook.com', state: 'ok', stateWords: '', permissions: { calendar: 'write', contacts: 'write', mail: false }, full: true,
  account: 'mila@outlook.com', since: '', lastSyncAt: '', lastChangeAt: '', copyMode: 'copy', newEventsTo: 'family', familyLevel: 'titles', schedule: { every: '5m', during: 'always' },
  collections: [], mailAccount: '', moving: null, feed: null, ...over,
});

const source = (over: Partial<Source>): Source => ({ id: 's1', kind: 'connector', label: 'Outlook.com', state: 'ok', words: '', since: '', action: null, ...over });

describe('sourcesToErrors', () => {
  it('keeps only the sources that need a look, with the server words and the action', () => {
    const errors = sourcesToErrors([
      source({ state: 'ok' }),
      source({ id: 's2', state: 'syncing' }),
      source({ id: 's3', state: 'revoked', words: 'Outlook needs you to sign in again', action: 'reconnect' }),
      source({ id: 's4', kind: 'mail', label: 'jelle@harbour.test', state: 'failing', words: 'jelle@harbour.test not reachable', action: 'open' }),
      source({ id: 's5', kind: 'mail', state: 'reconnect', words: 'x needs you to sign in again', action: 'reconnect' }),
    ]);
    expect(errors.map((e) => e.message)).toEqual(['Outlook needs you to sign in again', 'jelle@harbour.test not reachable', 'x needs you to sign in again']);
    expect(errors[0]).toMatchObject({ action: 'reconnect', kind: 'connector', source: 'Outlook.com' });
  });

  it('leads a connector to its row on Connected accounts and a mail account to Mail accounts', () => {
    expect(errorHref(sourcesToErrors([source({ id: 'c1', state: 'revoked' })])[0])).toBe('/settings/connectors?connection=c1');
    expect(errorHref({ source: 'Outlook.com', message: '', kind: 'connector' })).toBe('/settings/connectors');
    expect(errorHref(sourcesToErrors([source({ kind: 'mail', state: 'failing' })])[0])).toBe('/settings/mail-accounts');
    expect(errorHref(undefined)).toBe('/settings/connectors');
  });
});

describe('stateOf', () => {
  it('says what each state is and how it looks', () => {
    expect(stateOf(connector())).toEqual({ words: 'Up to date', tone: 'good' });
    expect(stateOf(connector({ state: 'revoked', stateWords: 'Outlook needs you to sign in again' }))).toEqual({ words: 'Outlook needs you to sign in again', tone: 'bad' });
    expect(stateOf(connector({ state: 'failing' }))).toEqual({ words: 'Outlook.com not reachable', tone: 'warn' });
  });

  it('shows the progress of a move over the state', () => {
    expect(stateOf(connector({ moving: { job: 'j', done: 214, total: 312 } })).words).toBe('Moving 214 of 312');
    expect(movingWords(null)).toBe('');
  });
});

describe('purposeOf', () => {
  it('asks for what the connection already does', () => {
    expect(purposeOf(connector())).toEqual({ calendar: true, contacts: 'keep', mail: false });
    expect(purposeOf(connector({ permissions: { calendar: 'none', contacts: 'read', mail: true } }))).toEqual({ calendar: false, contacts: 'keep', mail: true });
  });

  it('is never empty', () => {
    expect(purposeEmpty(purposeOf(connector({ permissions: { calendar: 'none', contacts: 'none', mail: false } })))).toBe(false);
    expect(purposeEmpty({ calendar: false, contacts: 'none', mail: false })).toBe(true);
  });
});

describe('collectionWords', () => {
  const coll = { kind: 'calendar' as const, selected: true, reachable: true, gone: false, count: 12 };

  it('says what is kept, and when the provider no longer lists it', () => {
    expect(collectionWords(coll, 'Google')).toBe('12 events');
    expect(collectionWords({ ...coll, selected: false }, 'Google')).toBe('not kept');
    expect(collectionWords({ ...coll, reachable: false }, 'Google')).toBe('12 events · not reachable');
    expect(collectionWords({ ...coll, reachable: false, gone: true }, 'Google')).toBe('12 events · no longer at Google; untick to remove');
  });
});

describe('historyLine', () => {
  const entry = (over: Partial<HistoryEntry>): HistoryEntry => ({ at: '', result: 'unchanged', status: 304, changes: { added: 0, changed: 0, removed: 0 }, error: '', note: '', ...over });

  it('writes a check in a few words', () => {
    expect(historyLine(entry({}))).toBe('Unchanged · 304');
    expect(historyLine(entry({ result: 'changed', status: 200, changes: { added: 1, changed: 2, removed: 0 } }))).toBe('1 added, 2 changed · 200');
    expect(historyLine(entry({ result: 'failed', status: 0, error: 'unreachable' }))).toBe('Failed · could not be reached');
    expect(historyLine(entry({ result: 'failed', status: 0, error: 'odd' }))).toBe('Failed · something went wrong');
    expect(historyLine(entry({ result: 'failed', status: 0, error: 'incomplete' }))).toBe('Failed · the answer was incomplete; nothing was removed');
    expect(historyLine(entry({ result: 'failed', status: 404, error: 'link-broken' }))).toBe('Failed · the link did not give the calendar');
  });
});

describe('people and feeds', () => {
  const list = [connector(), connector({ id: 'c2', user: 'jelle', provider: 'ics', label: 'Work' }), connector({ id: 'c3', user: 'jelle', provider: 'ics', full: false })];

  it('finds a person’s connections without their feeds, and their feeds in full', () => {
    expect(connectorsOf(list, 'mila').map((c) => c.id)).toEqual(['c1']);
    expect(connectorsOf(list, 'jelle')).toEqual([]);
    expect(workFeedsOf(list, 'jelle').map((c) => c.id)).toEqual(['c2']);
  });

  it('says how a kind of data is connected', () => {
    expect(connectedWords(connector(), 'calendar')).toBe('Connected, two-way');
    expect(connectedWords(connector({ permissions: { calendar: 'read', contacts: 'none', mail: false } }), 'calendar')).toBe('Connected, read-only');
    expect(connectedWords(connector({ permissions: { calendar: 'read', contacts: 'none', mail: false } }), 'contacts')).toBe('');
  });
});

describe('whenWords', () => {
  const now = new Date('2026-11-09T12:00:00');
  it('says today, yesterday and the date', () => {
    expect(whenWords('2026-11-09T09:30:00', now)).toBe('Today 09:30');
    expect(whenWords('2026-11-08T09:30:00', now)).toBe('Yesterday 09:30');
    expect(whenWords('2026-11-03T09:30:00', now)).toBe('3 Nov 09:30');
    expect(whenWords('', now)).toBe('not yet');
  });
});
