/**
 * @file careApi.ts
 * @description The typed client of docs/api/care.md for the care week, the day panel, the plan, the places, Add care (preview and save), the sick sheet: the week with its version as `If-None-Match` (an unchanged answer costs a 304), the day, the plan, the places (add, change, delete), a handoff's person or time, Swap this day with its clash answer, away days (helpers' and adults'), and the realtime topic `care`. Answers are read into the typed shapes; an answer that is not the shape of its endpoint is an error.
 * Used by: the care store and the care features.
 */
import { ClientResponseError } from 'pocketbase';
import { CARE_KIND_BY_ID, type CareKindId } from '@/generated/careKinds';
import { pb } from './client';
import type { CareAsk, CareBlock, CareClash, CareDay, CareDayAnswer, CarePlace, CarePlan, CareSettings, CareWeek, Handoff, PlaceFields, PreparedMail, PreviewAnswer, RuleDraft, SickChoice, SickResult, SickSheetData } from './careTypes';
import { isRecord } from './parse';
import { subscribeTopics } from './familyApi';

export type WeekResult = { status: 'ok'; week: CareWeek } | { status: 'not-modified' };

const knownKind = (value: unknown): value is CareKindId => typeof value === 'string' && value in CARE_KIND_BY_ID;

function block(data: CareBlock): CareBlock {
  return { ...data, people: data.people ?? [], halves: data.halves ?? [], label: data.label ?? '', where: data.where ?? '', event: data.event ?? null, rule: data.rule ?? null, override: data.override ?? null, reason: data.reason ?? null, state: data.state ?? null };
}

function handoff(data: Handoff): Handoff {
  return { ...data, legs: data.legs ?? [], children: data.children ?? [], at: data.at ?? [], where: data.where ?? '', event: data.event ?? null, by: data.by ?? null, doneAt: data.doneAt ?? null, doneBy: data.doneBy ?? null };
}

function day<T extends CareDay>(data: T): T {
  return {
    ...data,
    blocks: (data.blocks ?? []).filter((b) => knownKind(b.kind)).map(block),
    handoffs: (data.handoffs ?? []).map(handoff),
    helpers: (data.helpers ?? []).map((h) => ({ ...h, entries: h.entries ?? [] })),
  };
}

function isWeek(data: unknown): data is CareWeek {
  return isRecord(data) && typeof data.version === 'string' && typeof data.from === 'string' && Array.isArray(data.days) && Array.isArray(data.children) && isRecord(data.status);
}

function isDay(data: unknown): data is CareDayAnswer {
  return isRecord(data) && typeof data.date === 'string' && Array.isArray(data.blocks);
}

/** The week holding `from` (moved back to its Monday by the server), as the signed-in person may see it. */
export async function getWeek(from: string, ifNoneMatch?: string): Promise<WeekResult> {
  let status = 0;
  const data: unknown = await pb.send('/api/care/week', {
    method: 'GET',
    query: { from },
    headers: ifNoneMatch ? { 'If-None-Match': `"${ifNoneMatch}"` } : {},
    // The SDK hides a 304 (no body, no error), so the status is read on the way through.
    fetch: async (url, config) => {
      const response = await fetch(url, config);
      status = response.status;
      return response;
    },
  });
  if (status === 304) return { status: 'not-modified' };
  if (!isWeek(data)) throw new Error('The care week answered in a shape this app does not know');
  const { status: line } = data;
  return { status: 'ok', week: { ...data, days: data.days.map(day), away: data.away ?? [], status: { ...line, openHandoffs: line.openHandoffs ?? [] } } };
}

/** One day with each block's panel (drop-off, pick-up, group). */
export async function getDay(date: string): Promise<CareDayAnswer> {
  const data: unknown = await pb.send('/api/care/day', { method: 'GET', query: { date } });
  if (!isDay(data)) throw new Error('The care day answered in a shape this app does not know');
  return { ...day(data), panel: isRecord(data.panel) ? data.panel : {} };
}

type UsualByChild = CarePlan['usual']['A'];

/** The server's plan: `usual` is per child, or per week type ("A", "B") when the plan has both. */
interface RawPlan extends Omit<CarePlan, 'usual'> {
  usual: UsualByChild | CarePlan['usual'];
}

function isPlan(data: unknown): data is RawPlan {
  return isRecord(data) && isRecord(data.usual) && Array.isArray(data.places) && (data.weeks === 'every' || data.weeks === 'ab');
}

function hasWeekTypes(usual: RawPlan['usual']): usual is CarePlan['usual'] {
  return 'A' in usual && 'B' in usual && !Array.isArray(usual.A);
}

/** The usual week as of `date` (empty is today). Adults only. */
export async function getPlan(date: string): Promise<CarePlan> {
  const data: unknown = await pb.send('/api/care/plan', { method: 'GET', query: date ? { date } : {} });
  if (!isPlan(data)) throw new Error('The care plan answered in a shape this app does not know');
  const usual = hasWeekTypes(data.usual) ? data.usual : { A: data.usual, B: data.usual };
  return { ...data, usual, helperDays: data.helperDays ?? [], nextAway: data.nextAway ?? null, away: data.away ?? [] };
}

function isPlace(data: unknown): data is CarePlace {
  return isRecord(data) && typeof data.id === 'string' && typeof data.name === 'string' && knownKind(data.kind);
}

function place(data: CarePlace): CarePlace {
  return { ...data, children: data.children ?? [], hours: data.hours ?? [], closed: { ...data.closed, days: data.closed?.days ?? [] }, extraDays: data.extraDays ?? null, nextClosed: data.nextClosed ?? null };
}

/** The household's places. */
export async function getPlaces(): Promise<CarePlace[]> {
  const data: unknown = await pb.send('/api/care/places', { method: 'GET' });
  if (!Array.isArray(data) || !data.every(isPlace)) throw new Error('The places answered in a shape this app does not know');
  return data.map(place);
}

/** A card of the Family book that holds care: its UID (the id the care names it by), name and the address Harbour mails (empty when it has none). */
export interface CareContact {
  id: string;
  name: string;
  email: string;
}

/** The Family-book cards the care names anywhere, so every screen can write their names. */
export async function getCareContacts(): Promise<CareContact[]> {
  const data: unknown = await pb.send('/api/care/contacts', { method: 'GET' });
  if (!Array.isArray(data)) throw new Error('The care contacts answered in a shape this app does not know');
  return data.filter(isRecord).flatMap((c) => (typeof c.id === 'string' && typeof c.name === 'string' ? [{ id: c.id, name: c.name, email: typeof c.email === 'string' ? c.email : '' }] : []));
}

export async function createPlace(fields: PlaceFields): Promise<CarePlace> {
  const data: unknown = await pb.send('/api/care/places', { method: 'POST', body: fields });
  if (!isPlace(data)) throw new Error('The places answered in a shape this app does not know');
  return place(data);
}

export async function patchPlace(id: string, fields: PlaceFields): Promise<void> {
  await pb.send(`/api/care/places/${encodeURIComponent(id)}`, { method: 'PATCH', body: fields });
}

/** A place still in use by rules is a 409 error. */
export async function deletePlace(id: string): Promise<void> {
  await pb.send(`/api/care/places/${encodeURIComponent(id)}`, { method: 'DELETE' });
}

function isSettings(data: unknown): data is CareSettings {
  return isRecord(data) && isRecord(data.day) && typeof data.day.start === 'string' && typeof data.day.end === 'string' && typeof data.day.midday === 'string' && Array.isArray(data.day.weekdays);
}

/** The care day (start, midday, end) and the weekdays it runs on. */
export async function getSettings(): Promise<CareSettings> {
  const data: unknown = await pb.send('/api/care/settings', { method: 'GET' });
  if (!isSettings(data)) throw new Error('The care settings answered in a shape this app does not know');
  return data;
}

/** Marks for handoff legs: who does them ("Who?" is `null`) and when. */
export async function patchHandoffs(body: { legs: string[]; by?: string | null; time?: string }): Promise<void> {
  await pb.send('/api/care/handoffs', { method: 'PATCH', body });
}

/** Swap this day. A clash is a 409 error (`conflictOf`); `replaces` names the rules on the new day to replace. */
export async function swapDay(body: { child: string; rule: string; from: string; to: string; replaces?: string[] }): Promise<void> {
  await pb.send('/api/care/swap', { method: 'POST', body });
}

/** People away on some days: helpers and adults (an adult may mark any of them). */
export async function createAway(body: { people: string[]; from: string; to: string }): Promise<void> {
  await pb.send('/api/care/away', { method: 'POST', body });
}

/** Takes a stretch of away days off. */
export async function deleteAwayDays(id: string): Promise<void> {
  await pb.send(`/api/care/away/${encodeURIComponent(id)}`, { method: 'DELETE' });
}

/** What a 409 answer says: the message and the clashes it names, or null for any other error. */
export function conflictOf(error: unknown): { message: string; clashes: CareClash[] } | null {
  if (!(error instanceof ClientResponseError) || error.status !== 409) return null;
  const data: unknown = error.response.data;
  const isClash = (c: unknown): c is CareClash => isRecord(c) && typeof c.date === 'string' && typeof c.with === 'string';
  const clashes = isRecord(data) && Array.isArray(data.clashes) ? data.clashes.filter(isClash) : [];
  const message = typeof error.response.message === 'string' ? error.response.message : 'That cannot be done.';
  return { message, clashes };
}

/** Calls `onMessage` when care changes (topic `care`). Returns the unsubscribe function. */
export function subscribeCare(onMessage: () => void): () => void {
  return subscribeTopics(['care'], onMessage);
}

function preparedMail(data: unknown): PreparedMail {
  if (!isRecord(data)) return {};
  return { ...(typeof data.draft === 'string' ? { draft: data.draft } : {}), ...(typeof data.mailto === 'string' ? { mailto: data.mailto } : {}) };
}

/** Who can stay with a sick child, what moves, and the mail to the place. */
export async function getSick(child: string, date: string): Promise<SickSheetData> {
  const data: unknown = await pb.send('/api/care/sick', { method: 'GET', query: { child, date } });
  if (!isRecord(data) || !Array.isArray(data.options)) throw new Error('The sick sheet answered in a shape this app does not know');
  const sheet = data as unknown as SickSheetData;
  return { ...sheet, blocks: (sheet.blocks ?? []).map(block), moves: (sheet.moves ?? []).map(handoff), mail: sheet.mail ?? null };
}

export async function postSick(choice: SickChoice): Promise<SickResult> {
  const data: unknown = await pb.send('/api/care/sick', { method: 'POST', body: choice });
  const list = isRecord(data) && Array.isArray(data.drafts) ? data.drafts.map(preparedMail) : [];
  return { ...preparedMail(data), drafts: list };
}

/** Add care's live preview: the child's first week with the drafts in. */
export async function previewRules(rules: RuleDraft[], replacing?: { series: string; fromDate: string }): Promise<PreviewAnswer> {
  const data: unknown = await pb.send('/api/care/preview', { method: 'POST', body: { rules, ...(replacing ?? {}) } });
  if (!isRecord(data) || !Array.isArray(data.blocks) || !Array.isArray(data.taken)) throw new Error('The preview answered in a shape this app does not know');
  const answer = data as unknown as PreviewAnswer;
  return { ...answer, clashes: answer.clashes ?? [], asks: answer.asks ?? [] };
}

/** Saves the rules (a draft stays out of everything but the plan); the answer says whom it asked. */
export async function saveRules(rules: RuleDraft[], draft: boolean, allowClash = false): Promise<{ asks: CareAsk[] }> {
  const data: unknown = await pb.send('/api/care/rules', { method: 'POST', body: { rules, draft, ...(allowClash ? { allowClash } : {}) } });
  return { asks: isRecord(data) && Array.isArray(data.asks) ? (data.asks as CareAsk[]) : [] };
}


/** Changes one rule; with `fromDate` in the body, from that date on (the old rule ends the day before). */
export async function patchRule(id: string, body: Record<string, unknown>): Promise<void> {
  await pb.send(`/api/care/rules/${encodeURIComponent(id)}`, { method: 'PATCH', body });
}

/** Deletes a rule, or with `from` ends it the day before. */
export async function deleteRule(id: string, from = ''): Promise<void> {
  await pb.send(`/api/care/rules/${encodeURIComponent(id)}`, { method: 'DELETE', query: from ? { from } : {} });
}

/** Replaces a series' rules from a date in one request: the old ones end the day before, the new ones start on it in the same series. */
export async function replaceSeries(series: string, fromDate: string, rules: RuleDraft[]): Promise<{ asks: CareAsk[] }> {
  const data: unknown = await pb.send(`/api/care/series/${encodeURIComponent(series)}`, { method: 'PUT', body: { fromDate, rules } });
  return { asks: isRecord(data) && Array.isArray(data.asks) ? (data.asks as CareAsk[]) : [] };
}

/** How many hand-changed drop-offs and pick-ups on later dates go when the series stops from `from` ('' for the whole series). */
export async function countChangedOnStop(series: string, from = ''): Promise<number> {
  const data: unknown = await pb.send(`/api/care/series/${encodeURIComponent(series)}`, { method: 'DELETE', query: { dryRun: '1', ...(from ? { from } : {}) } });
  return isRecord(data) && typeof data.changed === 'number' ? data.changed : 0;
}

/** Deletes a series, or with `from` ends it the day before. */
export async function deleteSeries(series: string, from = ''): Promise<void> {
  await pb.send(`/api/care/series/${encodeURIComponent(series)}`, { method: 'DELETE', query: from ? { from } : {} });
}
