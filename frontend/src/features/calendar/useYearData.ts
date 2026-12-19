/**
 * @file useYearData.ts
 * @description The Year view's data: the seven windows of a year are asked for through the same window loader as every other view (so each is cached on the device and a 304 costs nothing), together, and the answer is reduced to what the year shows: events per day (the People toggles apply), public holidays and birthdays by day. A window that fails leaves its months quiet instead of failing the year; the year does not follow realtime changes while it is open, it is asked again when it is opened or the toggles change.
 * Used by: the Year view (desktop and phone).
 */
import { useEffect, useMemo, useState } from 'react';
import type { Birthday, CalCollection, Holiday, RangeAnswer } from '@/api/davTypes';
import type { Toggles } from '@/lib/calendarFilter';
import { dayCounts, yearWindows } from '@/lib/yearView';
import { loadWindow } from '@/sync/dav/windows';

export interface YearData {
  counts: ReadonlyMap<string, number>;
  holidays: ReadonlyMap<string, readonly Holiday[]>;
  birthdays: ReadonlyMap<string, readonly Birthday[]>;
  loading: boolean;
}

const EMPTY: readonly RangeAnswer[] = [];

export function useYearData(year: number, tz: string, collections: readonly CalCollection[], toggles: Toggles): YearData {
  const [answers, setAnswers] = useState<{ year: number; list: readonly RangeAnswer[] } | null>(null);
  useEffect(() => {
    let live = true;
    void Promise.allSettled(yearWindows(year, tz).map((spec) => loadWindow(spec))).then((results) => {
      if (!live) return;
      const list = results.flatMap((r) => (r.status === 'fulfilled' ? [r.value.answer] : []));
      setAnswers({ year, list });
    });
    return () => {
      live = false;
    };
  }, [year, tz]);

  return useMemo(() => {
    const list = answers && answers.year === year ? answers.list : EMPTY;
    const counts = dayCounts(list.flatMap((a) => a.instances), collections, toggles);
    const holidays = new Map<string, Holiday[]>();
    const birthdays = new Map<string, Birthday[]>();
    for (const answer of list) {
      if (toggles.holidays !== false) for (const h of answer.holidays ?? []) holidays.set(h.date, [...(holidays.get(h.date) ?? []), h]);
      for (const b of answer.birthdays ?? []) birthdays.set(b.date, [...(birthdays.get(b.date) ?? []), b]);
    }
    return { counts, holidays, birthdays, loading: answers === null || answers.year !== year };
  }, [answers, year, collections, toggles]);
}
