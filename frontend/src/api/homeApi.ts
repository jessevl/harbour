/**
 * @file homeApi.ts
 * @description The typed client of `GET /api/home` (docs/api/sharing.md, the family home page): Today as the family page may show it, with each person's next item. The version is sent as `If-None-Match`, so an unchanged answer costs a 304.
 * Used by: the family home page (features/home).
 */
import { pb } from './client';
import type { Instance, Meal } from './davTypes';
import type { TodayQuestion, Whereabouts } from './familyTypes';
import { isRecord } from './parse';

/** What a person does next: a timed item, an all-day place, or a care block until it ends. */
export interface HomeNext {
  /** RFC 3339 with the zone's offset; null for an all-day item. */
  start: string | null;
  summary: string;
  allDay: boolean;
  /** "HH:MM" when a block ends (care). */
  until?: string;
  /** The person who takes them, a user id. */
  with: string | null;
}

export interface HomePerson {
  user: string;
  where: Whereabouts;
  next: HomeNext | null;
}

export interface HomeAnswer {
  date: string;
  tz: string;
  version: string;
  people: HomePerson[];
  timeline: Instance[];
  dinner: Meal | null;
  question: TodayQuestion | null;
}

export type HomeResult = { status: 'ok'; answer: HomeAnswer } | { status: 'not-modified' };

function isHome(data: unknown): data is HomeAnswer {
  return isRecord(data) && typeof data.version === 'string' && typeof data.date === 'string' && Array.isArray(data.people);
}

/** The family home page for `date` (`YYYY-MM-DD`; empty is today in the household's zone). */
export async function getHome(date: string, ifNoneMatch?: string): Promise<HomeResult> {
  let status = 0;
  const data: unknown = await pb.send('/api/home', {
    method: 'GET',
    query: date ? { date } : {},
    headers: ifNoneMatch ? { 'If-None-Match': `"${ifNoneMatch}"` } : {},
    // The SDK hides a 304 (no body, no error), so the status is read on the way through.
    fetch: async (url, config) => {
      const response = await fetch(url, config);
      status = response.status;
      return response;
    },
  });
  if (status === 304) return { status: 'not-modified' };
  if (!isHome(data)) throw new Error('The family page answered in a shape this app does not know');
  return { status: 'ok', answer: { ...data, timeline: data.timeline ?? [], dinner: data.dinner ?? null, question: data.question ?? null, people: data.people.map((p) => ({ ...p, next: p.next ?? null })) } };
}
