/**
 * @file snooze.ts
 * @description The pure steps of Snooze: the ready choices of the Snooze menu in the household's zone (Later today 18:00, or Tonight 20:00 once it is past 16:00; Tomorrow 07:30; Saturday 09:00; Monday 07:30), and the words a row shows for the time it waits ("Until Mon 07:30"). The weekend choices are left out when they would repeat another one: Saturday on a weekend, Monday on a Sunday. A picked time is checked by `pickedTime` of compose.ts, which holds the same one-minute and one-year bounds.
 * Used by: SnoozeMenu, threadMenu and ThreadRow.
 */
import dayjs from 'dayjs';
import { addDays, dayLabel, weekdayShort } from './calendarDates';

export interface SnoozeChoice {
  id: 'later' | 'tonight' | 'tomorrow' | 'saturday' | 'monday';
  label: string;
  /** The instant, with the zone's offset: `2026-11-09T07:30:00+01:00`. */
  at: string;
}

/** Later today is for the morning and the early afternoon; from 16:00 the evening is the nearest ready time. */
const EVENING_FROM = 16 * 60;
const TONIGHT = 20 * 60;

export function snoozeChoices(now: Date, tz: string): SnoozeChoice[] {
  const local = dayjs(now).tz(tz);
  const date = local.format('YYYY-MM-DD');
  const minutes = local.hour() * 60 + local.minute();
  const weekday = dayjs.tz(`${date} 12:00`, tz).day();
  const at = (day: string, time: string) => dayjs.tz(`${day} ${time}`, tz).format();
  const tomorrow = addDays(date, 1);
  const choices: SnoozeChoice[] = [];
  if (minutes < EVENING_FROM) choices.push({ id: 'later', label: 'Later today 18:00', at: at(date, '18:00') });
  else if (minutes < TONIGHT - 1) choices.push({ id: 'tonight', label: 'Tonight 20:00', at: at(date, '20:00') });
  choices.push({ id: 'tomorrow', label: 'Tomorrow 07:30', at: at(tomorrow, '07:30') });
  if (weekday !== 6 && weekday !== 0) choices.push({ id: 'saturday', label: 'Saturday 09:00', at: at(addDays(date, 6 - weekday), '09:00') });
  const monday = addDays(date, ((8 - weekday) % 7) || 7);
  if (monday !== tomorrow) choices.push({ id: 'monday', label: 'Monday 07:30', at: at(monday, '07:30') });
  return choices;
}

/** "Until 18:00" today, "Until Mon 07:30" within the week, otherwise "Until Tue 17 Nov 07:30"; empty for a thread that is not waiting. */
export function snoozeUntilLabel(until: string, today: string): string {
  if (!until) return '';
  const date = until.slice(0, 10);
  const time = until.slice(11, 16);
  if (date === today) return `Until ${time}`;
  const ahead = (dayjs.utc(date).valueOf() - dayjs.utc(today).valueOf()) / 86_400_000;
  if (ahead > 0 && ahead < 7) return `Until ${weekdayShort(date)} ${time}`;
  return `Until ${dayLabel(date)} ${time}`;
}
