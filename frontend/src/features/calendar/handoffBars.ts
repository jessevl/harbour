/**
 * @file handoffBars.ts
 * @description Where a care handoff's bar sits in a day column and what it leaves the event blocks it lies over: the words of an event whose top a bar covers start below it and stop where the next bar starts. Pure, so the bar, the grid and the tests agree.
 * Used by: HandoffMarker and the time grid.
 */
import type { Marker } from '@/lib/handoffGroups';
import { hourPx } from './layout';

/** Where a bar sits in its column, in px from midnight: at its time, as tall as it lasts and at least one line. */
export function barBox(marker: Marker): { top: number; height: number } {
  return { top: (marker.from / 60) * hourPx() + 1, height: Math.max(((marker.to - marker.from) / 60) * hourPx() - 2, 18) };
}

/** The stretch of an event block (`top` and `height` px from midnight) its words have beside the bars over it: `under`, the px a bar covers at its top (the words start below it), and `room`, the px from there to the next bar that starts inside the block (or its end). */
export function freeStretch(markers: readonly Marker[], top: number, height: number): { under: number; room: number } {
  const bars = markers.map(barBox);
  const under = bars.reduce((most, bar) => (bar.top <= top + 8 && bar.top + bar.height > top ? Math.max(most, bar.top + bar.height - top) : most), 0);
  const next = bars.reduce((first, bar) => (bar.top > top + under && bar.top < first ? bar.top : first), top + height);
  return { under, room: Math.max(0, next - top - under) };
}
