/**
 * @file familyApi.ts
 * @description The typed client of docs/api/family.md: the dishes Plan dinner suggests, the family space settings (the term calendar, the dinner time, the first day of the week), and the realtime topics they follow. Subscriptions remove only their own listener, so the calendar's own subscriptions to the same topics stay.
 * Used by: the meal editor, Settings › Week and holidays, and the stores that follow the realtime topics.
 */
import { pb } from './client';
import type { CalendarChoice, Dish, FamilySettings, FamilySettingsPatch, HolidayCountry } from './familyTypes';
import { isRecord } from './parse';

/** Realtime needs server-sent events; a window without them (a test, an old browser) simply has no live updates. */
const canStream = () => typeof EventSource !== 'undefined';

/**
 * Calls `onMessage` when one of the topics (`family/settings`, `calendar/<id>`) speaks. Returns the unsubscribe function.
 * `onSubscribed` runs once the server holds every subscription: what changed while the stream was still connecting was not
 * sent, so a screen that read its state before then reads it again there.
 */
export function subscribeTopics(topics: readonly string[], onMessage: (data?: unknown) => void, onSubscribed?: () => void): () => void {
  if (!canStream()) return () => undefined;
  const stops = topics.map((topic) => pb.realtime.subscribe(topic, (data: unknown) => onMessage(data)).catch(() => undefined));
  if (onSubscribed) void Promise.all(stops).then(onSubscribed);
  return () => {
    for (const stop of stops) void stop.then((unsubscribe) => unsubscribe?.()).catch(() => undefined);
  };
}

function isDish(value: unknown): value is Dish {
  return isRecord(value) && typeof value.dish === 'string' && typeof value.times === 'number';
}

/** Dishes the household made before that start (any word) with `q`, most often made first. */
export async function getDishes(q: string, limit = 8): Promise<Dish[]> {
  const data: unknown = await pb.send('/api/family/dishes', { method: 'GET', query: { q, limit } });
  return Array.isArray(data) ? data.filter(isDish) : [];
}

/** Reads a settings answer; the first day of the week is Monday unless it says Sunday, and the built-in calendars and the countries come along when the server sends them. */
function parseSettings(data: unknown): FamilySettings {
  if (!isRecord(data) || typeof data.dinnerTime !== 'string' || typeof data.termCalendar !== 'string' || !Array.isArray(data.calendars)) {
    throw new Error('The family settings answered in a shape this app does not know');
  }
  const calendars = data.calendars.filter(isRecord).map((c): CalendarChoice => ({
    id: typeof c.id === 'string' ? c.id : '',
    name: typeof c.name === 'string' ? c.name : '',
    ...(c.builtin === true ? { builtin: true } : {}),
    ...(typeof c.until === 'string' ? { until: c.until } : {}),
  }));
  const countries = Array.isArray(data.countries)
    ? data.countries.filter(isRecord).flatMap((c): HolidayCountry[] => (typeof c.code === 'string' && typeof c.name === 'string' ? [{ code: c.code, name: c.name }] : []))
    : undefined;
  return {
    termCalendar: data.termCalendar,
    dinnerTime: data.dinnerTime,
    weekStart: data.weekStart === 'sunday' ? 'sunday' : 'monday',
    calendars,
    ...(typeof data.country === 'string' ? { country: data.country } : {}),
    ...(countries ? { countries } : {}),
    version: typeof data.version === 'string' ? data.version : '',
  };
}

/** The household's term calendar, dinner time, first day of the week and country of the public holidays (adults). */
export async function getFamilySettings(): Promise<FamilySettings> {
  return parseSettings(await pb.send('/api/family/settings', { method: 'GET' }));
}

/** Changes what is named; the answer is the settings as they are now. A calendar the person cannot use, a dinner time that is not `HH:MM`, another first day than Monday or Sunday or an unknown country is a 400 error. */
export async function patchFamilySettings(patch: FamilySettingsPatch): Promise<FamilySettings> {
  return parseSettings(await pb.send('/api/family/settings', { method: 'PATCH', body: patch }));
}
