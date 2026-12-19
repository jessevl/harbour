/**
 * @file calendarDefault.test.ts
 * @description One default calendar for every creation path: the one named, else the last used, else the person's own. The paths (typed line, drag, panel draft, phone sheet's line, a mail dropped on a day, createEvent itself) all land on the same calendar for the same event.
 * @vitest-environment jsdom
 */
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { h3Collections, H3_DEFAULT_PEOPLE } from '@/api/fixtures/h3Week';
import type { Person } from '@/api/types';
import { createEvent } from '@/features/calendar/actions';
import { collectionFor, whenContext } from '@/features/calendar/entry';
import { useCalendarPrefs } from '@/stores/calendarPrefsStore';
import { CALENDAR_LABEL, calendarChoice, calendarName, calendarOf, defaultCalendar } from './calendarDefault';
import { dropEventDraft } from './mailEvent';
import { parseEntry } from './when';

const queued = vi.hoisted(() => ({ calls: [] as Array<{ collection: string; hue: string }> }));
vi.mock('@/sync/dav/operations', () => ({
  queueCreate: (input: { collection: string; hue: string }) => {
    queued.calls.push(input);
    return Promise.resolve('temp-1');
  },
}));

const me = H3_DEFAULT_PEOPLE.jelle;
const person = (id: string, name: string, role: Person['role'], hue: Person['hue']): Person => ({ id, name, initial: name.charAt(0), hue, role, admin: false, email: '', hasSignIn: true, birthDate: '', schoolGroup: '' });
const people = [person(me, 'Jelle', 'adult', 'blue'), person(H3_DEFAULT_PEOPLE.mila, 'Mila', 'adult', 'orange')];
const collections = h3Collections(H3_DEFAULT_PEOPLE);
const idOf = (kind: 'family' | 'personal') => collectionFor(kind, collections, me)?.id;
const ctx = () => ({ ...whenContext(people, me, 'Europe/Amsterdam'), now: '2026-11-09T08:00:00+01:00' });

beforeEach(() => {
  localStorage.clear();
  useCalendarPrefs.setState({ lastCalendar: '' });
  queued.calls.length = 0;
});

describe('the rule', () => {
  it('is the named calendar, else the last used, else the own one', () => {
    expect(defaultCalendar('')).toBe('personal');
    expect(defaultCalendar('family')).toBe('family');
    expect(calendarChoice(null, 'family')).toBe('family');
    expect(calendarChoice('personal', 'family')).toBe('personal');
    expect(calendarChoice(undefined, '')).toBe('personal');
  });
});

describe('every creation path', () => {
  it('starts on the own calendar before any event was made, who the event is for', () => {
    expect(calendarOf(parseEntry('Coffee with Mila friday 10:00', ctx()))).toBe('personal');
    expect(calendarOf(parseEntry('Dentist friday 10:00', ctx()))).toBe('personal');
    expect(dropEventDraft('Sports day', '2026-11-11', '<a@b>').calendar).toBe('personal');
    expect(defaultCalendar()).toBe('personal');
  });

  it('follows the calendar last used, in the typed line, the mail drop and the drag draft alike', async () => {
    await createEvent({ event: { summary: 'Camp' }, collections, people, me, calendar: 'family' });
    expect(useCalendarPrefs.getState().lastCalendar).toBe('family');
    expect(calendarOf(parseEntry('Coffee with Mila friday 10:00', ctx()))).toBe('family');
    expect(calendarOf(parseEntry('Dentist friday 10:00', ctx()))).toBe('family');
    expect(dropEventDraft('Sports day', '2026-11-11', '<a@b>').calendar).toBe('family');
    expect(defaultCalendar()).toBe('family');
  });

  it('keeps a calendar the line names, over the last used', () => {
    useCalendarPrefs.setState({ lastCalendar: 'family' });
    expect(calendarOf(parseEntry('Dentist friday 10:00 personal calendar', ctx()))).toBe('personal');
    useCalendarPrefs.setState({ lastCalendar: 'personal' });
    expect(calendarOf(parseEntry('Dentist friday 10:00 family calendar', ctx()))).toBe('family');
  });

  it('puts a form without a choice (the drag popover save) on the same calendar as the typed line, same colour', async () => {
    await createEvent({ event: { summary: 'Typed', for: [H3_DEFAULT_PEOPLE.mila] }, collections, people, me, calendar: calendarOf(parseEntry('Typed with Mila friday 10:00', ctx())) });
    await createEvent({ event: { summary: 'Dragged' }, collections, people, me });
    expect(queued.calls.map((c) => c.collection)).toEqual([idOf('personal'), idOf('personal')]);
  });

  it('remembers each creation as the next one\'s default', async () => {
    await createEvent({ event: { summary: 'A' }, collections, people, me, calendar: 'family' });
    await createEvent({ event: { summary: 'B' }, collections, people, me });
    await createEvent({ event: { summary: 'C' }, collections, people, me, calendar: 'personal' });
    await createEvent({ event: { summary: 'D' }, collections, people, me });
    expect(queued.calls.map((c) => c.collection)).toEqual([idOf('family'), idOf('family'), idOf('personal'), idOf('personal')]);
  });

  it('names the person\'s own calendar the same wherever it is named: the switch, the paste toast, the import list', () => {
    expect(calendarName({ slug: 'personal', name: 'Personal' })).toBe('Your calendar');
    expect(CALENDAR_LABEL.personal).toBe('Your calendar');
    expect(calendarName({ slug: 'family', name: 'Family' })).toBe('Family');
  });
});

describe('calendarKindName', () => {
  it('says the same words as the card\'s calendar line', async () => {
    const { calendarKindName } = await import('./calendarDefault');
    expect(calendarKindName('personal')).toBe('Your calendar');
    expect(calendarKindName('family')).toBe('Family calendar');
  });
});
