/**
 * @file added.ts
 * @description The toast after an event is made from the calendar (the typed line, the full panel, the phone's sheet): "Added Dentist · Wed 2 Dec 15:30" with Undo, and Show when the event is on a day the view is not on. Undo removes the event that was just queued, so nothing is invited or sent by a mistake that was taken back at once.
 * Used by: the calendar page and the phone's Calendar tab.
 */
import dayjs from 'dayjs';
import timezone from 'dayjs/plugin/timezone';
import utc from 'dayjs/plugin/utc';
import { useToastStore } from '@frameer/components';
import type { EventFields } from '@/api/davTypes';
import { clock, dayLabel, zoneOr } from '@/lib/calendarDates';
import { zoneName } from './eventEdit';
import { queueDelete } from '@/sync/dav/operations';

dayjs.extend(utc);
dayjs.extend(timezone);

/** "Dentist · Wed 2 Dec 15:30": the title, the day and the time when it has one. An event in another zone says both clocks: "Standup · Fri 13 Nov 09:00 New York · 15:00 here". */
export function addedWords(event: EventFields, tz?: string): string {
  const start = event.start;
  if (!start) return event.summary ?? 'Event';
  const day = 'date' in start ? start.date : start.dateTime.slice(0, 10);
  let time = 'date' in start ? '' : ` ${clock(start.dateTime)}`;
  const zone = tz && !('date' in start) ? zoneOr(start.tzid, tz) : tz;
  if (tz && zone && !('date' in start) && zone !== tz) {
    const here = dayjs.tz(start.dateTime, zone).tz(tz);
    time = ` ${clock(start.dateTime)} ${zoneName(zone)} · ${here.format('HH:mm')} here`;
    return `${event.summary ?? 'Event'} · ${dayLabel(here.format('YYYY-MM-DD'))}${time}`;
  }
  return `${event.summary ?? 'Event'} · ${dayLabel(day)}${time}`;
}

/** The day the event lands on, on the household's clock (an event in another zone can land on a neighbouring day); empty when it has no start. */
export function addedDay(event: EventFields, tz: string): string {
  const start = event.start;
  if (!start) return '';
  if ('date' in start) return start.date;
  const zone = zoneOr(start.tzid, tz);
  return zone !== tz ? dayjs.tz(start.dateTime, zone).tz(tz).format('YYYY-MM-DD') : start.dateTime.slice(0, 10);
}

/** Says what was added, with Undo (and Show when `show` is given). */
export function announceAdded(event: EventFields, id: string | null, show?: () => void, tz?: string): void {
  const undo = id ? () => void queueDelete(id, { scope: 'series', silent: true, keep: false }) : undefined;
  useToastStore.getState().addToast({ type: 'success', message: `Added ${addedWords(event, tz)}`, ...(undo ? { onUndo: undo } : {}), ...(show ? { action: { label: 'Show', onClick: show } } : {}), duration: 8000 });
}
