/**
 * @file WeekSlide.tsx
 * @description The week on a touch screen (a tablet) is swiped sideways to the previous or next week, with the phone's three days' gesture (useSlideSwipe): the grid follows the finger and lands on the neighbouring week (or back), a quick flick is enough. At rest it is the plain week; the moment a finger moves sideways the weeks either side are laid out beside it (the session's answers of those weeks, prefetched by the store, joined by joinWeeks), so real days come in under the finger, and once the new week is shown it is the plain week again. Up and down still scroll the hours, a tap still opens an event and a long press still lifts it; a mouse never swipes (it drags out a slot, as before).
 * The Day view on a tablet swipes the same way, a day at a time: `span` is 1 and the days either side slide in.
 * Used by: CalendarPage (the Week and Day views).
 */
import { useMemo, useState, type CSSProperties } from 'react';
import { addDays, daysFrom } from '@/lib/calendarDates';
import { useAuthStore } from '@/stores/authStore';
import { answerFor, useCalendarStore, windowFor } from '@/stores/calendarStore';
import { useHouseholdStore } from '@/stores/householdStore';
import { TimeGrid, type TimeGridProps } from './TimeGrid';
import { deriveCalendarData } from './useCalendarData';
import { useSlideSwipe } from './useSlideSwipe';
import { joinWeeks } from './weekAround';

const WEEK = 7;
const NO_PEOPLE: never[] = [];

interface Props extends Omit<TimeGridProps, 'slide'> {
  /** The swipe landed a page on (1) or back (-1); without it the grid does not swipe. */
  onWeek?: (by: number) => void;
  /** Days in one page: 7 for the week (the default), 1 for the day. */
  span?: 1 | 7;
}

export function WeekSlide({ onWeek, span = WEEK, ...grid }: Props) {
  const [sliding, setSliding] = useState(false);
  const first = grid.days[0] ?? '';
  const { ref, handlers } = useSlideSwipe({ step: span, most: 1, touchOnly: true, off: !onWeek, anchor: first, onMove: (by) => onWeek?.(by), onSliding: setSliding });
  const around = useWeekAround(sliding, first, span);
  const shown = around ? { ...grid, ...around, slide: { visible: span, offset: span } } : grid;
  return (
    <div
      ref={ref}
      {...handlers}
      data-testid="week-slide"
      data-slide={around ? '' : undefined}
      // While it slides the grid's side room is the wrapper's: the days that wait are clipped at the grid's edge, not the stage's.
      className={`touch-pan-y ${around ? 'mx-[22px]' : ''}`}
      style={{ ['--slide-offset' as string]: around ? span : 0 } as CSSProperties}
    >
      <TimeGrid {...shown} />
    </div>
  );
}

/** While the page slides: three pages (weeks, or days) of days and what is on them, from the session's answers; null at rest. */
function useWeekAround(sliding: boolean, first: string, span: number) {
  const answer = useCalendarStore((s) => s.answer);
  const collections = useCalendarStore((s) => s.collections);
  const toggles = useCalendarStore((s) => s.toggles);
  const tz = useCalendarStore((s) => s.tz);
  const firstDay = useCalendarStore((s) => s.firstDay);
  const people = useHouseholdStore((s) => s.household?.people) ?? NO_PEOPLE;
  const me = useAuthStore((s) => s.me?.id ?? null);
  return useMemo(() => {
    if (!sliding || !answer || first === '') return null;
    const near = (by: number) => answerFor(windowFor(span === 1 ? 'day' : 'week', addDays(first, by * span), tz, firstDay), null);
    const joined = joinWeeks(near(-1), answer, near(1));
    const data = deriveCalendarData(joined, collections, toggles, tz, people, me);
    return {
      days: daysFrom(addDays(first, -span), 3 * span),
      instances: data.instances,
      looks: data.looks,
      planning: data.planning,
      objects: joined.objects,
      meals: data.meals,
      birthdays: data.birthdays,
      holidays: data.holidays,
    };
  }, [sliding, answer, first, span, collections, toggles, tz, firstDay, people, me]);
}
