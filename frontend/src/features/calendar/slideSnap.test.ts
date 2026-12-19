/**
 * @file slideSnap.test.ts
 * @description Where a swipe of the sliding days lands: the nearest day, a quick short flick one day, a slow short drag back where it was, a fling carried on by momentum (a fast one further than a slower one), never more than the days waiting, nothing when cancelled; the finger's smoothed speed, which a rest before the lift drops; and how long the landing takes.
 */
import { describe, expect, it } from 'vitest';
import { DECEL, FLICK_PX, REST_MS, SETTLE_MAX_MS, SETTLE_MIN_MS, flingPx, followSpeed, landing, releaseSpeed, settleMs } from './slideSnap';

const COL = 110;

describe('landing', () => {
  it('lands on the nearest day either way', () => {
    expect(landing(-60, COL, 0, 3)).toBe(1);
    expect(landing(-50, COL, 0, 3)).toBe(0);
    expect(landing(-170, COL, 0, 3)).toBe(2);
    expect(landing(60, COL, 0, 3)).toBe(-1);
    expect(landing(230, COL, 0, 3)).toBe(-2);
  });
  it('moves one day on a quick short flick, and none on a slow one', () => {
    expect(landing(-(FLICK_PX + 6), COL, -0.8, 3)).toBe(1);
    expect(landing(FLICK_PX + 6, COL, 0.8, 3)).toBe(-1);
    expect(landing(-(FLICK_PX + 6), COL, -0.2, 3)).toBe(0);
    expect(landing(-(FLICK_PX - 4), COL, -2, 3)).toBe(0);
  });
  it('never moves more than the days waiting', () => {
    expect(landing(-900, COL, -3, 3)).toBe(3);
    expect(landing(900, COL, 3, 3)).toBe(-3);
  });
  it('goes back when cancelled or before the columns are measured', () => {
    expect(landing(-200, COL, -1, 3, true)).toBe(0);
    expect(landing(-200, 0, -1, 3)).toBe(0);
    expect(Object.is(landing(10, COL, 0, 3), 0)).toBe(true);
  });
});

describe('a fling', () => {
  it('carries on by momentum: as if the days slowed down evenly from the speed at the lift', () => {
    expect(flingPx(-1)).toBeCloseTo(-1 / (2 * DECEL));
    expect(flingPx(2)).toBeCloseTo(4 / (2 * DECEL));
    // 80 px at 1 px/ms: 80 + 152 = 232 px, a little over two columns: two days on.
    expect(landing(-80, COL, -1, 7)).toBe(2);
    // Faster goes further, up to the days waiting.
    expect(landing(-80, COL, -2, 7)).toBe(6);
    expect(landing(-80, COL, -4, 7)).toBe(7);
    expect(landing(80, COL, 2, 7)).toBe(-6);
  });
  it('lands on the nearest day of a slow drag, as before', () => {
    expect(landing(-170, COL, -0.05, 7)).toBe(2);
    expect(landing(-170, COL, releaseSpeed(-2, REST_MS + 10), 7)).toBe(2);
  });
  it('moves a week at most one week when the step is a week', () => {
    expect(landing(-120, 7 * COL, -3, 1)).toBe(1);
    expect(landing(-120, 7 * COL, -0.1, 1)).toBe(0);
    expect(landing(-400, 7 * COL, 0, 1)).toBe(1);
  });
});

describe('releaseSpeed', () => {
  it('keeps the speed of a finger that lifted while moving and drops it after a rest', () => {
    expect(releaseSpeed(1.5, 16)).toBe(1.5);
    expect(releaseSpeed(1.5, REST_MS + 1)).toBe(0);
  });
});

describe('settleMs', () => {
  it('starts the landing at the finger\'s speed, within bounds', () => {
    expect(settleMs(300, 2)).toBe(600);
    expect(settleMs(100, 2)).toBe(SETTLE_MIN_MS);
    expect(settleMs(2000, 1)).toBe(SETTLE_MAX_MS);
    expect(settleMs(300, 0)).toBe(SETTLE_MIN_MS);
  });
});

describe('followSpeed', () => {
  it('leans on the latest move and keeps some of what came before', () => {
    expect(followSpeed(0, 10, 10)).toBeCloseTo(0.6);
    expect(followSpeed(1, 0, 10)).toBeCloseTo(0.4);
    expect(followSpeed(0.5, 10, 0)).toBe(0.5);
  });
});
