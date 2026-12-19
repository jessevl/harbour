/**
 * @file useTouchLift.ts
 * @description Touch drag for the grid's blocks. The browser's own drag and drop does not run on a touch screen, so a long press lifts a block (with a haptic) and the finger carries it: the dashed slot shows where it lands, snapped to 15 minutes in the day column nearest the finger, and lifting the finger writes the change. Escape or a cancelled touch puts it back. While a block is lifted the page does not scroll under the finger. `useBlockPress` is the waiting half in a block (a finger that moves first is a scroll, so the wait is dropped); `useTouchLift` owns what follows on the window, so the gesture survives the block re-rendering under it.
 *
 * Used by: the block-edit hook (useTouchLift) and the event block (useBlockPress).
 */
import { useCallback, useEffect, useRef, useState, type MouseEvent, type PointerEvent } from 'react';
import { hapticLongPress } from '@frameer/lib/haptics';
import { grabOffset, setGrabOffset } from './grabOffset';
import { dropStart, freeStart, normalize, type DaySpan } from './moveMath';

/** How long a finger rests on a block before it lifts, in milliseconds. */
export const LIFT_AFTER_MS = 450;
/** How far the finger may drift while it waits before the press is a scroll instead. */
export const LIFT_DRIFT_PX = 10;

/** The day column nearest to `clientX` and its top edge, from the columns in the document. */
export function columnAt(clientX: number): { day: string; top: number } | null {
  let best: { day: string; top: number; gap: number } | null = null;
  for (const column of document.querySelectorAll<HTMLElement>('[data-day]')) {
    const rect = column.getBoundingClientRect();
    const gap = clientX < rect.left ? rect.left - clientX : clientX > rect.right ? clientX - rect.right : 0;
    if (!best || gap < best.gap) best = { day: column.dataset.day ?? '', top: rect.top, gap };
  }
  return best && best.day !== '' ? { day: best.day, top: best.top } : null;
}

interface Options {
  /** The length in minutes of the block with this key, or undefined when it is gone. */
  durationOf: (key: string) => number | undefined;
  /** Whether the block runs over midnight, so it may start in any day's hours with nothing holding it inside the day. */
  freeOf?: (key: string) => boolean;
  /** Shows (or, with null, hides) the dashed slot. */
  showSlot: (slot: (DaySpan & { key: string }) | null) => void;
  /** Writes the change the slot showed. */
  drop: (key: string, slot: DaySpan) => void;
}

export function useTouchLift({ durationOf, freeOf, showSlot, drop }: Options): { liftedKey: string | null; lift: (key: string, clientX: number, clientY: number, offsetPx: number) => void } {
  const [liftedKey, setLiftedKey] = useState<string | null>(null);
  // The current callbacks, for the window listeners, which live as long as the lift and not as long as one render.
  const latest = useRef({ durationOf, freeOf, showSlot, drop });
  useEffect(() => {
    latest.current = { durationOf, freeOf, showSlot, drop };
  });

  const slotAt = useCallback((key: string, clientX: number, clientY: number): (DaySpan & { key: string }) | null => {
    const column = columnAt(clientX);
    const duration = latest.current.durationOf(key);
    if (!column || duration === undefined) return null;
    const raw = latest.current.freeOf?.(key) ? freeStart(clientY - column.top, grabOffset()) : dropStart(clientY - column.top, grabOffset(), duration);
    const at = normalize(column.day, raw);
    return { key, day: at.day, from: at.minutes, to: at.minutes + duration };
  }, []);

  const lift = useCallback(
    (key: string, clientX: number, clientY: number, offsetPx: number) => {
      setGrabOffset(offsetPx);
      setLiftedKey(key);
      latest.current.showSlot(slotAt(key, clientX, clientY));
    },
    [slotAt],
  );

  useEffect(() => {
    if (liftedKey === null) return undefined;
    let slot: (DaySpan & { key: string }) | null = null;
    const finish = () => {
      latest.current.showSlot(null);
      setGrabOffset(0);
      setLiftedKey(null);
    };
    const onMove = (event: globalThis.PointerEvent) => {
      slot = slotAt(liftedKey, event.clientX, event.clientY) ?? slot;
      latest.current.showSlot(slot);
    };
    const onUp = (event: globalThis.PointerEvent) => {
      const at = slotAt(liftedKey, event.clientX, event.clientY) ?? slot;
      finish();
      if (at) latest.current.drop(liftedKey, at);
    };
    const onKey = (event: KeyboardEvent) => {
      if (event.key === 'Escape') finish();
    };
    // Without this the browser takes the finger's movement for a scroll and cancels the gesture. React's own touch listeners are passive, so it is a native one.
    const hold = (event: TouchEvent) => {
      if (event.cancelable) event.preventDefault();
    };
    window.addEventListener('pointermove', onMove);
    window.addEventListener('pointerup', onUp);
    window.addEventListener('pointercancel', finish);
    window.addEventListener('keydown', onKey);
    document.addEventListener('touchmove', hold, { passive: false });
    return () => {
      window.removeEventListener('pointermove', onMove);
      window.removeEventListener('pointerup', onUp);
      window.removeEventListener('pointercancel', finish);
      window.removeEventListener('keydown', onKey);
      document.removeEventListener('touchmove', hold);
    };
  }, [liftedKey, slotAt]);

  return { liftedKey, lift };
}

export interface BlockPress {
  onPointerDown: (event: PointerEvent<HTMLElement>) => void;
  onPointerMove: (event: PointerEvent<HTMLElement>) => void;
  onPointerUp: () => void;
  onPointerCancel: () => void;
  onContextMenu: (event: MouseEvent<HTMLElement>) => void;
  /** A touch waits to lift or just lifted: the context menu event that comes with it is the lift's, not a menu's. */
  holding: () => boolean;
  /** True once for the click that follows a lift, which must not open the event. */
  consumeClick: () => boolean;
}

/** The waiting half of the lift, for one block: a finger resting on it lifts it; moving first means a scroll. `lift` is undefined for a block that cannot be moved. */
export function useBlockPress(lift: ((clientX: number, clientY: number, offsetPx: number) => void) | undefined): BlockPress {
  const press = useRef<{ x: number; y: number; timer: number } | null>(null);
  const liftedNow = useRef(false);
  const stopWaiting = useCallback(() => {
    if (press.current) window.clearTimeout(press.current.timer);
    press.current = null;
  }, []);
  useEffect(() => stopWaiting, [stopWaiting]);
  return {
    onPointerDown: (event) => {
      liftedNow.current = false;
      if (!lift || event.pointerType !== 'touch' || (event.target instanceof Element && event.target.closest('[data-resize]'))) return;
      stopWaiting();
      const { clientX: x, clientY: y } = event;
      // The block sits 1 px below its slot in the column (see EventBlock), which the drop maths counts from the slot's top.
      const top = event.currentTarget.getBoundingClientRect().top - 1;
      press.current = {
        x,
        y,
        timer: window.setTimeout(() => {
          press.current = null;
          liftedNow.current = true;
          hapticLongPress();
          lift(x, y, y - top);
        }, LIFT_AFTER_MS),
      };
    },
    onPointerMove: (event) => {
      const waiting = press.current;
      if (waiting && Math.hypot(event.clientX - waiting.x, event.clientY - waiting.y) > LIFT_DRIFT_PX) stopWaiting();
    },
    onPointerUp: stopWaiting,
    onPointerCancel: stopWaiting,
    // A long press on a phone also asks for a context menu; the lift is the long press here.
    onContextMenu: (event) => {
      if (press.current || liftedNow.current) event.preventDefault();
    },
    holding: () => press.current !== null || liftedNow.current,
    consumeClick: () => {
      const was = liftedNow.current;
      liftedNow.current = false;
      return was;
    },
  };
}
