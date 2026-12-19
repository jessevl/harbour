/**
 * @file useReminders.ts
 * @description Reminders shown while the calendar is open: the instances carry the absolute times of their alarms at Everything level, and the page shows a quiet toast when one comes due within the next day. The toasts come from the household's coming days, whatever window is on screen and whatever the People toggles show: the weeks that hold today and the next two days (so a "day before" alarm of the day after tomorrow is there) are loaded through the window cache, usually the week on screen already, and followed as it changes; they move on when the day turns. The words say when the event is: "Football at 16:45", "Football tomorrow at 16:45", an all-day one "Bins out today" or "Camp tomorrow", never "at 00:00". A reminder shows once; closing the calendar closes the timers. Phones and DAV clients keep their own alarms; this is the web app's.
 * Used by: the calendar page and the phone's Calendar tab.
 */
import { useEffect, useState } from 'react';
import dayjs from 'dayjs';
import timezone from 'dayjs/plugin/timezone';
import utc from 'dayjs/plugin/utc';
import { toastInfo } from '@frameer/components';
import type { Instance, RangeAnswer } from '@/api/davTypes';
import { addDays, clock, dayLabel, dayOf } from '@/lib/calendarDates';
import type { FirstDay } from '@/lib/firstDay';
import { windowFor } from '@/stores/calendarStore';
import { useFirstDay } from '@/stores/householdStore';
import { syncEvents } from '@/sync/engine/events';
import { loadWindow, readWindow, watchWindow, windowKey, type WindowSpec } from '@/sync/dav/windows';

dayjs.extend(utc);
dayjs.extend(timezone);

const DAY_MS = 24 * 60 * 60 * 1000;
/** Days from today whose events can have an alarm in the next day: today, tomorrow, and the day after (its "day before" alarm). */
const AHEAD = 3;
const fired = new Set<string>();

/** The week windows that hold today and the next days: one, or two when the days cross the first day of a week (`first`, the household's). */
export function reminderWindows(today: string, tz: string, first: FirstDay): WindowSpec[] {
  const specs = new Map<string, WindowSpec>();
  for (let i = 0; i < AHEAD; i++) {
    const spec = windowFor('week', addDays(today, i), tz, first);
    specs.set(windowKey(spec), spec);
  }
  return [...specs.values()];
}

/** What a reminder says, counted from the day it fires on the household's clock. */
export function reminderText(instance: Pick<Instance, 'summary' | 'start' | 'allDay'>, at: string, tz: string): string {
  const firesOn = dayjs(at).tz(tz).format('YYYY-MM-DD');
  const day = dayOf(instance.start);
  const when = day === firesOn ? 'today' : day === addDays(firesOn, 1) ? 'tomorrow' : `on ${dayLabel(day)}`;
  if (instance.allDay) return `${instance.summary} ${when}`;
  return when === 'today' ? `${instance.summary} at ${clock(instance.start)}` : `${instance.summary} ${when} at ${clock(instance.start)}`;
}

/** The reminders of these instances that are still to come within a day, as `{ at (ms), key, text }`. */
export function dueReminders(instances: readonly Instance[], now: number, tz: string): Array<{ at: number; key: string; text: string }> {
  const due: Array<{ at: number; key: string; text: string }> = [];
  for (const instance of instances) {
    if (instance.status === 'cancelled') continue;
    for (const time of instance.reminders) {
      const at = Date.parse(time);
      if (Number.isNaN(at) || at < now || at - now > DAY_MS) continue;
      due.push({ at, key: `${instance.key}@${time}`, text: reminderText(instance, time, tz) });
    }
  }
  return due;
}

/** Every instance of the answers, once each (a window that overlaps another lists some twice). */
function instancesOf(answers: ReadonlyArray<RangeAnswer | undefined>): Instance[] {
  const byKey = new Map<string, Instance>();
  for (const answer of answers) for (const instance of answer?.instances ?? []) byKey.set(instance.key, instance);
  return [...byKey.values()];
}

/** Toasts the reminders of the household's coming days while mounted; `today` is the store's ticking date. */
export function useReminders(tz: string, today: string): void {
  // The household's first day, so these are the windows the week on screen already holds.
  const first = useFirstDay();
  const [instances, setInstances] = useState<readonly Instance[]>([]);

  useEffect(() => {
    if (today === '') return undefined;
    const specs = reminderWindows(today, tz, first);
    const closes = specs.map((spec) => watchWindow(spec));
    let live = true;
    const show = (answers: ReadonlyArray<RangeAnswer | undefined>) => {
      if (live) setInstances(instancesOf(answers));
    };
    // What the device holds stands in when the server cannot be asked (offline); a window it lacks has no reminders.
    const read = (spec: WindowSpec) => readWindow(spec).catch(() => undefined);
    void Promise.all(specs.map((spec) => loadWindow(spec).then((loaded) => loaded.answer, () => read(spec)))).then(show);
    const stop = syncEvents.subscribe((event) => {
      if (event.type === 'windows-changed') void Promise.all(specs.map(read)).then(show);
    });
    return () => {
      live = false;
      stop();
      for (const close of closes) close();
    };
  }, [tz, today, first]);

  useEffect(() => {
    const timers = dueReminders(instances, Date.now(), tz)
      .filter((reminder) => !fired.has(reminder.key))
      .map((reminder) =>
        setTimeout(() => {
          fired.add(reminder.key);
          toastInfo(reminder.text);
        }, reminder.at - Date.now()),
      );
    return () => timers.forEach(clearTimeout);
  }, [instances, tz]);
}
