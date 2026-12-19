/**
 * @file recentlyDeleted.ts
 * @description The words of a row of Recently deleted, as pure functions: when the event was ("Wed 11 Nov, 16:45", "Sat 14 Nov, all day", "from Wed 11 Nov, 16:45, repeating"), and who deleted it and when ("Deleted by you today 09:12", "Deleted by Mila on a phone yesterday 18:02", "Deleted 3 Nov 10:00" when the person is not known). Times with a zone show in their own wall clock, as the event panel does; a UTC time and the moment of the delete show in the household's zone.
 * Used by: the Recently deleted page (features/calendar/RecentlyDeleted.tsx).
 */
import dayjs from 'dayjs';
import timezone from 'dayjs/plugin/timezone';
import utc from 'dayjs/plugin/utc';
import type { EventTime } from '@/api/davTypes';
import type { DeletedEvent } from '@/api/deletedApi';
import { addDays, dayLabel } from './calendarDates';

dayjs.extend(utc);
dayjs.extend(timezone);

/** The day and wall time of a start: its own clock for a time with a zone or none, the household's for UTC. */
function wallOf(time: EventTime, tz: string): { date: string; clock: string | null } {
  if ('date' in time) return { date: time.date, clock: null };
  const wall = time.dateTime.endsWith('Z') ? dayjs.utc(time.dateTime).tz(tz).format('YYYY-MM-DDTHH:mm') : time.dateTime.slice(0, 16);
  return { date: wall.slice(0, 10), clock: wall.slice(11, 16) };
}

/** When the event was: its (first) day and time, "all day", and whether it repeats. */
export function deletedWhen(event: Pick<DeletedEvent, 'start' | 'allDay' | 'repeats'>, tz: string): string {
  if (!event.start) return event.repeats ? 'Repeating' : '';
  const { date, clock } = wallOf(event.start, tz);
  const at = `${dayLabel(date)}, ${clock && !event.allDay ? clock : 'all day'}`;
  return event.repeats ? `from ${at}, repeating` : at;
}

/** A moment in words next to today: "today 09:12", "yesterday 18:02", "Tue 3 Nov 10:00". */
function momentWords(instant: string, today: string, tz: string): string {
  const at = dayjs(instant).tz(tz);
  const date = at.format('YYYY-MM-DD');
  const clock = at.format('HH:mm');
  if (date === today) return `today ${clock}`;
  if (date === addDays(today, -1)) return `yesterday ${clock}`;
  return `${dayLabel(date)} ${clock}`;
}

/** Who deleted it, from where, and when. `names` maps a person's id to their name; `me` is the viewer's id. */
export function deletedLine(event: Pick<DeletedEvent, 'deletedBy' | 'via' | 'deletedAt'>, names: ReadonlyMap<string, string>, me: string | undefined, today: string, tz: string): string {
  const who = event.deletedBy === '' ? '' : event.deletedBy === me ? 'you' : (names.get(event.deletedBy) ?? '');
  const by = who ? ` by ${who}` : '';
  const where = event.via === 'phone' ? ' on a phone' : '';
  return `Deleted${by}${where} ${momentWords(event.deletedAt, today, tz)}`;
}
