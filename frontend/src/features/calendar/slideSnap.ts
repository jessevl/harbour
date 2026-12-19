/**
 * @file slideSnap.ts
 * @description Where a swipe of the calendar's sliding days lands, as pure functions: the days follow the finger and settle on the nearest step (a day on the phone's three days, a week on the tablet's week), a quick short flick still moves one step, and a fling carries on by momentum: the finger's speed at the lift is projected as if the days slid on and slowed down evenly (`DECEL`, so a quick short flick still moves about one step and a hard fling several), and the landing is the step nearest that projection, at most the steps waiting on each side. `followSpeed` is the finger's smoothed speed, so the last jitter before the lift does not decide a flick, and `releaseSpeed` drops it when the finger rested before it lifted (a slow drag lands where it is). `settleMs` is how long the days take to land: about as fast as the finger was going, so a fling does not stop dead or jump.
 * Used by: useSlideSwipe (PhoneThreeDay, WeekSlide).
 */

/** A release faster than this (px per ms) after at least FLICK_PX is a flick: one step, even short of half a step. */
export const FLICK_SPEED = 0.45;
export const FLICK_PX = 24;
/** How fast a fling slows down (px per ms²): from 1 px/ms it carries on about 150 px, from 2 px/ms about 600 px. */
export const DECEL = 0.0033;
/** A finger that rested this long (ms) before it lifted has no speed left. */
export const REST_MS = 90;
/** The shortest and longest landing (ms). */
export const SETTLE_MIN_MS = 240;
export const SETTLE_MAX_MS = 650;

/** The finger's speed (px per ms), smoothed: mostly the latest move, partly what came before. */
export function followSpeed(before: number, dx: number, dt: number): number {
  return dt > 0 ? 0.6 * (dx / dt) + 0.4 * before : before;
}

/** The speed the lift has: none once the finger rested `idleMs` since its last move. */
export function releaseSpeed(speed: number, idleMs: number): number {
  return idleMs > REST_MS ? 0 : speed;
}

/** How far (px) a fling at `speed` carries on past the lift. */
export function flingPx(speed: number): number {
  return (Math.sign(speed) * speed * speed) / (2 * DECEL);
}

/** How many steps the swipe moves (positive: forward, the finger went left), given how far it went (`dx`, px), a step's width, the finger's speed at the lift and the most it may move. A cancelled swipe goes back; a short move (under FLICK_PX) has no momentum, so a tap's jitter never pages. */
export function landing(dx: number, step: number, speed: number, most: number, cancelled = false): number {
  if (cancelled || step <= 0) return 0;
  const projected = Math.abs(dx) > FLICK_PX ? dx + flingPx(speed) : dx;
  let by = Math.round(-projected / step);
  if (by === 0 && Math.abs(dx) > FLICK_PX && Math.abs(speed) > FLICK_SPEED) by = dx < 0 ? 1 : -1;
  // -0 would read as no move but print as one.
  return Math.max(-most, Math.min(most, by)) || 0;
}

/** How long (ms) the days take to cover `distance` px to their landing: the landing curve starts at about four times its average speed, so this starts it at the finger's speed, within SETTLE_MIN_MS and SETTLE_MAX_MS. */
export function settleMs(distance: number, speed: number): number {
  const fast = Math.abs(speed);
  if (fast < 0.05) return SETTLE_MIN_MS;
  return Math.round(Math.max(SETTLE_MIN_MS, Math.min(SETTLE_MAX_MS, (4 * Math.abs(distance)) / fast)));
}
