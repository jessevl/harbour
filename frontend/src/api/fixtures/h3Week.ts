/**
 * @file h3Week.ts
 * @description The range answer for the seed's week (Monday 9 to Sunday 15 November 2026) as docs/api/calendars.md shows it: 23 events (15 on the seed and 8 early-morning ones above its first hour), 6 of 7 dinners planned, and Opa's birthday. People are given by id so the same week fits the fake household whatever ids the server made. The server package's status test counts the same week; this is also the data behind the dev fixtures switch.
 * Used by: the fixture server, the status line and sync tests, the render benchmark and the visual checks.
 */
import type { Birthday, CalCollection, CalObject, EventFields, EventSource, Instance, Meal, RangeAnswer } from '../davTypes';
import type { Hue } from '../types';

/** The people of the seed's week; the ids are the household's. */
export interface H3People {
  jelle: string;
  mila: string;
  nina: string;
  tim: string;
  /** The fifth member of the fake household; part of "everyone". */
  pip: string;
}

export const H3_FROM = '2026-11-09';
export const H3_TO = '2026-11-16';
export const H3_TZ = 'Europe/Amsterdam';

export const H3_COLLECTION_IDS = {
  family: 'c0l1f4m1ly00001',
  jelle: 'c0l1j3ll30000001',
  mila: 'c0l1m4r400000001',
  work: 'c0l1w0rk00000001',
  meals: 'c0l1m3als000001',
  birthdays: 'c0l1b1rthd00001',
} as const;

/** Used when the household is not there (unit tests, a server that is down). */
export const H3_DEFAULT_PEOPLE: H3People = { jelle: 'j3ll30000000000', mila: 'm4r400000000000', nina: 'n00r00000000000', tim: 's3m00000000000a', pip: 'p1m000000000000' };

function collection(id: string, name: string, hue: Hue, extra: Partial<CalCollection>, order: number): CalCollection {
  return {
    id,
    kind: 'calendar',
    slug: name.toLowerCase().replace(/\W+/g, '-'),
    name,
    hue,
    description: '',
    owner: '',
    family: false,
    source: 'local',
    computed: '',
    component: 'VEVENT',
    work: false,
    leaveOut: false,
    readOnly: false,
    level: 'everything',
    order,
    davPath: `/dav/calendars/x/${id}/`,
    modseq: 412,
    ruleEpoch: 3,
    ...extra,
  };
}

export function h3Collections(p: H3People): CalCollection[] {
  const c = H3_COLLECTION_IDS;
  return [
    collection(c.jelle, 'Jelle', 'blue', { owner: p.jelle, origin: 'Your calendar' }, 0),
    collection(c.family, 'Family', 'gray', { family: true, origin: 'Family calendar' }, 1),
    collection(c.meals, 'Meals', 'orange', { family: true, source: 'computed', computed: 'meals', origin: 'Dinners' }, 2),
    collection(c.birthdays, 'Birthdays', 'pink', { family: true, source: 'computed', computed: 'birthdays', origin: 'Birthdays from Contacts' }, 3),
    collection(c.mila, 'Mila', 'orange', { owner: p.mila, origin: 'Mila’s calendar' }, 4),
    collection(c.work, 'Work calendars', 'gray', { owner: p.mila, work: true, leaveOut: true, level: 'busy', origin: 'Mila’s work calendar' }, 5),
  ];
}

const pad = (n: number) => String(n).padStart(2, '0');
/** `day` is the day of November 2026; the zone is CET (+01:00) for the whole week. */
const at = (day: number, time: string) => `2026-11-${pad(day)}T${time}:00+01:00`;
const wall = (day: number, time: string) => ({ dateTime: `2026-11-${pad(day)}T${time}:00`, tzid: H3_TZ });

interface Spec {
  id: string;
  day: number;
  from?: string;
  to?: string;
  summary: string;
  collection: keyof typeof H3_COLLECTION_IDS;
  hue: Hue;
  for?: string[];
  lanes: string[];
  location?: string;
  source?: EventSource;
  rrule?: string;
  /** Needs the household’s car. */
  car?: boolean;
}

function build(spec: Spec): { object: CalObject; instance: Instance } {
  const allDay = !spec.from;
  const master: EventFields = {
    uid: `uid-${spec.id}`,
    summary: spec.summary,
    start: allDay ? { date: `2026-11-${pad(spec.day)}` } : wall(spec.day, spec.from ?? '00:00'),
    end: allDay ? { date: `2026-11-${pad(spec.day + 1)}` } : wall(spec.day, spec.to ?? '00:00'),
    ...(spec.for ? { for: spec.for } : {}),
    ...(spec.location ? { location: spec.location } : {}),
    ...(spec.rrule ? { rrule: spec.rrule } : {}),
    ...(spec.car ? { car: true } : {}),
  };
  const collectionId = H3_COLLECTION_IDS[spec.collection];
  const object: CalObject = {
    id: spec.id,
    collection: collectionId,
    href: `${spec.id}.ics`,
    uid: `uid-${spec.id}`,
    etag: `"e-${spec.id}"`,
    level: 'everything',
    readOnly: false,
    updated: '2026-11-08 08:14:02.512Z',
    master,
    overrides: [],
  };
  const start = allDay ? at(spec.day, '00:00') : at(spec.day, spec.from ?? '00:00');
  const instance: Instance = {
    key: `${spec.id}/${start}`,
    object: spec.id,
    collection: collectionId,
    recurrenceId: spec.rrule ? start : null,
    override: false,
    start,
    end: allDay ? at(spec.day + 1, '00:00') : at(spec.day, spec.to ?? '00:00'),
    allDay,
    summary: spec.summary,
    ...(spec.location ? { location: spec.location } : {}),
    for: spec.for ?? [],
    car: spec.car === true,
    lanes: spec.lanes,
    status: 'confirmed',
    transp: 'opaque',
    level: 'everything',
    hue: spec.hue,
    readOnly: false,
    reminders: [],
    source: spec.source ?? null,
  };
  return { object, instance };
}

function specs(p: H3People): Spec[] {
  const all = [p.jelle, p.mila, p.nina, p.tim, p.pip];
  const family = { collection: 'family' as const, hue: 'gray' as const, lanes: all };
  return [
    { id: '0bj3ct00000f101', day: 9, from: '09:00', to: '12:00', summary: 'Deep work', collection: 'jelle', hue: 'blue', for: [p.jelle], lanes: [p.jelle] },
    { id: '0bj3ct00000f102', day: 9, from: '16:30', to: '17:30', summary: 'Swimming', collection: 'family', hue: 'teal', for: [p.nina], lanes: [p.nina] },
    { id: '0bj3ct00000f103', day: 10, summary: 'Paper bin out · Tim', ...family, for: [p.tim], lanes: [p.tim] },
    { id: '0bj3ct00000f104', day: 10, from: '15:30', to: '16:30', summary: 'Meeting', collection: 'mila', hue: 'orange', for: [p.mila], lanes: [p.mila] },
    { id: '0bj3ct00000f105', day: 10, from: '16:00', to: '17:00', summary: 'Dentist', collection: 'family', hue: 'gray', for: [p.tim, p.jelle], lanes: [p.tim, p.jelle] },
    { id: '0bj3ct00000f106', day: 11, from: '13:45', to: '14:45', summary: 'Groceries delivered', ...family },
    { id: '0bj3ct00000f001', day: 11, from: '16:45', to: '18:15', summary: 'Football', collection: 'family', hue: 'purple', for: [p.tim], lanes: [p.tim], location: 'VV Parkland', rrule: 'FREQ=WEEKLY;BYDAY=WE' },
    { id: '0bj3ct00000f108', day: 12, from: '07:30', to: '08:30', summary: 'Gym', collection: 'jelle', hue: 'blue', for: [p.jelle], lanes: [p.jelle], car: true },
    { id: '0bj3ct00000f109', day: 12, from: '16:30', to: '17:30', summary: 'Swimming', collection: 'family', hue: 'teal', for: [p.nina], lanes: [p.nina] },
    { id: '0bj3ct00000f110', day: 13, summary: 'Mila at the office', collection: 'mila', hue: 'gray', for: [p.mila], lanes: [p.mila] },
    { id: '0bj3ct00000f111', day: 13, from: '08:30', to: '08:50', summary: 'Drop-off 08:45', collection: 'family', hue: 'gray', for: [p.nina], lanes: [p.nina] },
    { id: '0bj3ct00000f112', day: 13, from: '09:00', to: '14:30', summary: 'Sports day', collection: 'family', hue: 'teal', for: [p.nina], lanes: [p.nina], location: 'Sports park West', source: { messageId: '<sports-day-2026@rozenhoek.example>', thread: '', label: 'From a mail from De Rozenhoek school' } },
    { id: '0bj3ct00000f113', day: 14, from: '10:00', to: '11:00', summary: 'Market', ...family },
    { id: '0bj3ct00000f114', day: 14, from: '13:00', to: '17:00', summary: 'Play date at Linde’s', collection: 'family', hue: 'teal', for: [p.nina], lanes: [p.nina] },
    { id: '0bj3ct00000f115', day: 15, from: '12:00', to: '15:00', summary: 'Lunch at Oma and Opa’s', collection: 'family', hue: 'gray', for: all, lanes: all, car: true },
    // Before the seed's first hour (07:00), so the week holds 23 events while the first screen shows the 15 above.
    { id: '0bj3ct00000f116', day: 9, from: '05:30', to: '06:30', summary: 'Early run', collection: 'jelle', hue: 'blue', for: [p.jelle], lanes: [p.jelle] },
    { id: '0bj3ct00000f117', day: 10, from: '05:30', to: '06:15', summary: 'Paper round', collection: 'family', hue: 'teal', for: [p.nina], lanes: [p.nina] },
    { id: '0bj3ct00000f118', day: 11, from: '05:45', to: '06:30', summary: 'Train to Utrecht', collection: 'mila', hue: 'orange', for: [p.mila], lanes: [p.mila] },
    { id: '0bj3ct00000f119', day: 12, from: '05:30', to: '06:15', summary: 'Early run', collection: 'jelle', hue: 'blue', for: [p.jelle], lanes: [p.jelle] },
    { id: '0bj3ct00000f120', day: 13, from: '05:45', to: '06:15', summary: 'Bins out', ...family },
    { id: '0bj3ct00000f121', day: 14, from: '05:00', to: '06:00', summary: 'Swim meet bus', collection: 'family', hue: 'teal', for: [p.nina], lanes: [p.nina] },
    { id: '0bj3ct00000f122', day: 15, from: '06:00', to: '06:30', summary: 'Feed the cat', ...family },
    { id: '0bj3ct00000f123', day: 15, from: '05:45', to: '06:30', summary: 'Early swim', collection: 'jelle', hue: 'blue', for: [p.jelle], lanes: [p.jelle] },
  ];
}

export function h3Meals(p: H3People): Meal[] {
  const meal = (n: number, date: number, dish: string, cook: string, verb: Meal['verb'], extra: Partial<Meal> = {}): Meal => ({
    id: `m3al000000000a${n}`,
    date: `2026-11-${pad(date)}`,
    dish,
    cook,
    verb,
    anyone: false,
    noCooking: false,
    reason: '',
    ...extra,
  });
  return [
    meal(1, 9, 'Pasta pesto', p.jelle, 'cooks'),
    meal(2, 10, 'Pumpkin soup', p.mila, 'cooks'),
    meal(3, 11, 'Leftovers', '', 'cooks', { anyone: true }),
    meal(4, 12, 'Tacos', p.jelle, 'cooks'),
    meal(5, 13, 'Pizza night', p.nina, 'picks'),
    meal(7, 15, '', '', 'cooks', { noCooking: true, reason: 'At Oma’s' }),
  ];
}

export function h3Birthdays(): Birthday[] {
  return [{ card: 'urn:uuid:0pa-hans', book: 'c0l1b00k0000001', name: 'Opa Hans', shortName: 'Opa', date: '2026-11-15', turns: 74, user: '' }];
}

/** The range answer of the seed's week for these people. */
export function buildH3Range(p: H3People = H3_DEFAULT_PEOPLE): RangeAnswer {
  const built = specs(p).map(build);
  const instances = built.map((b) => b.instance).sort((a, b) => a.start.localeCompare(b.start) || Number(b.allDay) - Number(a.allDay));
  return {
    tz: H3_TZ,
    from: H3_FROM,
    to: H3_TO,
    version: 'b41c-h3',
    collections: h3Collections(p).map((c) => ({ id: c.id, modseq: c.modseq, ruleEpoch: c.ruleEpoch, level: c.level })),
    objects: built.map((b) => b.object),
    instances,
    meals: h3Meals(p),
    birthdays: h3Birthdays(),
    status: { events: 23, dinners: { days: 7, planned: 6 } },
  };
}
