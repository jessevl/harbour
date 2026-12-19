/**
 * @file reminders.ts
 * @description The ready times of "Remind me if no reply": 1 day, 3 days and 1 week, each at 07:30 so the thread is waiting when the day starts, with their words for a toast ("Monday 07:30"). A time picked by hand goes through pickedTime like Send later. For a mail that is scheduled the days count from when it goes.
 * Used by: the Remind menu on a sent thread, the Send button's menu.
 */
import dayjs from 'dayjs';
import { addDays } from './calendarDates';
import { laterWords } from './compose';

export interface RemindChoice {
  id: '1d' | '3d' | '1w';
  label: string;
  at: string;
  words: string;
}

const DAYS = [
  { id: '1d', label: '1 day', days: 1 },
  { id: '3d', label: '3 days', days: 3 },
  { id: '1w', label: '1 week', days: 7 },
] as const;

/** The three ready times, counted from `from` (an instant such as a scheduled send; now when omitted) in the zone's own clock. */
export function remindChoices(now: Date, tz: string, from?: string): RemindChoice[] {
  const start = from ? dayjs(from).tz(tz) : dayjs(now).tz(tz);
  const date = start.format('YYYY-MM-DD');
  const today = dayjs(now).tz(tz).format('YYYY-MM-DD');
  return DAYS.map(({ id, label, days }) => {
    const at = dayjs.tz(`${addDays(date, days)} 07:30`, tz).format();
    return { id, label, at, words: laterWords(at, today) };
  });
}
