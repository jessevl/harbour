/**
 * @file usePlanningDay.ts
 * @description The instances free and busy look at while an event is made or moved: every instance of the window the calendar shows, whatever its toggles, or, for a day outside it (the panel's day field moved the event to another week), that day's week loaded through the window cache. Only what the viewer may see comes back, so busy time stays busy (visibility).
 * Used by: the free-and-busy section of the event panels.
 */
import { useEffect, useState } from 'react';
import type { CalCollection, Instance } from '@/api/davTypes';
import { addDays, weekStart } from '@/lib/calendarDates';
import { useCalendarStore } from '@/stores/calendarStore';
import { loadWindow } from '@/sync/dav/windows';

const NONE: readonly Instance[] = [];

export function usePlanningDay(day: string): { instances: readonly Instance[]; collections: readonly CalCollection[] } {
  const answer = useCalendarStore((s) => s.answer);
  const collections = useCalendarStore((s) => s.collections);
  const tz = useCalendarStore((s) => s.tz);
  const first = useCalendarStore((s) => s.firstDay);
  const inWindow = answer !== null && day >= answer.from && day < answer.to;
  // The week as the calendar asks for it, so the window cache already holds it when the calendar has shown it.
  const week = day ? weekStart(day, first) : '';
  const [other, setOther] = useState<{ week: string; instances: readonly Instance[] } | null>(null);

  useEffect(() => {
    if (inWindow || week === '') return undefined;
    let live = true;
    loadWindow({ from: week, to: addDays(week, 7), tz }).then(
      (loaded) => live && setOther({ week, instances: loaded.answer.instances }),
      () => undefined,
    );
    return () => {
      live = false;
    };
  }, [inWindow, week, tz]);

  if (inWindow) return { instances: answer.instances, collections };
  return { instances: other?.week === week ? other.instances : NONE, collections };
}
