/**
 * @file useSlideSwipe.ts
 * @description The sideways swipe of the calendar's sliding days, for the phone's three days and the tablet's week. The finger moves the days with a CSS variable on the wrapper (styles/slide-days.css): no render while it moves. The first few pixels decide the axis: sideways is a swipe, up and down is the page's scroll, and a finger that waited long enough to lift an event (useTouchLift) is not a swipe. On release the days land on the nearest step, a fling carrying on by momentum (slideSnap), eased at about the finger's speed; only then is the new anchor asked for (`onMove`), and when it comes the days re-lay around it and the slide starts from rest, before the next paint. The click that ends a swipe is not a press on the event or day under it.
 * Used by: PhoneThreeDay, WeekSlide.
 */
import { useLayoutEffect, useRef, type MouseEvent as ReactMouseEvent, type PointerEvent as ReactPointerEvent, type RefObject } from 'react';
import { followSpeed, landing, releaseSpeed, settleMs } from './slideSnap';
import { LIFT_AFTER_MS } from './useTouchLift';

/** A move this far (px) decides the axis. */
const AXIS_PX = 8;

interface Options {
  /** Days one step moves: 1 for the phone's days, 7 for a week. */
  step: number;
  /** The most steps one swipe moves; the days waiting on each side are `most * step`. */
  most: number;
  /** Only a finger swipes (the tablet's week: a mouse keeps its drag to make a slot). */
  touchOnly?: boolean;
  /** No swipe at all (the Day view shares the tablet's wrapper). */
  off?: boolean;
  /** The first day shown: when it changes the days were laid out around it and the slide starts from rest. */
  anchor: string;
  /** The swipe landed `by` steps on (negative: back). */
  onMove: (by: number) => void;
  /** A swipe began (true) or ended where it started (false); the new anchor ends it too. */
  onSliding?: (on: boolean) => void;
}

interface Gesture {
  id: number;
  x: number;
  y: number;
  t: number;
  axis: 'x' | 'y' | null;
  lastX: number;
  lastT: number;
  speed: number;
}

export interface SlideSwipe {
  ref: RefObject<HTMLDivElement | null>;
  handlers: {
    onPointerDown: (event: ReactPointerEvent<HTMLDivElement>) => void;
    onPointerMove: (event: ReactPointerEvent<HTMLDivElement>) => void;
    onPointerUp: (event: ReactPointerEvent<HTMLDivElement>) => void;
    onPointerCancel: (event: ReactPointerEvent<HTMLDivElement>) => void;
    onClickCapture: (event: ReactMouseEvent<HTMLDivElement>) => void;
  };
}

/** Measures a day column (the second cell of the day names' row; the first is the gutter) into `column` and the wrapper's `--slide-col`. */
function measure(node: HTMLElement | null, column: { current: number }): void {
  const cell = node?.querySelector<HTMLElement>('[data-days-row] > :nth-child(2)');
  const width = cell ? cell.getBoundingClientRect().width : 0;
  if (!node || width <= 0) return;
  column.current = width;
  node.style.setProperty('--slide-col', `${width}px`);
}

export function useSlideSwipe({ step, most, touchOnly = false, off = false, anchor, onMove, onSliding }: Options): SlideSwipe {
  const ref = useRef<HTMLDivElement>(null);
  const gesture = useRef<Gesture | null>(null);
  const swiped = useRef(false);
  const settling = useRef<ReturnType<typeof setTimeout> | null>(null);
  const column = useRef(0);
  const latest = useRef({ onMove, onSliding });
  useLayoutEffect(() => {
    latest.current = { onMove, onSliding };
  });

  useLayoutEffect(() => {
    const node = ref.current;
    if (!node) return;
    measure(node, column);
    if (typeof ResizeObserver === 'undefined') return;
    const observer = new ResizeObserver(() => measure(node, column));
    observer.observe(node);
    return () => observer.disconnect();
  }, []);

  // The days were laid out around the new anchor: the slide starts from rest again, in the same frame, with no easing.
  useLayoutEffect(() => {
    const node = ref.current;
    if (!node) return;
    delete node.dataset.settling;
    node.style.setProperty('--slide-x', '0px');
    latest.current.onSliding?.(false);
  }, [anchor]);
  useLayoutEffect(
    () => () => {
      if (settling.current !== null) clearTimeout(settling.current);
    },
    [],
  );

  const slideTo = (px: number) => ref.current?.style.setProperty('--slide-x', `${px}px`);
  const reach = () => most * step * column.current;

  const down = (event: ReactPointerEvent<HTMLDivElement>) => {
    if (off || settling.current !== null || (event.pointerType === 'mouse' && event.button !== 0) || (touchOnly && event.pointerType !== 'touch')) return;
    gesture.current = { id: event.pointerId, x: event.clientX, y: event.clientY, t: event.timeStamp, axis: null, lastX: event.clientX, lastT: event.timeStamp, speed: 0 };
    swiped.current = false;
  };
  const move = (event: ReactPointerEvent<HTMLDivElement>) => {
    const g = gesture.current;
    if (!g || g.id !== event.pointerId) return;
    const dx = event.clientX - g.x;
    const dy = event.clientY - g.y;
    if (g.axis === null) {
      if (Math.abs(dx) < AXIS_PX && Math.abs(dy) < AXIS_PX) return;
      // A finger that held still long enough to lift an event carries the event, not the days.
      g.axis = event.timeStamp - g.t >= LIFT_AFTER_MS || Math.abs(dy) >= Math.abs(dx) ? 'y' : 'x';
      if (g.axis === 'x') {
        swiped.current = true;
        measure(ref.current, column);
        latest.current.onSliding?.(true);
      }
    }
    if (g.axis !== 'x') return;
    g.speed = followSpeed(g.speed, event.clientX - g.lastX, event.timeStamp - g.lastT);
    g.lastX = event.clientX;
    g.lastT = event.timeStamp;
    slideTo(Math.max(-reach(), Math.min(reach(), dx)));
  };
  const up = (event: ReactPointerEvent<HTMLDivElement>, cancelled = false) => {
    const g = gesture.current;
    if (!g || g.id !== event.pointerId) return;
    gesture.current = null;
    if (g.axis !== 'x') return;
    const node = ref.current;
    const stepPx = column.current * step;
    if (!node || stepPx <= 0) return;
    const dx = Math.max(-reach(), Math.min(reach(), event.clientX - g.x));
    const speed = releaseSpeed(g.speed, event.timeStamp - g.lastT);
    const by = landing(event.clientX - g.x, stepPx, speed, most, cancelled);
    const to = -by * stepPx;
    const reduced = typeof window.matchMedia === 'function' && window.matchMedia('(prefers-reduced-motion: reduce)').matches;
    const ms = reduced ? 0 : settleMs(to - dx, by === 0 ? 0 : speed);
    node.style.setProperty('--slide-ms', `${ms}ms`);
    node.dataset.settling = '';
    slideTo(to);
    settling.current = setTimeout(() => {
      settling.current = null;
      if (by !== 0) {
        latest.current.onMove(by);
        return;
      }
      delete node.dataset.settling;
      latest.current.onSliding?.(false);
    }, ms);
  };

  return {
    ref,
    handlers: {
      onPointerDown: down,
      onPointerMove: move,
      onPointerUp: (event) => up(event),
      onPointerCancel: (event) => up(event, true),
      onClickCapture: (event) => {
        // The lift of a swipe is not a press on the event or day under it.
        if (!swiped.current) return;
        swiped.current = false;
        event.stopPropagation();
        event.preventDefault();
      },
    },
  };
}
