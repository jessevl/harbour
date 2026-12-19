/**
 * @file announce.ts
 * @description Tells a screen reader what a key press did to a block ("Football: Thu 12 Nov, 16:45 to 18:15") through one polite live region that is added to the page once, and puts focus back on the block when it was drawn anew in another place (a block moved to another day is a new element, and the key press must not lose its place).
 * Used by: the event write hook (every move and resize), which the grid, the all-day row, Month and Lanes share.
 */
import { dayLabel } from '@/lib/calendarDates';
import { spanLabel } from '@/lib/daySpan';
import { addDays } from '@/lib/calendarDates';
import type { EditFields } from './eventEdit';

/** The id of the live region, which tests and specs read. */
export const LIVE_ID = 'calendar-live';

export function announce(text: string): void {
  let region = document.getElementById(LIVE_ID);
  if (!region) {
    region = document.createElement('div');
    region.id = LIVE_ID;
    region.setAttribute('role', 'status');
    region.setAttribute('aria-live', 'polite');
    region.className = 'sr-only';
    document.body.appendChild(region);
  }
  // The same text twice in a row is still read: it is cleared first.
  region.textContent = '';
  const live = region;
  window.setTimeout(() => {
    live.textContent = text;
  }, 30);
}

/** What a change made, in words: "Thu 12 Nov, 16:45 to 18:15", "Wed 11 – Fri 13 Nov, all day". */
export function changeWords(fields: EditFields): string {
  if (fields.start === '') {
    // An all-day event's end day is the day after its last day.
    const last = fields.endDay > fields.day ? addDays(fields.endDay, -1) : fields.day;
    return `${spanLabel({ day: fields.day, endDay: last })}, all day`;
  }
  if (fields.endDay === fields.day) return `${dayLabel(fields.day)}, ${fields.start} to ${fields.end}`;
  return `${dayLabel(fields.day)} ${fields.start} to ${dayLabel(fields.endDay)} ${fields.end}`;
}

let wanted: number | null = null;

/** Keeps focus on the block `key` for the next moments: when the block is drawn again elsewhere and focus fell to the page, it goes back to the block. Focus that went somewhere else is left alone. */
export function keepFocusOn(key: string): void {
  if (wanted !== null) window.clearInterval(wanted);
  const until = Date.now() + 2500;
  wanted = window.setInterval(() => {
    // The page may be gone (a test's environment is torn down with the timer still running).
    if (typeof document === 'undefined') {
      if (wanted !== null) globalThis.clearInterval(wanted);
      return;
    }
    const active = document.activeElement;
    if (Date.now() > until || (active && active !== document.body && active.isConnected)) {
      if (wanted !== null) window.clearInterval(wanted);
      wanted = null;
      return;
    }
    const block = document.querySelector<HTMLElement>(`[data-key="${CSS.escape(key)}"]`);
    const target = block?.matches('button') ? block : block?.querySelector<HTMLElement>('button');
    target?.focus();
  }, 60);
}
