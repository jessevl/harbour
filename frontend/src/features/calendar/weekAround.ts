/**
 * @file weekAround.ts
 * @description The weeks either side of the one on screen as one answer, for the tablet's week while it slides (WeekSlide): the session's answers of the previous week, this week and the next, joined so their instances, objects, dinners, birthdays and holidays are each there once (an event over a weekend is in both weeks). A week the session has not seen yet is left out: its days slide in empty and fill once it is shown.
 * Used by: WeekSlide.
 */
import type { RangeAnswer } from '@/api/davTypes';

function once<T>(lists: readonly (readonly T[])[], key: (item: T) => string): T[] {
  const seen = new Set<string>();
  const out: T[] = [];
  for (const list of lists) {
    for (const item of list) {
      const k = key(item);
      if (seen.has(k)) continue;
      seen.add(k);
      out.push(item);
    }
  }
  return out;
}

/** This week's answer with the weeks either side joined in; the window runs from the first day of `before` (or this week) to the end of `after`. */
export function joinWeeks(before: RangeAnswer | null, week: RangeAnswer, after: RangeAnswer | null): RangeAnswer {
  const all = [before, week, after].filter((answer): answer is RangeAnswer => answer !== null);
  return {
    ...week,
    from: before?.from ?? week.from,
    to: after?.to ?? week.to,
    objects: once(all.map((a) => a.objects), (o) => o.id),
    instances: once(all.map((a) => a.instances), (i) => i.key),
    meals: once(all.map((a) => a.meals), (m) => m.id),
    birthdays: once(all.map((a) => a.birthdays), (b) => `${b.card}:${b.date}`),
    holidays: once(all.map((a) => a.holidays ?? []), (h) => `${h.date}:${h.name}`),
  };
}
