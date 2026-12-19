/**
 * @file calendarSearchApi.ts
 * @description The client of `GET /api/calendar/search` (docs/api/calendars.md §Search): events found by words, upcoming, past or all, between two days, a page at a time. Each hit is the object with its next instance (upcoming) or its last (past); `next` of the answer is the cursor of the following page, empty at the end. With the fixtures switch on, the in-memory week answers.
 * Used by: the calendar's search field (features/calendar/CalendarSearch).
 */
import { pb } from './client';
import type { CalObject, Instance } from './davTypes';
import { fixtureMode } from './fixtures/mode';

export type SearchWhen = 'upcoming' | 'past' | 'all';

export interface EventSearchRequest {
  q: string;
  when?: SearchWhen;
  /** A day (`YYYY-MM-DD`), the first one searched. */
  from?: string;
  /** The day after the last one searched. */
  to?: string;
  limit?: number;
  cursor?: string;
}

export interface EventHit {
  object: CalObject;
  next: Instance | null;
  last: Instance | null;
}

export interface EventSearchAnswer {
  hits: EventHit[];
  next: string;
}

export async function searchEvents(request: EventSearchRequest): Promise<EventSearchAnswer> {
  if (fixtureMode()) return (await import('./fixtures/fixtureServer')).search(request);
  const query: Record<string, string> = { q: request.q };
  if (request.when) query.when = request.when;
  if (request.from) query.from = request.from;
  if (request.to) query.to = request.to;
  if (request.limit) query.limit = String(request.limit);
  if (request.cursor) query.cursor = request.cursor;
  const data: unknown = await pb.send('/api/calendar/search', { method: 'GET', query });
  const answer = data as Partial<EventSearchAnswer> | null;
  const hits = Array.isArray(answer?.hits) ? answer.hits : [];
  // The server leaves out `for` of an instance when unset; the app reads it as empty.
  const fill = (instance: Instance | null): Instance | null => (instance ? { ...instance, for: instance.for ?? [] } : null);
  return { hits: hits.map((hit) => ({ ...hit, next: fill(hit.next), last: fill(hit.last) })), next: typeof answer?.next === 'string' ? answer.next : '' };
}
