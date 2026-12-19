/**
 * @file useHourFit.ts
 * @description How tall an hour is in the day and week grid: the window's height, less what sits above the hours (day names, the all-day row, the Family band), divided over the working day, so 07:00 to 19:00 fits a 900 px laptop. The hook also opens the grid at 07:00 once it knows the hour height, and says whether the grid is scrolled down to that opening (the "1 earlier" hint shows only then).
 * Used by: the time grid.
 */
import { useEffect, useLayoutEffect, useRef, useState, type RefObject } from 'react';
import { DAY_HOURS, DAY_OPENS, fitHourPx, HOUR_PX, setHourPx } from './layout';

function scrollParent(node: HTMLElement): HTMLElement | null {
  for (let at = node.parentElement; at; at = at.parentElement) {
    const overflow = getComputedStyle(at).overflowY;
    if (overflow === 'auto' || overflow === 'scroll') return at;
  }
  return null;
}

/** An hour label sits 3 px under its line and is up to 17 px tall: it is cut when the grid's foot falls this far (more than 3 and less than 20 px) under a line. */
function labelCut(foot: number, hourPx: number): boolean {
  const under = foot % hourPx;
  return under > 3 && under < 20;
}

const WANTED_MARGIN = 12;

/** The margin under the sticky rows that the opening wants: as near 12 px as keeps the grid's foot between two hour labels (a margin that ignored the window's height left "20:00" sliced in half at the foot). `free` px are left for the hours, from the sticky rows down to the foot. Between 4 and 40 px; the working day always fits. */
export function openingMargin(free: number, hourPx: number): number {
  for (let step = 0; step <= 36; step += 1) {
    for (const margin of [WANTED_MARGIN + step, WANTED_MARGIN - step]) {
      if (margin < 4 || margin > 40) continue;
      if (free - margin >= DAY_HOURS * hourPx + 20 && !labelCut(free - margin, hourPx)) return margin;
    }
  }
  return WANTED_MARGIN;
}

/** How far the 07:00 line is below where the opening wants it: `openingMargin` under the sticky rows (day names and the all-day row). `foot` is the lowest edge the hours can be seen to (the scroller's bottom, or the Family band's top). */
function openingGap(hours: HTMLElement, hourPx: number, foot: number): number {
  const stuck = hours.previousElementSibling?.getBoundingClientRect().bottom ?? hours.getBoundingClientRect().top;
  const margin = openingMargin(foot - stuck, hourPx);
  return hours.getBoundingClientRect().top + (DAY_OPENS / 60) * hourPx - (stuck + margin);
}

/** The lowest edge the hours are seen to: the Family band's top when it is there, else the scroller's bottom. */
function footOf(scroller: HTMLElement, band: HTMLElement | null): number {
  const bottom = scroller.getBoundingClientRect().bottom;
  return band ? Math.min(bottom, band.getBoundingClientRect().top) : bottom;
}

export interface HourFit {
  hourPx: number;
  /** The grid is scrolled to (or below) its 07:00 opening. */
  atOpening: boolean;
  /** Scrolls the grid to a minute of the day. */
  scrollToMinute: (minutes: number) => void;
}

/** `hours` is the element that holds the hours. */
export function useHourFit(hours: RefObject<HTMLElement | null>, band: RefObject<HTMLElement | null>): HourFit {
  const [hourPx, setHour] = useState(HOUR_PX);
  const [atOpening, setAtOpening] = useState(true);
  setHourPx(hourPx);
  const shown = useRef(hourPx);
  useLayoutEffect(() => {
    shown.current = hourPx;
  }, [hourPx]);
  const touched = useRef(false);

  useLayoutEffect(() => {
    const node = hours.current;
    const scroller = node ? scrollParent(node) : null;
    if (!node || !scroller) return;
    const measure = () => {
      // What is above the hours when the grid is scrolled to the top.
      const above = node.getBoundingClientRect().top - scroller.getBoundingClientRect().top + scroller.scrollTop;
      const next = fitHourPx(scroller.clientHeight - above - (band.current?.offsetHeight ?? 0) - 34);
      setHour(next);
      // The rows above grew or shrank with the hour height unchanged (the all-day row finishing its layout): keep the 07:00 opening.
      if (next === shown.current && !touched.current) scroller.scrollTop += openingGap(node, next, footOf(scroller, band.current));
    };
    measure();
    if (typeof ResizeObserver === 'undefined') return;
    const observer = new ResizeObserver(measure);
    observer.observe(scroller);
    if (node.previousElementSibling) observer.observe(node.previousElementSibling);
    if (band.current) observer.observe(band.current);
    return () => observer.disconnect();
  }, [hours, band]);

  // Opens at 07:00 once the hour height is known, and keeps that opening while the hour height settles (the all-day row and the Family band
  // finish their layout after the first paint) until the person scrolls; then moving to another week keeps where they scrolled to.
  useLayoutEffect(() => {
    const node = hours.current;
    const scroller = node ? scrollParent(node) : null;
    if (!scroller) return;
    // The person's own input ends the opening (the browser's scroll anchoring also moves scrollTop while the grid settles, which is not theirs).
    const own = () => {
      touched.current = true;
    };
    const events = ['wheel', 'touchstart', 'pointerdown', 'keydown'] as const;
    for (const name of events) scroller.addEventListener(name, own, { passive: true });
    return () => {
      for (const name of events) scroller.removeEventListener(name, own);
    };
  }, [hours]);
  useLayoutEffect(() => {
    if (touched.current) return;
    const node = hours.current;
    const scroller = node ? scrollParent(node) : null;
    if (!node || !scroller) return;
    // Measured, not computed: the stage's own top padding and the sticky rows above decide where the 07:00 line sits.
    scroller.scrollTop += openingGap(node, hourPx, footOf(scroller, band.current));
  }, [hours, band, hourPx]);

  useEffect(() => {
    const node = hours.current;
    const scroller = node ? scrollParent(node) : null;
    if (!node || !scroller) return;
    const onScroll = () => setAtOpening(openingGap(node, hourPx, footOf(scroller, band.current)) <= 8);
    scroller.addEventListener('scroll', onScroll, { passive: true });
    return () => scroller.removeEventListener('scroll', onScroll);
  }, [hours, band, hourPx]);

  const scrollToMinute = (minutes: number) => {
    const node = hours.current;
    const scroller = node ? scrollParent(node) : null;
    scroller?.scrollTo({ top: Math.max(0, (minutes / 60) * hourPx - 30), behavior: 'smooth' });
  };
  return { hourPx, atOpening, scrollToMinute };
}
