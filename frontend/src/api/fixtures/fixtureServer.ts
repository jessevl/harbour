/**
 * @file fixtureServer.ts
 * @description An in-memory stand-in for the calendar API of docs/api/calendars.md, holding the seed's week. It answers the same calls as calendarApi with the same shapes (range with versions and 304, writes with `conflicts`, dinners), so the calendar runs and its e2e specs pass before the server's calendar package exists. It is only reached through the fixtures switch (mode.ts), as its own chunk; the real server replaces it in wave 2.
 * Used by: calendarApi, behind `fixtureMode()`.
 */
import type {
  CalCollection, CalObject, CreateBody, CreateResult, EventFields, EventTime, Instance, Meal, PatchBody, RangeAnswer, WriteResult,
} from '../davTypes';
import type { DeleteRequest, MealInput, RangeRequest, RangeResult } from '../calendarApi';
import type { EventSearchAnswer, EventSearchRequest } from '../calendarSearchApi';
import { H3_NOW } from './h3Now';
import { buildH3Range, h3Collections, H3_DEFAULT_PEOPLE, H3_TZ, type H3People } from './h3Week';

interface State {
  people: H3People;
  collections: CalCollection[];
  objects: Map<string, CalObject>;
  instances: Instance[];
  meals: Meal[];
  birthdays: RangeAnswer['birthdays'];
  modseq: number;
  nextId: number;
}

let state: State | null = null;

/** Names the people of the household the fixtures should use (by first name, lowercase). Call before the first request. */
export function setFixturePeople(people: Partial<H3People>): void {
  const merged = { ...H3_DEFAULT_PEOPLE, ...people };
  const answer = buildH3Range(merged);
  state = {
    people: merged,
    collections: h3Collections(merged),
    objects: new Map(answer.objects.map((o) => [o.id, o])),
    instances: answer.instances,
    meals: answer.meals,
    birthdays: answer.birthdays,
    modseq: 412,
    nextId: 1,
  };
}

function current(): State {
  if (!state) setFixturePeople({});
  if (!state) throw new Error('fixtures are not ready');
  return state;
}

const pad = (n: number) => String(n).padStart(2, '0');
const dayOf = (iso: string) => iso.slice(0, 10);

function bump(s: State): void {
  s.modseq += 1;
}

function statusOf(s: State, from: string, to: string, instances: Instance[]): RangeAnswer['status'] {
  const computed = new Set(s.collections.filter((c) => c.computed !== '').map((c) => c.id));
  const events = instances.filter((i) => i.status !== 'cancelled' && !computed.has(i.collection));
  const days = Math.round((Date.parse(`${to}T00:00:00Z`) - Date.parse(`${from}T00:00:00Z`)) / 86_400_000);
  const planned = s.meals.filter((m) => m.date >= from && m.date < to && (m.dish !== '' || m.anyone || m.noCooking)).length;
  return { events: events.length, dinners: { days, planned } };
}

export function collections(): CalCollection[] {
  return current().collections;
}

export function range(request: RangeRequest): RangeResult {
  const s = current();
  const instances = s.instances.filter((i) => dayOf(i.start) >= request.from && dayOf(i.start) < request.to);
  const version = `fx-${s.modseq}-${request.from}-${request.to}`;
  if (request.ifNoneMatch === version) return { status: 'not-modified' };
  const ids = new Set(instances.map((i) => i.object));
  const objects = [...s.objects.values()].filter((o) => ids.has(o.id));
  const meals = s.meals.filter((m) => m.date >= request.from && m.date < request.to);
  const answer: RangeAnswer = {
    tz: request.tz ?? H3_TZ,
    from: request.from,
    to: request.to,
    version,
    collections: s.collections.map((c) => ({ id: c.id, modseq: s.modseq, ruleEpoch: c.ruleEpoch, level: c.level })),
    objects,
    instances,
    meals,
    birthdays: s.birthdays.filter((b) => b.date >= request.from && b.date < request.to),
    status: statusOf(s, request.from, request.to, instances),
  };
  return { status: 'ok', answer };
}

export function object(id: string): CalObject {
  const found = current().objects.get(id);
  if (!found) throw Object.assign(new Error('Not found'), { status: 404 });
  return found;
}

const wallOf = (t: EventTime | undefined): string => (t && 'dateTime' in t ? t.dateTime.slice(0, 19) : t ? `${t.date}T00:00:00` : '');
const instant = (t: EventTime | undefined): string => `${wallOf(t)}+01:00`;

export function create(body: CreateBody, preview?: EventFields): CreateResult {
  const s = current();
  const given = 'event' in body ? body.event : preview;
  if (!given) throw Object.assign(new Error('The fixtures cannot parse a typed line'), { status: 400 });
  const id = `0bj3ct0000fx${pad(s.nextId++)}`;
  const collection = body.collection ?? s.collections.find((c) => c.family && c.computed === '')?.id ?? '';
  const fields: EventFields = { ...given, uid: `uid-${id}` };
  const start = fields.start ?? { dateTime: '2026-11-09T09:00:00', tzid: H3_TZ };
  const allDay = 'date' in start;
  const end = fields.end ?? (allDay ? start : { dateTime: `${wallOf(start).slice(0, 11)}${pad(Math.min(23, Number(wallOf(start).slice(11, 13)) + 1))}${wallOf(start).slice(13)}`, tzid: H3_TZ });
  const obj: CalObject = { id, collection, href: `${id}.ics`, uid: `uid-${id}`, etag: `"e-${id}-1"`, level: 'everything', readOnly: false, updated: new Date().toISOString(), master: { ...fields, start, end }, overrides: [] };
  s.objects.set(id, obj);
  const people = fields.for ?? [];
  const owner = s.collections.find((c) => c.id === collection);
  const instance: Instance = {
    key: `${id}/${instant(start)}`, object: id, collection, recurrenceId: fields.rrule ? instant(start) : null, override: false, start: instant(start), end: instant(end), allDay,
    summary: fields.summary ?? '', ...(fields.location ? { location: fields.location } : {}), for: people, car: fields.car === true, lanes: people.length > 0 ? people : owner?.owner ? [owner.owner] : Object.values(s.people),
    status: 'confirmed', transp: 'opaque', level: 'everything', hue: people.length > 1 ? 'gray' : (owner?.hue ?? 'gray'), readOnly: false, reminders: [], source: null,
  };
  s.instances.push(instance);
  bump(s);
  return { object: obj, instances: [instance] };
}

/** Fields that live on an instance as well as on the object. */
const INSTANCE_FIELDS = ['summary', 'location', 'place', 'for', 'car', 'status', 'transp'] as const;

export function patch(id: string, body: PatchBody): WriteResult {
  const s = current();
  const obj = object(id);
  const conflicts: string[] = [];
  const master: Record<string, unknown> = { ...obj.master };
  for (const [field, change] of Object.entries(body.changes)) {
    if (JSON.stringify(master[field] ?? null) !== JSON.stringify(change.from ?? null)) conflicts.push(field);
    master[field] = change.to;
  }
  const updated: CalObject = { ...obj, master: master as EventFields, etag: `"e-${id}-${s.modseq + 1}"` };
  s.objects.set(id, updated);
  s.instances = s.instances.map((i) => {
    if (i.object !== id || (body.scope === 'occurrence' && i.recurrenceId !== (body.recurrenceId ?? null))) return i;
    const next: Record<string, unknown> = { ...i };
    for (const field of INSTANCE_FIELDS) if (field in body.changes) next[field] = master[field];
    return next as unknown as Instance;
  });
  bump(s);
  return { object: updated, conflicts };
}

export function remove(id: string, request: DeleteRequest): void {
  const s = current();
  const occurrence = request.scope === 'occurrence' && request.recurrenceId !== undefined;
  s.instances = s.instances.filter((i) => !(i.object === id && (!occurrence || i.recurrenceId === request.recurrenceId)));
  if (!s.instances.some((i) => i.object === id)) s.objects.delete(id);
  bump(s);
}

export function upsertMeal(input: MealInput, id?: string): Meal {
  const s = current();
  const existing = s.meals.find((m) => m.id === id || m.date === input.date);
  const meal: Meal = { id: existing?.id ?? `m3al0000fx${pad(s.nextId++)}`, ...input };
  s.meals = [...s.meals.filter((m) => m.id !== meal.id), meal];
  bump(s);
  return meal;
}

export function deleteMeal(id: string): void {
  const s = current();
  s.meals = s.meals.filter((m) => m.id !== id);
  bump(s);
}

/** Search by words in the summary and place of the week's events; "upcoming" and "past" are told from the seeded week's now. */
export function search(request: EventSearchRequest): EventSearchAnswer {
  const s = current();
  const words = request.q.toLowerCase().split(/\s+/).filter((w) => w !== '');
  const now = H3_NOW.slice(0, 19);
  const found = s.instances.filter((i) => {
    const text = `${i.summary} ${i.location ?? ''}`.toLowerCase();
    if (words.length === 0 || !words.every((w) => text.split(/[^\p{L}\p{N}]+/u).some((t) => t.startsWith(w)))) return false;
    if (request.from && dayOf(i.start) < request.from) return false;
    if (request.to && dayOf(i.start) >= request.to) return false;
    if (request.when === 'upcoming') return i.end.slice(0, 19) > now;
    if (request.when === 'past') return i.end.slice(0, 19) <= now;
    return true;
  });
  const sorted = [...found].sort((a, b) => (request.when === 'past' ? b.start.localeCompare(a.start) : a.start.localeCompare(b.start)));
  const offset = Number(request.cursor ?? '0') || 0;
  const limit = request.limit ?? 20;
  const page = sorted.slice(offset, offset + limit);
  const hits = page.flatMap((i) => {
    const object = s.objects.get(i.object);
    return object ? [{ object, next: request.when === 'past' ? null : i, last: request.when === 'past' ? i : null }] : [];
  });
  return { hits, next: offset + limit < sorted.length ? String(offset + limit) : '' };
}
