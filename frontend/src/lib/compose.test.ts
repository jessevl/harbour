/**
 * @file compose.test.ts
 * @description Tests of the pure compose helpers: paragraphs and HTML, the chip and toast words, the Send later choices and the status line.
 */
import { describe, expect, it } from 'vitest';
import type { OutboxRow, Recipient } from '@/api/composeTypes';
import { accountOnScreen, addressesOf, laterChoices, laterWords, looksLikeAddress, mailStatusParts, memberLine, pickedTime, replyTarget, sentNames, withRecipients } from './compose';

const person = (name: string, address: string): Recipient => ({ name, address, card: '', home: '', members: [] });
const home: Recipient = { name: 'The de Vries home', address: '', card: '', home: 'urn:uuid:1', members: [{ name: 'Wil de Vries', address: 'wil@example.org', role: 'parent' }, { name: 'Silke de Vries', address: 'silke@example.org', role: 'parent' }] };
const row = (extra: Partial<OutboxRow>): OutboxRow => ({ id: 'o', account: 'a', draft: '', subject: 's', to: [], sendAt: null, undoUntil: '', state: 'waiting', error: '', ...extra });

describe('recipients', () => {
  it('names a home by its members and sends to their addresses', () => {
    expect(memberLine(home)).toBe('Wil, Silke');
    expect(sentNames([home])).toBe('Wil and Silke');
    expect(addressesOf([home, person('Mila', 'mila@harbour.test')])).toEqual(['wil@example.org', 'silke@example.org', 'mila@harbour.test']);
  });
  it('shortens a long list and keeps one name once', () => {
    expect(sentNames([person('Anna Aa', 'a@x.org'), person('Bram Bb', 'b@x.org'), person('Cor Cc', 'c@x.org'), person('Dirk Dd', 'd@x.org')])).toBe('Anna, Bram and 2 others');
    expect(sentNames([person('Wil', 'w@x.org'), home])).toBe('Wil and Silke');
  });
  it('adds people to a list without doubles, a home by its card and a person by their address', () => {
    const list = withRecipients([person('Wil', 'wil@example.org')], [person('W. de Vries', 'WIL@example.org'), home, { ...home }, person('Mila', 'mila@harbour.test')]);
    expect(list.map((r) => r.name)).toEqual(['Wil', 'The de Vries home', 'Mila']);
  });
  it('accepts only things that look like an address', () => {
    expect(looksLikeAddress('wil@example.org')).toBe(true);
    expect(looksLikeAddress('wil')).toBe(false);
    expect(looksLikeAddress('a b@c.d')).toBe(false);
  });
});

describe('Send later', () => {
  const tz = 'Europe/Amsterdam';
  const monday = new Date('2026-11-09T07:42:00+01:00');
  it('offers an hour, the afternoon, tomorrow and next Monday in the household zone', () => {
    expect(laterChoices(monday, tz)).toEqual([
      { id: 'hour', label: 'In 1 hour', at: '2026-11-09T08:42:00+01:00' },
      { id: 'afternoon', label: 'This afternoon 14:00', at: '2026-11-09T14:00:00+01:00' },
      { id: 'tomorrow', label: 'Tomorrow 07:30', at: '2026-11-10T07:30:00+01:00' },
      { id: 'monday', label: 'Monday 07:30', at: '2026-11-16T07:30:00+01:00' },
    ]);
  });
  it('offers one day choice on a Sunday, when tomorrow is Monday', () => {
    expect(laterChoices(new Date('2026-11-15T10:00:00+01:00'), tz).map((c) => c.id)).toEqual(['hour', 'afternoon', 'tomorrow']);
  });
  it('swaps the afternoon for the evening from 13:00 and drops it from 18:00', () => {
    expect(laterChoices(new Date('2026-11-09T13:00:00+01:00'), tz).map((c) => c.id)).toEqual(['hour', 'evening', 'tomorrow', 'monday']);
    expect(laterChoices(new Date('2026-11-09T18:00:00+01:00'), tz).map((c) => c.id)).toEqual(['hour', 'tomorrow', 'monday']);
  });
  it('takes a picked time at least a minute ahead and under a year away', () => {
    expect(pickedTime('2026-11-09T07:45', monday, tz)).toBe('2026-11-09T07:45:00+01:00');
    expect(pickedTime('2026-11-09T07:42', monday, tz)).toBeNull();
    expect(pickedTime('2028-01-01T09:00', monday, tz)).toBeNull();
    expect(pickedTime('soon', monday, tz)).toBeNull();
  });
  it('says the time in words', () => {
    expect(laterWords('2026-11-16T07:30:00+01:00', '2026-11-09')).toBe('Monday 07:30');
    expect(laterWords('2026-11-10T07:30:00+01:00', '2026-11-09')).toBe('tomorrow 07:30');
    expect(laterWords('2026-12-24T07:30:00+01:00', '2026-11-09')).toContain('07:30');
  });
});

describe('the status line', () => {
  it('counts drafts, scheduled mail and mail that did not go', () => {
    expect(mailStatusParts(1, [row({ sendAt: '2026-11-16T07:30:00+01:00' })], '2026-11-09')).toEqual(['1 draft', '1 scheduled for Monday 07:30']);
    expect(mailStatusParts(0, [], '2026-11-09')).toEqual([]);
    expect(mailStatusParts(2, [row({ state: 'failed' })], '2026-11-09')).toEqual(['2 drafts', '1 not sent']);
  });
});

describe('replyTarget', () => {
  it('picks the newest message from someone else, else the newest', () => {
    const m = (id: string, me: boolean) => ({ id, from: { me } });
    expect(replyTarget([m('1', false), m('2', true), m('3', false), m('4', true)])?.id).toBe('3');
    expect(replyTarget([m('1', true), m('2', true)])?.id).toBe('2');
    expect(replyTarget([])).toBeNull();
  });
});

describe('accountOnScreen', () => {
  const folder = (id: string, account: string) => ({ id, account, path: id, name: id, role: '' as const, indexed: true, count: 0, parent: '' });
  const folders = { home: [folder('f-home', 'home')], mine: [folder('f-mine', 'mine')] };
  it('is the account of the folder on screen, with or without a thread open', () => {
    expect(accountOnScreen('/mail/folders/f-home', folders)).toBe('home');
    expect(accountOnScreen('/mail/folders/f-mine/t1', folders)).toBe('mine');
  });
  it('is empty for the combined boxes, other sections and folders not loaded', () => {
    expect(accountOnScreen('/mail/inbox', folders)).toBe('');
    expect(accountOnScreen('/calendar', folders)).toBe('');
    expect(accountOnScreen('/mail/folders/unknown', folders)).toBe('');
  });
});
