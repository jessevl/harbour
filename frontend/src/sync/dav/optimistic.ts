/**
 * @file optimistic.ts
 * @description What a queued write looks like before the server has answered, as pure functions over a range answer: a patch changes the object and the instances it shows (fields that do not move time update every cached instance of the object; a time change marks the block pending until the answer refetches the window), a delete removes the instance or the object (unless its Undo waits in the queue too: withoutUndone), a create shows a temporary instance. Used twice: when the person makes the change, and again on every window that arrives while the write is still queued, so a refetch never flickers the change away.
 * Used by: the operations and the window cache.
 */
import dayjs from 'dayjs';
import timezone from 'dayjs/plugin/timezone';
import utc from 'dayjs/plugin/utc';
import type { CalObject, CreateBody, EventFields, EventTime, FieldChange, Instance, Meal, PatchBody, RangeAnswer } from '@/api/davTypes';
import { addDays, daysBetween, dayOf, zoneOr } from '@/lib/calendarDates';
import type { QueuedOp } from '../offlineDb';

dayjs.extend(utc);
dayjs.extend(timezone);

/** Fields an instance carries besides its times. */
const INSTANCE_FIELDS = ['summary', 'location', 'place', 'for', 'car', 'travel', 'status', 'transp'] as const;
/** Fields that move an instance in time: the block shows as pending until the server's answer. */
const TIME_FIELDS = ['start', 'end', 'rrule', 'exdates', 'rdates'] as const;

export interface DeleteOp {
  scope?: 'series' | 'occurrence' | 'following';
  recurrenceId?: string;
  /** Delete without telling the guests (no cancellation by mail). */
  silent?: boolean;
  /** False keeps no copy in Recently deleted: Undo of Duplicate takes the copy back as if it had never been. */
  keep?: boolean;
}

/**
 * Undo of a delete. A whole delete is restored on the server (Recently deleted keeps the text); a delete of one
 * occurrence or of the ones after it was an edit of the series' dates, so its Undo puts back the dates the device
 * held before: `dates` holds their values (exdates, rdates, and for `following` the rule).
 */
export interface RestoreOp {
  scope: 'series' | 'occurrence' | 'following';
  dates?: Record<string, unknown>;
}

/** The colour and lanes a changed event will have once the server answers, worked out when the change is made (the people and calendars are known there, not here). */
export interface PatchPreview {
  hue: Instance['hue'];
  lanes: string[];
}

/** A queued patch: the request body, and what its blocks should look like meanwhile. The preview is not sent. */
export type QueuedPatch = PatchBody & { preview?: PatchPreview };

function touches(instance: Instance, objectId: string, scope: string | undefined, recurrenceId: string | undefined): boolean {
  if (instance.object !== objectId) return false;
  if (recurrenceId === undefined) return true;
  if (scope === 'occurrence') return instance.recurrenceId === recurrenceId;
  // This and following: the named occurrence and the ones after it.
  if (scope === 'following') return instance.recurrenceId === null || Date.parse(instance.recurrenceId) >= Date.parse(recurrenceId);
  return true;
}

function mapInstances(answer: RangeAnswer, fn: (instance: Instance) => Instance): RangeAnswer {
  return { ...answer, instances: answer.instances.map(fn) };
}

function mapObject(answer: RangeAnswer, id: string, fn: (object: CalObject) => CalObject): RangeAnswer {
  return { ...answer, objects: answer.objects.map((object) => (object.id === id ? fn(object) : object)) };
}

const wallOf = (time: EventTime | undefined): string | null => (time && 'dateTime' in time ? time.dateTime.slice(0, 19) : null);

/** An instant in the display zone (RFC 3339 with the offset of that date), from a wall time in `from`'s own zone. */
function instantIn(time: EventTime | undefined, display: string): string | null {
  if (!time) return null;
  if ('date' in time) return dayjs.tz(`${time.date}T00:00:00`, display).format();
  const wall = wallOf(time);
  if (!wall) return null;
  if (time.dateTime.endsWith('Z')) return dayjs.utc(time.dateTime).tz(display).format();
  return dayjs.tz(wall, zoneOr(time.tzid, display)).tz(display).format();
}

/**
 * Where a touched instance's `start` or `end` goes. A change to one occurrence (or to an event that does not repeat)
 * names the new time itself. A change to the series or to the occurrences from one on moves each of them by what the
 * series' own time moved, in wall-clock minutes; without the old value there is nothing to measure it by, and the
 * instance waits for the server's answer where it is.
 */
function movedTime(instance: Instance, field: 'start' | 'end', change: FieldChange, body: QueuedPatch, display: string): string | null {
  const to = change.to as EventTime | undefined;
  const from = change.from as EventTime | undefined;
  // A time removed or added: the instance keeps its own day and takes the new kind of time.
  if (to && from && ('date' in to) !== ('date' in from)) {
    const delta = daysBetween('date' in from ? from.date : from.dateTime.slice(0, 10), dayOf(instance[field]));
    return instantIn('date' in to ? { date: addDays(to.date, delta) } : { ...to, dateTime: `${addDays(to.dateTime.slice(0, 10), delta)}${to.dateTime.slice(10)}` }, display);
  }
  if (body.recurrenceId === undefined || body.scope === 'occurrence') return instantIn(to, display);
  const was = wallOf(from);
  const now = wallOf(to);
  if (!was || !now) return null;
  const minutes = dayjs.utc(now).diff(dayjs.utc(was), 'minute');
  return dayjs.tz(dayjs.utc(instance[field].slice(0, 19)).add(minutes, 'minute').format('YYYY-MM-DDTHH:mm:ss'), display).format();
}

export function applyPatch(answer: RangeAnswer, objectId: string, body: QueuedPatch): RangeAnswer {
  const timeMoves = TIME_FIELDS.some((field) => field in body.changes);
  const withObject = mapObject(answer, objectId, (object) => {
    const master: Record<string, unknown> = { ...object.master };
    // One occurrence's times are its override's, not the series' own: the series keeps its start and end.
    const own = body.scope === 'occurrence' && body.recurrenceId !== undefined;
    for (const [field, change] of Object.entries(body.changes)) if (!(own && (field === 'start' || field === 'end'))) master[field] = change.to;
    return { ...object, master: master as EventFields, pending: true };
  });
  return mapInstances(withObject, (instance) => {
    if (!touches(instance, objectId, body.scope, body.recurrenceId)) return instance;
    const next: Record<string, unknown> = { ...instance };
    for (const field of INSTANCE_FIELDS) if (field in body.changes) next[field] = body.changes[field]?.to;
    // Who it is for sets the colour and the lanes: the same rule as the server's, worked out by the one who made the change.
    if ('for' in body.changes && body.preview) {
      next.hue = body.preview.hue;
      next.lanes = body.preview.lanes;
    } else if (Array.isArray(body.changes.for?.to) && body.changes.for.to.length > 0) next.lanes = body.changes.for.to;
    for (const field of ['start', 'end'] as const) {
      const change = body.changes[field];
      const moved = change ? movedTime(instance, field, change, body, answer.tz) : null;
      if (moved) next[field] = moved;
    }
    // A DATE start makes the instance all-day, a date-time start timed.
    const start = body.changes.start?.to as EventTime | undefined;
    if (start) next.allDay = 'date' in start;
    if (timeMoves) next.pending = true;
    return next as unknown as Instance;
  });
}

export function applyDelete(answer: RangeAnswer, objectId: string, op: DeleteOp): RangeAnswer {
  const occurrence = op.scope === 'occurrence' && op.recurrenceId !== undefined;
  const instances = answer.instances.filter((instance) => !(instance.object === objectId && (!occurrence || instance.recurrenceId === op.recurrenceId)));
  const stillShown = instances.some((instance) => instance.object === objectId);
  return { ...answer, instances, objects: stillShown ? answer.objects : answer.objects.filter((object) => object.id !== objectId) };
}

/** A temporary instance of a queued create: it shows at once, and the server's answer replaces it. */
export function applyCreate(answer: RangeAnswer, tempId: string, collection: string, fields: EventFields, lanes: string[], hue: Instance['hue']): RangeAnswer {
  const start = instantIn(fields.start, answer.tz);
  if (!start) return answer;
  const day = start.slice(0, 10);
  if (day < answer.from || day >= answer.to) return answer;
  const allDay = fields.start !== undefined && 'date' in fields.start;
  // `dayjs(start)` alone would print the offset of the machine's zone, not the display zone's.
  const end = instantIn(fields.end, answer.tz) ?? dayjs(start).tz(answer.tz).add(1, allDay ? 'day' : 'hour').format();
  const instance: Instance = {
    key: `${tempId}/${start}`, object: tempId, collection, recurrenceId: null, override: false, start, end, allDay, summary: fields.summary ?? '',
    ...(fields.location ? { location: fields.location } : {}),
    for: fields.for ?? [], car: fields.car === true, ...(fields.travel ? { travel: fields.travel } : {}), lanes,
    status: 'confirmed', transp: allDay ? 'transparent' : 'opaque', level: 'everything', hue, readOnly: false, reminders: [], source: null, pending: true,
  };
  const object: CalObject = { id: tempId, collection, href: '', uid: '', etag: '', level: 'everything', readOnly: false, updated: '', master: fields, overrides: [], pending: true };
  return { ...answer, instances: [...answer.instances, instance].sort((a, b) => a.start.localeCompare(b.start) || Number(b.allDay) - Number(a.allDay)), objects: [...answer.objects, object] };
}

export function applyMeal(answer: RangeAnswer, meal: Meal): RangeAnswer {
  if (meal.date < answer.from || meal.date >= answer.to) return answer;
  return { ...answer, meals: [...answer.meals.filter((m) => m.id !== meal.id && m.date !== meal.date), meal] };
}

export function removeMeal(answer: RangeAnswer, id: string): RangeAnswer {
  return { ...answer, meals: answer.meals.filter((m) => m.id !== id) };
}

/** What a queued create keeps next to its request body, to draw the temporary instance. */
export interface CreateOp {
  request: CreateBody;
  collection: string;
  preview: EventFields;
  lanes: string[];
  hue: Instance['hue'];
}

/**
 * The queue without the deletes that were undone before they were sent, nor their Undo: a delete followed by a
 * restore of the same event shows nothing at all, so the event is back at once, offline too.
 */
export function withoutUndone<T extends Pick<QueuedOp, 'op' | 'target'>>(queue: readonly T[]): T[] {
  const dropped = new Set<number>();
  queue.forEach((op, i) => {
    if (op.op !== 'event.restore') return;
    for (let j = i - 1; j >= 0; j -= 1) {
      const before = queue[j];
      if (before && !dropped.has(j) && before.op === 'event.delete' && before.target === op.target) {
        dropped.add(j).add(i);
        return;
      }
    }
  });
  return queue.filter((_, i) => !dropped.has(i));
}

/** Applies one queued write to an answer; writes this module does not draw (contacts) leave it as it is. */
export function applyQueued(answer: RangeAnswer, queued: Pick<QueuedOp, 'op' | 'target' | 'body'>): RangeAnswer {
  const body = queued.body;
  switch (queued.op) {
    case 'event.patch':
      return applyPatch(answer, queued.target, body as QueuedPatch);

    case 'event.delete':
      return applyDelete(answer, queued.target, body as DeleteOp);
    case 'event.create': {
      const create = body as CreateOp;
      return applyCreate(answer, queued.target, create.collection, create.preview, create.lanes, create.hue);
    }
    case 'meal.upsert':
      return applyMeal(answer, body as Meal);
    case 'meal.delete':
      return removeMeal(answer, queued.target);
    default:
      return answer;
  }
}
