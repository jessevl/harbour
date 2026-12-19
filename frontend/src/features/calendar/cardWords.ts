/**
 * @file cardWords.ts
 * @description The lines of the event card's summary, from the draft (so they follow an edit before the write comes back): the day and times on one line ("Wed 9 Dec · 16:00–17:00"), the same for an all-day or multi-day event, and the guests' answers as short labels.
 * Used by: CardBody.
 */
import { addDays, dayLabel } from '@/lib/calendarDates';
import { spanLabel } from '@/lib/daySpan';
import type { EditFields } from './eventEdit';

/** "Wed 9 Dec · 16:00–17:00"; "Wed 9 Dec 22:00 – Thu 10 Dec 01:00" over midnight; "Wed 9 – Fri 11 Dec · all day". */
export function whenLine(draft: Pick<EditFields, 'day' | 'endDay' | 'start' | 'end'>): string {
  if (draft.start === '') {
    // An all-day draft's end day is exclusive.
    const last = draft.endDay > draft.day ? addDays(draft.endDay, -1) : draft.day;
    return `${spanLabel({ day: draft.day, endDay: last })} · all day`;
  }
  if (draft.endDay > draft.day) return `${dayLabel(draft.day)} ${draft.start} – ${dayLabel(draft.endDay)} ${draft.end}`;
  return `${dayLabel(draft.day)} · ${draft.start}–${draft.end}`;
}
