/**
 * @file reminderEdit.ts
 * @description The pure half of the Reminders row: the choices a person picks from for an event with a time and for an all-day event, the words for any trigger (so a reminder another app set, such as "45 minutes before", reads right and stays in the list), which reminders the row may change (a relative one counted from the start; an absolute time or one counted from the end is shown and kept), and adding, changing and removing one in a list. A trigger is an iCalendar duration: "-PT15M" is 15 minutes before the start; for an all-day event the start is midnight, so "-PT15H" is 09:00 the day before and "PT9H" is 09:00 on the day.
 * Used by: ReminderField, the calendar row menu (defaults per calendar) and the new event panel.
 */
import type { Reminder } from '@/api/davTypes';

export interface ReminderChoice {
  value: string;
  label: string;
}

/** For an event with a time. */
export const TIMED_CHOICES: readonly ReminderChoice[] = [
  { value: 'PT0S', label: 'At the time' },
  { value: '-PT5M', label: '5 minutes before' },
  { value: '-PT10M', label: '10 minutes before' },
  { value: '-PT15M', label: '15 minutes before' },
  { value: '-PT30M', label: '30 minutes before' },
  { value: '-PT1H', label: '1 hour before' },
  { value: '-PT2H', label: '2 hours before' },
  { value: '-P1D', label: '1 day before' },
  { value: '-P2D', label: '2 days before' },
  { value: '-P1W', label: '1 week before' },
];

/** For an all-day event: a time of day on the day, or on the days before. */
export const DAY_CHOICES: readonly ReminderChoice[] = [
  { value: 'PT9H', label: 'On the day at 09:00' },
  { value: '-PT15H', label: 'The day before at 09:00' },
  { value: '-PT39H', label: '2 days before at 09:00' },
  { value: '-PT159H', label: '1 week before at 09:00' },
];

export function choicesFor(allDay: boolean): readonly ReminderChoice[] {
  return allDay ? DAY_CHOICES : TIMED_CHOICES;
}

const DURATION = /^([-+]?)P(?:(\d+)W)?(?:(\d+)D)?(?:T(?:(\d+)H)?(?:(\d+)M)?(?:(\d+)S)?)?$/;

const plural = (n: number, unit: string) => `${n} ${unit}${n === 1 ? '' : 's'}`;

/** A trigger in words: "15 minutes before", "At the time"; an absolute time or one that cannot be read is "At a set time". */
export function triggerWords(trigger: string, related: string | undefined, allDay: boolean): string {
  const known = choicesFor(allDay).find((choice) => choice.value === trigger);
  if (known && related !== 'end') return known.label;
  const match = DURATION.exec(trigger);
  if (!match) return 'At a set time';
  const [, sign, weeks, days, hours, minutes, seconds] = match;
  const parts: string[] = [];
  if (weeks && Number(weeks) > 0) parts.push(plural(Number(weeks), 'week'));
  if (days && Number(days) > 0) parts.push(plural(Number(days), 'day'));
  if (hours && Number(hours) > 0) parts.push(plural(Number(hours), 'hour'));
  if (minutes && Number(minutes) > 0) parts.push(plural(Number(minutes), 'minute'));
  if (seconds && Number(seconds) > 0) parts.push(plural(Number(seconds), 'second'));
  if (parts.length === 0) return related === 'end' ? 'At the end' : 'At the time';
  const anchor = related === 'end' ? ' the end' : allDay ? ' midnight' : '';
  return `${parts.join(' ')} ${sign === '-' ? 'before' : 'after'}${anchor}`;
}

/** The row changes only a relative reminder counted from the start; any other is shown in words and kept as it is. */
export function isEditable(reminder: Pick<Reminder, 'trigger' | 'related'>): boolean {
  return DURATION.test(reminder.trigger) && reminder.related !== 'end';
}

/** An id for a new reminder, so the draft and the server list it the same way and a second change is not a conflict. */
function freshId(): string {
  return `harbour-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 10)}`;
}

/** The list with one more reminder: the calendar's default when it is free (`prefer`), else the first choice not yet in it. */
export function withReminder(list: readonly Reminder[], allDay: boolean, prefer = ''): Reminder[] {
  const taken = new Set(list.map((r) => r.trigger));
  const choices = choicesFor(allDay);
  const trigger = (prefer && !taken.has(prefer) ? prefer : choices.find((c) => !taken.has(c.value))?.value) ?? choices[0]?.value ?? 'PT0S';
  return [...list, { id: freshId(), trigger, related: 'start' }];
}

/** The list with reminder `index` set to `trigger`. */
export function withTrigger(list: readonly Reminder[], index: number, trigger: string): Reminder[] {
  return list.map((reminder, i) => (i === index ? { ...reminder, trigger, related: 'start' } : reminder));
}

/** The list without reminder `index`. */
export function withoutReminder(list: readonly Reminder[], index: number): Reminder[] {
  return list.filter((_, i) => i !== index);
}

/** The default reminder of a calendar for events like this one, as words; "None" when it has none. */
export function defaultWords(collection: { alarmTimed?: string; alarmDay?: string } | undefined, allDay: boolean): string {
  const trigger = (allDay ? collection?.alarmDay : collection?.alarmTimed) ?? '';
  return trigger === '' ? 'None' : triggerWords(trigger, undefined, allDay);
}
