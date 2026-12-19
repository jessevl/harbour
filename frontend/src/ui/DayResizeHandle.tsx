/**
 * @file DayResizeHandle.tsx
 * @description The right edge of an all-day event's chip on its last day, which changes the last day: dragging it (pointer events with pointer capture) over the cells of other days moves the end there, ArrowLeft and ArrowRight on it do the same a day at a time, and Escape while dragging puts the end back. It shows on hover and focus, and is always drawn on a touch screen. The cells it measures against are the all-day row's (`data-allday-day`).
 * Used by: the all-day chip.
 */
import { useEffect, useRef, type KeyboardEvent, type PointerEvent } from 'react';
import { daysBetween, dayLabel } from '@/lib/calendarDates';

interface Props {
  /** The day of the cell the chip is in: the event's last day. */
  day: string;
  summary: string;
  onResizing: (days: number | null) => void;
  onResized: (days: number, viaKey?: boolean) => void;
}

/** The all-day cell under the pointer, by its day. */
function cellDayAt(x: number, y: number): string | null {
  for (const element of document.elementsFromPoint(x, y)) {
    if (element instanceof HTMLElement && element.dataset.alldayDay) return element.dataset.alldayDay;
  }
  return null;
}

export function DayResizeHandle({ day, summary, onResizing, onResized }: Props) {
  const live = useRef<number | null>(null);
  const cancelKey = useRef<((event: globalThis.KeyboardEvent) => void) | null>(null);
  const stopListening = () => {
    if (cancelKey.current) window.removeEventListener('keydown', cancelKey.current);
    cancelKey.current = null;
  };
  useEffect(() => stopListening, []);

  const finish = (apply: boolean) => {
    const days = live.current;
    live.current = null;
    stopListening();
    onResizing(null);
    if (apply && days !== null && days !== 0) onResized(days);
  };
  const key = (event: KeyboardEvent<HTMLButtonElement>) => {
    if (event.altKey || (event.key !== 'ArrowLeft' && event.key !== 'ArrowRight')) return;
    event.preventDefault();
    onResized(event.key === 'ArrowRight' ? 1 : -1, true);
  };

  return (
    <button
      type="button"
      aria-label={`Change the last day of ${summary}, now ${dayLabel(day)}`}
      data-testid="resize-end-day"
      data-resize=""
      onMouseDown={(event) => event.preventDefault()}
      onPointerDown={(event: PointerEvent<HTMLButtonElement>) => {
        if (event.button !== 0) return;
        event.currentTarget.setPointerCapture(event.pointerId);
        live.current = 0;
        cancelKey.current = (e) => {
          if (e.key === 'Escape') finish(false);
        };
        window.addEventListener('keydown', cancelKey.current);
        onResizing(0);
      }}
      onPointerMove={(event) => {
        if (live.current === null) return;
        const over = cellDayAt(event.clientX, event.clientY);
        if (over === null) return;
        live.current = daysBetween(day, over);
        onResizing(live.current);
      }}
      onPointerUp={(event) => {
        if (live.current === null) return;
        event.currentTarget.releasePointerCapture(event.pointerId);
        finish(true);
      }}
      onPointerCancel={() => finish(false)}
      onKeyDown={key}
      className="absolute inset-y-0.5 right-0 z-10 flex w-2.5 cursor-ew-resize touch-none items-center justify-center rounded-r-lg opacity-0 outline-none group-hover:opacity-100 hover:opacity-100 focus:opacity-100 focus-visible:ring-2 focus-visible:ring-[var(--coral)] [@media(pointer:coarse)]:w-5 [@media(pointer:coarse)]:opacity-100"
    >
      <span className="h-5 w-[3px] rounded-full bg-current opacity-50" aria-hidden="true" />
    </button>
  );
}
