/**
 * @file useToday.ts
 * @description Today's date in the household's zone (`YYYY-MM-DD`), which the mail lists group by and say times against. One value is held per zone and per minute for the whole app: a hundred rows asking for it read the same string, and one timer (running only while something listens) tells them all when the minute turns, so a screen left open across midnight moves on within a minute.
 * Used by: the thread list, the reader, the conversation and the date and time pickers of Care, settings and mail.
 */
import { useSyncExternalStore } from 'react';
import { nowIn } from '@/lib/calendarDates';
import { useHouseholdStore } from '@/stores/householdStore';

const MINUTE = 60_000;
const listeners = new Set<() => void>();
const held = new Map<string, string>();
let heldMinute = -1;
let timer: ReturnType<typeof setTimeout> | null = null;

/** The date in `tz`, computed once a minute for everyone. */
function read(tz: string): string {
  const minute = Math.floor(Date.now() / MINUTE);
  if (minute !== heldMinute) {
    held.clear();
    heldMinute = minute;
  }
  let date = held.get(tz);
  if (date === undefined) {
    date = nowIn(tz).date;
    held.set(tz, date);
  }
  return date;
}

function arm(): void {
  timer = setTimeout(() => {
    timer = null;
    if (listeners.size === 0) return;
    for (const notify of [...listeners]) notify();
    arm();
  }, MINUTE - (Date.now() % MINUTE) + 50);
}

function subscribe(notify: () => void): () => void {
  listeners.add(notify);
  if (timer === null) arm();
  return () => {
    listeners.delete(notify);
    if (listeners.size === 0 && timer !== null) {
      clearTimeout(timer);
      timer = null;
    }
  };
}

export function useToday(): string {
  const tz = useHouseholdStore((s) => s.household?.timeZone ?? 'Europe/Amsterdam');
  return useSyncExternalStore(subscribe, () => read(tz), () => read(tz));
}
