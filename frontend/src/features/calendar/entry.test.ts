/**
 * @file entry.test.ts
 * @description The typed line through the parser into event fields: the seed's line becomes Football for Tim every Wednesday 16:45 to 18:15 at VV Parkland, in the family calendar; also the household's context for the parser, the calendar a parse names, and the chip entry's merged highlights ("every wed 16:45 to 18:15" is one).
 */
import { describe, expect, it } from 'vitest';
import type { CalCollection } from '@/api/davTypes';
import { h3Collections, H3_DEFAULT_PEOPLE } from '@/api/fixtures/h3Week';
import type { Person } from '@/api/types';
import { parseEntry } from '@/lib/when';
import { highlightPieces } from '@/ui/chipHighlight';
import { collectionFor, eventFromParse, whenContext } from './entry';

const person = (id: string, name: string, role: Person['role'], hue: Person['hue'], schoolGroup = ''): Person => ({ id, name, initial: name.charAt(0), hue, role, admin: false, email: '', hasSignIn: true, birthDate: '', schoolGroup });
const people = [person(H3_DEFAULT_PEOPLE.jelle, 'Jelle', 'adult', 'blue'), person(H3_DEFAULT_PEOPLE.mila, 'Mila', 'adult', 'orange'), person(H3_DEFAULT_PEOPLE.nina, 'Nina', 'kid', 'teal', 'group 5'), person(H3_DEFAULT_PEOPLE.tim, 'Tim', 'kid', 'purple', 'group 3')];
const ctx = { ...whenContext(people, H3_DEFAULT_PEOPLE.jelle, 'Europe/Amsterdam', [{ ref: 'urn:uuid:vv-parkland', name: 'VV Parkland', aliases: [] }]), now: '2026-11-09T08:00:00+01:00' };
const LINE = 'Football Tim every wed 16:45 to 18:15 at VV Parkland';

describe('guests in the typed line', () => {
  it('makes an address a guest of the event, not a place', () => {
    const event = eventFromParse(parseEntry('Sprint review Wed 11:00 to 12:00 with anna@example.test', ctx));
    expect(event.summary).toBe('Sprint review');
    expect(event.location).toBeUndefined();
    expect(event.attendees).toEqual([{ email: 'anna@example.test', partstat: 'needs-action', role: 'req-participant' }]);
  });
  it('matches "with <name>" to a contact', () => {
    const withContacts = whenContext(people, H3_DEFAULT_PEOPLE.jelle, 'Europe/Amsterdam', [], [{ name: 'Wil Bakker', email: 'wil@bakker.test' }]);
    const event = eventFromParse(parseEntry('Coffee with Wil friday 10:00', { ...withContacts, now: ctx.now }));
    expect(event.attendees?.[0]).toMatchObject({ email: 'wil@bakker.test', name: 'Wil Bakker' });
    expect(event.summary).toBe('Coffee');
  });
});

describe('the typed line', () => {
  it('turns the typed line into the event', () => {
    const parse = parseEntry(LINE, ctx);
    expect(eventFromParse(parse)).toEqual({
      summary: 'Football',
      for: [H3_DEFAULT_PEOPLE.tim],
      start: { dateTime: '2026-11-11T16:45:00', tzid: 'Europe/Amsterdam' },
      end: { dateTime: '2026-11-11T18:15:00', tzid: 'Europe/Amsterdam' },
      rrule: 'FREQ=WEEKLY;BYDAY=WE',
      location: 'VV Parkland',
      place: 'urn:uuid:vv-parkland',
    });
    expect(parse.calendar).toBe('family');
  });

  it('gives the parser the household with the groups as numbers', () => {
    expect(ctx.people.find((p) => p.name === 'Nina')).toMatchObject({ role: 'kid', group: '5' });
    expect(ctx.author).toBe(H3_DEFAULT_PEOPLE.jelle);
  });

  it('puts a personal calendar in the signed-in person\'s own, and the family one in the family space', () => {
    const collections: CalCollection[] = h3Collections(H3_DEFAULT_PEOPLE);
    expect(collectionFor('family', collections, H3_DEFAULT_PEOPLE.jelle)?.family).toBe(true);
    expect(collectionFor('personal', collections, H3_DEFAULT_PEOPLE.jelle)?.owner).toBe(H3_DEFAULT_PEOPLE.jelle);
    expect(collectionFor('personal', collections, 'nobody')?.family).toBe(true);
  });

  it('highlights the people in their hue and the repeat, days and times as one', () => {
    const parse = parseEntry(LINE, ctx);
    const pieces = highlightPieces(LINE, parse.spans, people);
    expect(pieces.map((p) => LINE.slice(p.start, p.end))).toEqual(['Tim', 'every wed 16:45 to 18:15', 'VV Parkland']);
    expect(pieces.map((p) => p.hue)).toEqual(['purple', 'orange', 'teal']);
  });
});
