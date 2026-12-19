/**
 * @file ResizeHandle.tsx
 * @description An edge of a block, which changes when the event ends (the bottom edge) or, for an event that runs over midnight, when it starts (the top edge of its first part): dragging it (pointer events with pointer capture, so the mouse can leave the block) moves the edge in 15-minute steps, and dragging it sideways to another day's column moves it by whole days; ArrowUp and ArrowDown on it do the same by 15 minutes, and Escape while dragging puts the edge back. It shows on hover and focus, and is always drawn and finger-sized on a touch screen. Its label says what the edge is now, and its description names the keys that move the whole event (Alt and the arrows, see blockKeys).
 *
 * Used by: the event block.
 */
import { useId, useRef, type KeyboardEvent } from 'react';
import { daysBetween } from '@/lib/calendarDates';
import { hhmm, SNAP_MINUTES } from './layout';
import { pxPerMinute, resizedEnd, resizedStart, steppedEnd, type DaySpan } from './moveMath';
import { columnAt } from './useTouchLift';

export type Edge = 'start' | 'end';

interface Props {
  edge: Edge;
  /** The block's place now (the place it is being dragged to, while it is). */
  span: DaySpan;
  /** The edge is at this minute, counted from the midnight of the block's first day (the end of a block over midnight is past 1440, its start before 0 once moved to the day before). */
  onResizing: (edge: Edge, value: number | null) => void;
  onResized: (edge: Edge, value: number, viaKey?: boolean) => void;
}

const clock = (minutes: number) => hhmm(((minutes % 1440) + 1440) % 1440);

export function ResizeHandle({ edge, span, onResizing, onResized }: Props) {
  const hint = useId();
  const at = edge === 'end' ? span.to : span.from;
  // Where the edge was picked up: the pointer, the day column it was in, the edge's value then, and the block's place then.
  const origin = useRef<{ y: number; day: string | null; value: number; live: number; span: DaySpan; handle: HTMLElement } | null>(null);
  const cancelKey = useRef<((event: globalThis.KeyboardEvent) => void) | null>(null);
  // The drag listens on the window: dragging an edge to another day moves the edge to that day's part of the block, which unmounts this button, and the pointer's events must still end the drag.
  const dragListeners = useRef<{ move: (event: globalThis.PointerEvent) => void; up: (event: globalThis.PointerEvent) => void; cancel: () => void } | null>(null);

  const stopListening = () => {
    if (cancelKey.current) window.removeEventListener('keydown', cancelKey.current);
    cancelKey.current = null;
    const drag = dragListeners.current;
    if (drag) {
      window.removeEventListener('pointermove', drag.move);
      window.removeEventListener('pointerup', drag.up);
      window.removeEventListener('pointercancel', drag.cancel);
    }
    dragListeners.current = null;
  };

  const valueFor = (start: NonNullable<typeof origin.current>, event: globalThis.PointerEvent) => {
    const column = columnAt(event.clientX)?.day ?? null;
    const days = start.day && column ? daysBetween(start.day, column) : 0;
    const delta = event.clientY - start.y;
    return edge === 'end' ? resizedEnd(start.span.from, start.value, delta, days) : resizedStart(start.value, start.span.to, delta, days);
  };
  const move = (event: globalThis.PointerEvent) => {
    const start = origin.current;
    if (!start) return;
    start.live = valueFor(start, event);
    onResizing(edge, start.live);
  };
  const up = (event: globalThis.PointerEvent) => {
    const start = origin.current;
    if (!start) return;
    origin.current = null;
    stopListening();
    onResizing(edge, null);
    if (start.live !== start.value) onResized(edge, start.live);
    // A press that did not move an edge is a click on the block: a short block is mostly handle, and it must still open.
    else if (Math.abs(event.clientY - start.y) < 3) start.handle.closest('[data-testid="event-block"]')?.querySelector<HTMLButtonElement>('button:not([data-resize])')?.click();
  };
  const cancel = () => {
    origin.current = null;
    stopListening();
    onResizing(edge, null);
  };
  const key = (event: KeyboardEvent<HTMLButtonElement>) => {
    if (event.altKey || (event.key !== 'ArrowDown' && event.key !== 'ArrowUp')) return;
    event.preventDefault();
    const steps = event.key === 'ArrowDown' ? 1 : -1;
    const next = edge === 'end' ? steppedEnd(span.from, span.to, steps) : resizedStart(span.from, span.to, steps * SNAP_MINUTES * pxPerMinute());
    if (next !== at) onResized(edge, next, true);
  };

  const where = edge === 'end' ? 'bottom-0 items-end rounded-b-[10px]' : 'top-0 items-start rounded-t-[10px]';
  return (
    <>
      <button
        type="button"
        aria-label={`Change when this event ${edge === 'end' ? 'ends' : 'starts'}, now ${edge === 'end' && span.to === 1440 ? '24:00' : clock(at)}, ${span.to - span.from} minutes long`}
        aria-describedby={hint}
        data-testid={edge === 'end' ? 'resize-handle' : 'resize-handle-start'}
        data-resize=""
        onMouseDown={(event) => event.preventDefault()}
        // The block around it is draggable; the edge only resizes.
        onDragStart={(event) => {
          event.preventDefault();
          event.stopPropagation();
        }}
        onPointerDown={(event) => {
          if (event.button !== 0) return;
          event.currentTarget.setPointerCapture(event.pointerId);
          origin.current = { y: event.clientY, day: columnAt(event.clientX)?.day ?? null, value: at, live: at, span, handle: event.currentTarget };
          window.addEventListener('pointermove', move);
          window.addEventListener('pointerup', up);
          window.addEventListener('pointercancel', cancel);
          dragListeners.current = { move, up, cancel };
          cancelKey.current = (e) => {
            if (e.key === 'Escape') cancel();
          };
          window.addEventListener('keydown', cancelKey.current);
          onResizing(edge, at);
        }}
        onKeyDown={key}
        className={`absolute inset-x-1.5 z-10 flex h-3.5 max-h-[34%] cursor-ns-resize touch-none justify-center opacity-0 outline-none group-hover:opacity-100 focus:opacity-100 focus-visible:ring-2 focus-visible:ring-[var(--coral)] [@media(pointer:coarse)]:h-7 [@media(pointer:coarse)]:opacity-100 ${where}`}
      >
        <span className={`h-[3px] w-8 rounded-full bg-current opacity-50 ${edge === 'end' ? 'mb-0.5' : 'mt-0.5'}`} aria-hidden="true" />
      </button>
      <span id={hint} className="sr-only">
        Arrow up and down change it by 15 minutes{edge === 'end' ? '' : ', or drag it to another day'}. Alt and the arrow keys on the block move the whole event, or drag the block.
      </span>
    </>
  );
}
