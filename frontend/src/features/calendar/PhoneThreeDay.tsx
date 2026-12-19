/**
 * @file PhoneThreeDay.tsx
 * @description The phone's three days: the time grid (TimeGrid, one grid for desktop and phone) with three day columns across the screen under their day names (today in coral), the all-day row and the now line, swiped sideways to move (useSlideSwipe). A week of days waits either side, so a swipe shows real days under the finger, and a fling carries on by momentum up to a week before it lands on a day (a slow drag lands on the nearest day, a quick short flick moves one); only then does the anchor change and the days re-lay around it, before the next paint. The window is a four-week block with two weeks either side (calendarStore), so the days a fling brings in are loaded. A press on a day's name opens that day's list.
 * Used by: PhoneCalendar.
 */
import { useMemo, useState, type CSSProperties } from 'react';
import type { ContextMenuItem } from '@frameer/components';
import type { CalObject, Instance } from '@/api/davTypes';
import { addDays, daysFrom } from '@/lib/calendarDates';
import { TimeGrid } from './TimeGrid';
import type { CalendarData } from './useCalendarData';
import { useSlideSwipe } from './useSlideSwipe';

/** Days across the screen, and days waiting on each side: the most one swipe (a hard fling) moves, a week. */
const VISIBLE = 3;
const BUFFER = 7;
const NO_OBJECTS: readonly CalObject[] = [];
const noop = () => undefined;

interface Props {
  data: CalendarData;
  /** The first of the three days. */
  anchor: string;
  objects?: readonly CalObject[];
  selectedKey: string | null;
  onOpen: (key: string) => void;
  menuFor?: (instance: Instance) => ContextMenuItem[];
  /** A press on a day's name: the day's list. */
  onDay: (day: string) => void;
  /** The swipe landed `by` days on (negative: back). */
  onMove: (by: number) => void;
}

export function PhoneThreeDay({ data: live, anchor, objects = NO_OBJECTS, selectedKey, onOpen, menuFor, onDay, onMove }: Props) {
  // While a new block's window loads, the days just left are still drawn (the blocks overlap, so they are right).
  const [kept, setKept] = useState(live);
  if (live.loaded && live !== kept) setKept(live);
  const data = live.loaded ? live : kept;
  const days = useMemo(() => daysFrom(addDays(anchor, -BUFFER), VISIBLE + 2 * BUFFER), [anchor]);
  const { ref, handlers } = useSlideSwipe({ step: 1, most: BUFFER, anchor, onMove });

  return (
    <div
      ref={ref}
      data-slide=""
      data-testid="three-day"
      {...handlers}
      className="touch-pan-y border-y border-[var(--line)] bg-[var(--paper)]"
      style={{ ['--slide-offset' as string]: BUFFER } as CSSProperties}
    >
      <TimeGrid
        days={days}
        instances={data.instances}
        looks={data.looks}
        planning={data.planning}
        objects={objects}
        collections={data.collections}
        tz={data.tz}
        meals={data.meals}
        birthdays={data.birthdays}
        holidays={data.holidays}
        people={data.people}
        today={data.today}
        selectedKey={selectedKey}
        canEditMeals={data.canEditMeals}
        slot={null}
        onSlot={noop}
        onOpen={onOpen}
        menuFor={menuFor}
        onEmpty={noop}
        onDayOpen={onDay}
        onMeal={noop}
        slide={{ visible: VISIBLE, offset: BUFFER, stickyTop: 'calc(var(--phone-bar) - var(--phone-top) + var(--phone-sticky, 0px))' }}
      />
    </div>
  );
}
