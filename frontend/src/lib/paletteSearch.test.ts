/**
 * @file paletteSearch.test.ts
 * @description The palette's ranking: a label that starts with the query beats one that holds it, every word has to match, the extra words rank after the label, contacts are found by name and address, an empty query offers the places and no Settings pages, "Finish setting up" leads the empty list only while onboarding is not done, and an event row links to its day.
 */
import { describe, expect, it } from 'vitest';
import type { Card } from '@/api/davTypes';
import type { EventHit } from '@/api/calendarSearchApi';
import { eventRows, mailRows, rank, searchActions, searchPeople, wantsRemote, whenText } from './paletteSearch';

const card = (id: string, full: string, extra: Partial<Card> = {}): Card => ({ id, book: 'b', folder: '', href: id, uid: id, etag: '1', version: '', homes: [], updated: '', kind: 'individual', name: { full }, ...extra });

describe('rank', () => {
  it('puts a start before a word start before a hold, and needs every word', () => {
    expect(rank('ca', 'Calendar')).toBe(0);
    expect(rank('ca', 'Go to Calendar')).toBe(1);
    expect(rank('lend', 'Go to Calendar')).toBe(2);
    expect(rank('go cal', 'Go to Calendar')).toBe(1);
    expect(rank('go zzz', 'Go to Calendar')).toBeNull();
    expect(rank('  ', 'Calendar')).toBeNull();
  });

  it('ranks a word found only in the extra words after the label', () => {
    expect(rank('write', 'New mail', 'write compose')).toBe(3);
    expect(rank('new', 'New mail', 'write compose')).toBe(0);
  });
});

describe('searchActions on the open thread', () => {
  const keys = new Set(['mail.archive', 'mail.snooze', 'mail.move', 'mail.replyAll', 'mail.remind']);
  it('offers the thread\'s actions only while their keys are handled', () => {
    expect(searchActions('archive', false, keys)[0]).toMatchObject({ label: 'Archive', target: { kind: 'key', id: 'mail.archive' } });
    expect(searchActions('archive').some((r) => r.target.kind === 'key')).toBe(false);
    expect(searchActions('snooze', false, keys)[0]?.label).toBe('Snooze…');
    expect(searchActions('move', false, keys)[0]?.label).toBe('Move to…');
    expect(searchActions('reply all', false, keys)[0]?.label).toBe('Reply all');
    expect(searchActions('remind', false, keys)[0]?.label).toBe('Remind me…');
    expect(searchActions('', false, keys)[0]?.label).toBe('Archive');
  });
  it('turns "search: koos" into a mail search', () => {
    expect(searchActions('search: koos')).toEqual([expect.objectContaining({ label: 'Search mail for koos', target: { kind: 'search', q: 'koos' } })]);
  });
});

describe('searchActions', () => {
  it('offers the places and the two new things for an empty query, without Settings pages', () => {
    const labels = searchActions('').map((r) => r.label);
    expect(labels).toContain('New mail');
    expect(labels).toContain('New event');
    expect(labels).toContain('Go to Contacts');
    expect(labels.some((l) => l.startsWith('Settings:'))).toBe(false);
  });

  it('finds a Settings page and ranks the exact place first', () => {
    expect(searchActions('appear')[0]).toMatchObject({ label: 'Settings: Appearance', target: { kind: 'go', href: '/settings/appearance' } });
    expect(searchActions('mail')[0]?.label).toBe('New mail');
    expect(searchActions('write')[0]?.target).toEqual({ kind: 'action', name: 'new-mail' });
  });

  it('offers Finish setting up first while onboarding is not done, and finds it by name', () => {
    expect(searchActions('').map((r) => r.label)).not.toContain('Finish setting up');
    expect(searchActions('', true)[0]).toMatchObject({ label: 'Finish setting up', target: { kind: 'go', href: '/onboarding' } });
    expect(searchActions('finish', true)[0]?.label).toBe('Finish setting up');
    expect(searchActions('onboarding', true)[0]?.label).toBe('Finish setting up');
    expect(searchActions('finish').map((r) => r.label)).not.toContain('Finish setting up');
    expect(searchActions('mail', true)[0]?.label).toBe('New mail');
  });
});

describe('searchPeople', () => {
  const cards = [card('1', 'Zoe de Vries', { emails: [{ value: 'zoe@school.example' }] }), card('2', 'Juf Marieke', { org: 'School De Linde' }), card('3', 'Maarten Zoet')];

  it('finds by name, organisation and address, name starts first', () => {
    expect(searchPeople(cards, 'zo').map((r) => r.label)).toEqual(['Zoe de Vries', 'Maarten Zoet']);
    expect(searchPeople(cards, 'linde').map((r) => r.label)).toEqual(['Juf Marieke']);
    expect(searchPeople(cards, 'school.example')[0]).toMatchObject({ label: 'Zoe de Vries', detail: 'zoe@school.example', target: { kind: 'contact', id: '1' } });
    expect(searchPeople(cards, 'nobody')).toEqual([]);
  });
});

describe('remote rows', () => {
  it('asks the server from two letters', () => {
    expect(wantsRemote('a')).toBe(false);
    expect(wantsRemote(' a ')).toBe(false);
    expect(wantsRemote('ab')).toBe(true);
  });

  it('says when, from the text of the start', () => {
    expect(whenText('2026-11-13T09:30:00+01:00', false)).toBe('Fri 13 Nov, 09:30');
    expect(whenText('2026-11-13T00:00:00+01:00', true)).toBe('Fri 13 Nov');
  });

  it('links an event to its day and drops a hit without an instance', () => {
    const hit = { object: { id: 'o1' }, next: { start: '2026-11-13T09:30:00+01:00', allDay: false, summary: 'Sports day' }, last: null } as unknown as EventHit;
    const none = { object: { id: 'o2' }, next: null, last: null } as unknown as EventHit;
    expect(eventRows([hit, none])).toEqual([{ id: 'event-o1', group: 'Events', label: 'Sports day', detail: 'Fri 13 Nov, 09:30', target: { kind: 'go', href: '/calendar?date=2026-11-13&event=o1' } }]);
  });

  it('shows one row per thread', () => {
    const h = (message: string, thread: string) => ({ thread, message, subject: `S ${thread}`, from: { name: '', address: 'a@x.example' }, date: '', snippet: '', where: [], hasAttachments: false });
    expect(mailRows([h('m1', 't1'), h('m2', 't1'), h('m3', 't2')], 'sports').map((r) => r.id)).toEqual(['mail-t1', 'mail-t2']);
  });
});
