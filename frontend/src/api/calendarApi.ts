/**
 * @file calendarApi.ts
 * @description The typed client of docs/api/calendars.md: the collections, a window of the calendar (`range`, with the version as `If-None-Match` so an unchanged window costs a 304), creating, changing and deleting events, dinners through the record API, and the realtime topics. With the fixtures switch on (api/fixtures/mode.ts) the same calls are answered by an in-memory seed week, loaded as a separate chunk.
 * Used by: the sync engine (writes and windows) and the calendar store (collections).
 */
import { ClientResponseError } from 'pocketbase';
import { pb } from './client';
import type { CalCollection, CalObject, CreateBody, CreateResult, EventFields, Instance, Meal, PatchBody, RangeAnswer, WriteResult } from './davTypes';
import { fixtureMode } from './fixtures/mode';
import { isRecord } from './parse';

export type RangeResult = { status: 'ok'; answer: RangeAnswer } | { status: 'not-modified' };

export interface RangeRequest {
  from: string;
  to: string;
  tz?: string;
  collections?: string[];
  /** The `version` of the cached answer. */
  ifNoneMatch?: string;
}

async function fixtures() {
  return import('./fixtures/fixtureServer');
}

function isRange(data: unknown): data is RangeAnswer {
  return isRecord(data) && typeof data.version === 'string' && Array.isArray(data.instances) && Array.isArray(data.objects) && isRecord(data.status);
}

/** The server leaves out `for` of an instance when unset; the app reads it as empty. */
function withDefaults(instance: Instance): Instance {
  return { ...instance, for: instance.for ?? [] };
}

function listOf<T>(data: unknown, key: string): T[] {
  return isRecord(data) && Array.isArray(data[key]) ? (data[key] as T[]) : [];
}

export async function getCollections(): Promise<CalCollection[]> {
  if (fixtureMode()) return (await fixtures()).collections();
  const data: unknown = await pb.send('/api/calendar/collections', { method: 'GET' });
  return Array.isArray(data) ? (data as CalCollection[]) : [];
}

export async function getRange(request: RangeRequest): Promise<RangeResult> {
  if (fixtureMode()) return (await fixtures()).range(request);
  const query: Record<string, string> = { from: request.from, to: request.to };
  if (request.tz) query.tz = request.tz;
  if (request.collections && request.collections.length > 0) query.collections = request.collections.join(',');
  let status = 0;
  const data: unknown = await pb.send('/api/calendar/range', {
    method: 'GET',
    query,
    headers: request.ifNoneMatch ? { 'If-None-Match': `"${request.ifNoneMatch}"` } : {},
    // The SDK hides a 304 (no body, no error), so the status is read on the way through.
    fetch: async (url, config) => {
      const response = await fetch(url, config);
      status = response.status;
      return response;
    },
  });
  if (status === 304) return { status: 'not-modified' };
  if (!isRange(data)) throw new Error('The calendar answered in a shape this app does not know');
  return { status: 'ok', answer: { ...data, instances: data.instances.map(withDefaults) } };
}

export async function getObject(id: string): Promise<CalObject> {
  if (fixtureMode()) return (await fixtures()).object(id);
  return (await pb.send(`/api/calendar/objects/${encodeURIComponent(id)}`, { method: 'GET' })) as CalObject;
}

/** `preview` is what the device parsed from a typed line; only the fixtures use it, since they cannot parse a line themselves (the server does). */
export async function createEvent(body: CreateBody, preview?: EventFields): Promise<CreateResult> {
  if (fixtureMode()) return (await fixtures()).create(body, preview);
  const result = (await pb.send('/api/calendar/events', { method: 'POST', body })) as CreateResult;
  return { ...result, instances: (result.instances ?? []).map(withDefaults) };
}

function ifMatchHeader(ifMatch: string | undefined): Record<string, string> {
  return ifMatch ? { 'If-Match': ifMatch } : {};
}

export async function patchEvent(id: string, body: PatchBody, ifMatch?: string): Promise<WriteResult> {
  if (fixtureMode()) return (await fixtures()).patch(id, body);
  const data: unknown = await pb.send(`/api/calendar/events/${encodeURIComponent(id)}`, { method: 'PATCH', body, headers: ifMatchHeader(ifMatch) });
  return { object: (isRecord(data) ? data.object : undefined) as CalObject, conflicts: listOf<string>(data, 'conflicts') };
}

/** Sends the guests the change to an event they were invited to ("Updated invitation"; the server raises SEQUENCE only now). */
export async function sendGuestUpdate(id: string, attendees: string[]): Promise<void> {
  if (fixtureMode()) return;
  await pb.send(`/api/calendar/events/${encodeURIComponent(id)}/invitations`, { method: 'POST', body: { attendees, update: true } });
}

export interface DeleteRequest {
  scope?: 'series' | 'occurrence' | 'following';
  recurrenceId?: string;
  ifMatch?: string;
  silent?: boolean;
  /** False deletes a whole event without keeping a copy in Recently deleted (Undo of Duplicate). */
  keep?: boolean;
}

export async function deleteEvent(id: string, request: DeleteRequest = {}): Promise<void> {
  if (fixtureMode()) return (await fixtures()).remove(id, request);
  const query: Record<string, string> = {};
  if (request.scope) query.scope = request.scope;
  if (request.recurrenceId) query.recurrenceId = request.recurrenceId;
  if (request.silent) query.notify = '0';
  if (request.keep === false) query.keep = '0';
  await pb.send(`/api/calendar/events/${encodeURIComponent(id)}`, { method: 'DELETE', query, headers: ifMatchHeader(request.ifMatch) });
}

/** The fields of a dinner a person sets; the server validates them (a dish, anyone or no cooking). */
export type MealInput = Pick<Meal, 'date' | 'dish' | 'cook' | 'verb' | 'anyone' | 'noCooking' | 'reason'>;

function toMeal(record: Record<string, unknown>): Meal {
  const text = (value: unknown) => (typeof value === 'string' ? value : '');
  return {
    id: text(record.id),
    date: text(record.date).slice(0, 10),
    dish: text(record.dish),
    cook: text(record.cook),
    verb: record.verb === 'picks' ? 'picks' : 'cooks',
    anyone: record.anyone === true,
    noCooking: record.noCooking === true,
    reason: text(record.reason),
  };
}

export async function upsertMeal(input: MealInput, id?: string): Promise<Meal> {
  if (fixtureMode()) return (await fixtures()).upsertMeal(input, id);
  const record = id ? await pb.collection('meals').update(id, input) : await pb.collection('meals').create(input);
  return toMeal({ ...record });
}

export async function deleteMealRecord(id: string): Promise<void> {
  if (fixtureMode()) return (await fixtures()).deleteMeal(id);
  await pb.collection('meals').delete(id);
}

/** What a `calendar/<collection>` message carries (docs/api/calendars.md, Realtime): never event data. */
export interface CalendarMessage {
  collection: string;
  modseq?: number;
  ruleEpoch?: number;
  changed?: string[];
  removed?: string[];
  rules?: boolean;
}

/** Realtime needs server-sent events; a window without them (a test, an old browser) simply has no live updates. */
const canStream = () => typeof EventSource !== 'undefined';

function toMessage(data: unknown): CalendarMessage | null {
  if (!isRecord(data) || typeof data.collection !== 'string') return null;
  return data as unknown as CalendarMessage;
}

/** Calls `onMessage` for each message of a collection's topic. Returns the unsubscribe function. */
export function subscribeCalendar(collectionId: string, onMessage: (message: CalendarMessage) => void): () => void {
  if (fixtureMode() || !canStream()) return () => undefined;
  const topic = `calendar/${collectionId}`;
  void pb.realtime
    .subscribe(topic, (data: unknown) => {
      const message = toMessage(data);
      if (message) onMessage(message);
    })
    .catch(() => undefined);
  return () => void pb.realtime.unsubscribe(topic).catch(() => undefined);
}

/** Dinners are PocketBase's own record events. */
export function subscribeMeals(onChange: () => void): () => void {
  if (fixtureMode() || !canStream()) return () => undefined;
  void pb.collection('meals').subscribe('*', () => onChange()).catch(() => undefined);
  return () => void pb.collection('meals').unsubscribe('*').catch(() => undefined);
}

/** Calls back when the realtime connection is made again with a new client id (events sent meanwhile were lost). */
export function subscribeReconnect(onReconnect: () => void): () => void {
  if (fixtureMode() || !canStream()) return () => undefined;
  let first = true;
  void pb.realtime
    .subscribe('PB_CONNECT', () => {
      if (first) first = false;
      else onReconnect();
    })
    .catch(() => undefined);
  return () => void pb.realtime.unsubscribe('PB_CONNECT').catch(() => undefined);
}

/** The server's status of a failed call, or null for an error that is not a response (a network failure has status 0). */
export function responseStatus(error: unknown): number | null {
  return error instanceof ClientResponseError ? error.status : null;
}

/** A free stretch from GET /api/calendar/free: times only, in the household's zone. */
export interface FreeSlot {
  start: string;
  end: string;
}

export interface FreeRequest {
  from: string;
  days: number;
  minutes: number;
  people: readonly string[];
  workdays: boolean;
}

/** The stretches in which the caller and the chosen people are all free, 08:00 to 20:00. The fixtures know no other week, so they answer none. */
export async function getFreeSlots(request: FreeRequest): Promise<FreeSlot[]> {
  if (fixtureMode()) return [];
  const query: Record<string, string> = { from: request.from, days: String(request.days), minutes: String(request.minutes), start: '08:00', end: '20:00' };
  if (request.people.length > 0) query.people = request.people.join(',');
  if (request.workdays) query.workdays = '1';
  return listOf<FreeSlot>(await pb.send('/api/calendar/free', { method: 'GET', query }), 'slots');
}

/** Copies an event: same time and repeat, no guests. The copy goes to the same calendar, or the caller's own. */
export async function duplicateObject(id: string): Promise<CreateResult> {
  if (fixtureMode()) throw new Error('Duplicating needs the server');
  const result = (await pb.send(`/api/calendar/objects/${encodeURIComponent(id)}/duplicate`, { method: 'POST', body: {} })) as CreateResult;
  return { ...result, instances: (result.instances ?? []).map(withDefaults) };
}

/** Changes the default reminder of a calendar: a duration such as `-PT15M`, or empty for none. Answers the calendar as it is now. */
export async function patchCollectionAlarm(collection: CalCollection, change: { alarmTimed?: string; alarmDay?: string }): Promise<CalCollection> {
  if (fixtureMode()) return { ...collection, ...change };
  const data: unknown = await pb.send(`/api/calendar/collections/${collection.id}`, { method: 'PATCH', body: change });
  return isRecord(data) && typeof data.id === 'string' ? (data as unknown as CalCollection) : collection;
}

/** A calendar published as a link (docs/api/calendars.md, Publish a calendar as a link). */
export interface CalendarFeed {
  active: boolean;
  level?: 'busy' | 'everything';
  url?: string;
  fetches?: number;
  lastFetched?: string | null;
}

/** In the fixture world the link is a made-up address, kept for the session. */
const fixtureFeeds = new Map<string, CalendarFeed>();

export async function getCalendarFeed(collectionId: string): Promise<CalendarFeed> {
  if (fixtureMode()) return fixtureFeeds.get(collectionId) ?? { active: false };
  const data: unknown = await pb.send(`/api/calendar/collections/${collectionId}/feed`, { method: 'GET' });
  return isRecord(data) && typeof data.active === 'boolean' ? (data as unknown as CalendarFeed) : { active: false };
}

/** Makes the link (or a new one in place of the old, which stops working at once). */
export async function publishCalendarFeed(collectionId: string, level: 'busy' | 'everything'): Promise<CalendarFeed> {
  if (fixtureMode()) {
    const feed: CalendarFeed = { active: true, level, url: `https://harbour.example/api/feed/${Math.random().toString(36).slice(2)}/calendar.ics`, fetches: 0, lastFetched: null };
    fixtureFeeds.set(collectionId, feed);
    return feed;
  }
  const data: unknown = await pb.send(`/api/calendar/collections/${collectionId}/feed`, { method: 'PUT', body: { level } });
  return isRecord(data) && typeof data.active === 'boolean' ? (data as unknown as CalendarFeed) : { active: false };
}

export async function revokeCalendarFeed(collectionId: string): Promise<void> {
  if (fixtureMode()) {
    fixtureFeeds.delete(collectionId);
    return;
  }
  await pb.send(`/api/calendar/collections/${collectionId}/feed`, { method: 'DELETE' });
}
