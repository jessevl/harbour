/**
 * @file useBlockEdit.ts
 * @description Moving and resizing the blocks of the day and week grid. A block is moved with the browser's own drag and drop (on a touch screen a long press lifts it, see useTouchLift): while it is over a column a dashed slot shows where it lands, snapped to 15 minutes with the grab offset kept, and dropping keeps its length and changes its start and end, across days. An event that runs over midnight is carried by any of its day parts and keeps its length (its slot shows on each day it covers); its start can be dragged too (the top edge of its first part), and either edge moves to another day by dragging sideways. The bottom edge changes the end. Alt and the arrow keys on a focused block do the same (blockKeys): up and down by 15 minutes, left and right by a day, Alt and Shift with up and down move the end. Either writes one patch through the sync layer (useEventWrite: the same fields and rules as the event panel, so the event keeps its own zone and a series change shifts the series start by the same days); the block moves at once and shows as pending. The occurrence of a repeating event asks where the change goes first, with the block shown at its proposal meanwhile, and Cancel puts it back. A drop-off or pick-up of the care plan changes its occurrence without asking and stays on its day: another day's column takes no drop. Escape cancels a drag (the browser does), a lift and a resize.
 *
 * Used by: the time grid.
 */
import { useCallback, useEffect, useRef, useState, type DragEvent, type FocusEvent, type KeyboardEvent } from 'react';
import type { CalCollection, CalObject, Instance } from '@/api/davTypes';
import { addDays, daysBetween } from '@/lib/calendarDates';
import { keepFocusOn } from './announce';
import { blockKeyAction } from './blockKeys';
import { type EditScope, fieldsOf } from './eventEdit';
import { grabOffset, setGrabOffset } from './grabOffset';
import { clampStart, daySpan, dropStart, freeStart, isBlockEditable, movedFields, normalize, pxPerMinute, resizedFields, resizedStartFields, withPreview, type DaySpan, type Preview } from './moveMath';
import { SNAP_MINUTES } from './layout';
import type { Edge } from './ResizeHandle';
import { useEventWrite } from './useEventWrite';
import { useKeyBatch } from './useKeyBatch';
import { useTouchLift } from './useTouchLift';

/** What the browser's drag carries; only our own drag is accepted by the columns. */
export const BLOCK_DRAG_TYPE = 'application/x-harbour-event';

/** What a block needs to be moved and resized, or nothing for a block that may not be. */
export interface BlockEdit {
  /** The block is the one being carried (dimmed, so the slot reads as where it goes). */
  dimmed: boolean;
  resizing: boolean;
  onDragStart: (event: DragEvent<HTMLElement>) => void;
  onDragEnd: () => void;
  onLift: (clientX: number, clientY: number, offsetPx: number) => void;
  /** The edge's value (minutes from the first day's midnight) while it is dragged, or null when the drag is over. */
  onResizing: (edge: Edge, value: number | null) => void;
  /** Writes the new edge; a press of the edge's own arrow keys (`viaKey`) is gathered with the ones after it into one write. */
  onResized: (edge: Edge, value: number, viaKey?: boolean) => void;
  /** Alt and the arrow keys (gathered into one write after a moment), Enter to write at once and Escape to put it back while they wait: true when the key was one of them (and is taken). */
  onKeyDown: (event: KeyboardEvent<HTMLElement>) => boolean;
  /** Focus leaving the block writes what waits. */
  onBlur: (event: FocusEvent<HTMLElement>) => void;
}

/** A change that waits for the person to say which events it is for. */
export interface ScopeAsk {
  key: string;
}

interface Inputs {
  instances: readonly Instance[];
  objects: readonly CalObject[];
  collections: readonly CalCollection[];
  tz: string;
}

type Slot = DaySpan & { key: string };

export interface BlockEditState {
  /** The block shown at a place other than its own: the length it is being resized to, or the proposal that waits for a choice. */
  preview: Preview | null;
  /** The dashed slot where a carried block lands. */
  slot: Slot | null;
  ask: ScopeAsk | null;
  /** What block `instance` gets in the column of `day`, or undefined when it may not be edited. */
  editOf: (instance: Instance, day?: string) => BlockEdit | undefined;
  columnProps: (day: string) => { onDragOver: (event: DragEvent<HTMLElement>) => void; onDrop: (event: DragEvent<HTMLElement>) => void };
  /** Leaving the grid hides the slot. */
  onGridLeave: (event: DragEvent<HTMLElement>) => void;
  choose: (scope: EditScope) => void;
  cancel: () => void;
}

export function useBlockEdit({ instances, objects, collections, tz }: Inputs): BlockEditState {
  const [carried, setCarried] = useState<string | null>(null);
  const [slot, setSlot] = useState<Slot | null>(null);
  const [resizing, setResizing] = useState<Preview | null>(null);
  // A written change keeps showing at its place until the instance itself has moved, so the block does not flash back.
  const [held, setHeld] = useState<Preview | null>(null);
  // The slot the dashed outline showed last: a drop writes exactly that.
  const slotRef = useRef<Slot | null>(null);
  const carriedRef = useRef<string | null>(null);

  const raw = useCallback((key: string) => instances.find((instance) => instance.key === key), [instances]);
  // A change that is written but not yet in the instance counts as made, so the next key press (or drag) goes on from it.
  const find = useCallback(
    (key: string) => {
      const real = raw(key);
      return real && held?.key === key ? withPreview([real], held)[0] : real;
    },
    [raw, held],
  );
  const failed = useCallback(() => setHeld(null), []);
  const { waiting, submit, choose, cancel } = useEventWrite<Preview>(objects, tz, setHeld, failed);
  // Key presses show at once and are written together once they rest, against the event as it was before the first.
  const batch = useKeyBatch<Preview>(submit, setHeld);

  // The server may place it elsewhere (a series split): the hold does not outlast the wait.
  useEffect(() => {
    if (!held) return undefined;
    const timer = window.setTimeout(() => setHeld(null), 3000);
    return () => window.clearTimeout(timer);
  }, [held]);
  // It stops showing as soon as the instance itself is there.
  const heldNow = (() => {
    const real = held ? raw(held.key) : undefined;
    const span = real ? daySpan(real) : null;
    return held && span && !(span.day === held.day && span.from === held.from && span.to === held.to) ? held : null;
  })();

  /** Moves the block to start at `target` (the day may be a day before or after its own and the minutes past either end of the day when the block runs over midnight). */
  const moveTo = useCallback(
    (key: string, target: DaySpan) => {
      const instance = find(key);
      const span = instance ? daySpan(instance) : null;
      if (!instance || !span) return;
      const at = normalize(target.day, target.from);
      if (at.day === span.day && at.minutes === span.from) return;
      // A drop-off or pick-up stays on its day: a drop on another day is refused.
      if (instance.plan && at.day !== span.day) return;
      submit(instance, movedFields(fieldsOf(instance), span, at.day, at.minutes), { key, day: at.day, from: at.minutes, to: at.minutes + (span.to - span.from) });
    },
    [find, submit],
  );

  const { liftedKey, lift } = useTouchLift({
    durationOf: (key) => {
      const instance = find(key);
      const span = instance ? daySpan(instance) : null;
      return span ? span.to - span.from : undefined;
    },
    freeOf: (key) => {
      const instance = find(key);
      const span = instance ? daySpan(instance) : null;
      return span !== null && span.to > 1440;
    },
    showSlot: setSlot,
    drop: moveTo,
  });

  /** Where the carried block would land with the pointer here: the dashed slot, or null when its block is gone. */
  const slotAt = (event: DragEvent<HTMLElement>, key: string, day: string): Slot | null => {
    const instance = find(key);
    const span = instance ? daySpan(instance) : null;
    if (!span) return null;
    const duration = span.to - span.from;
    const pointer = event.clientY - event.currentTarget.getBoundingClientRect().top;
    const raw = span.to > 1440 ? freeStart(pointer, grabOffset()) : dropStart(pointer, grabOffset(), duration);
    const at = normalize(day, raw);
    return { key, day: at.day, from: at.minutes, to: at.minutes + duration };
  };
  /** Ends the carry: a drop moves the block to another column (a new element), so the source never gets its dragend and would stay dimmed. */
  const endCarry = useCallback(() => {
    carriedRef.current = null;
    slotRef.current = null;
    setGrabOffset(0);
    setCarried(null);
    setSlot(null);
  }, []);
  // The browser's own end of a drag, wherever the block went (the element that started it may be gone by then).
  useEffect(() => {
    if (carried === null) return undefined;
    window.addEventListener('dragend', endCarry);
    window.addEventListener('drop', endCarry);
    return () => {
      window.removeEventListener('dragend', endCarry);
      window.removeEventListener('drop', endCarry);
    };
  }, [carried, endCarry]);
  const ours = (event: DragEvent<HTMLElement>) => carriedRef.current !== null && event.dataTransfer.types.includes(BLOCK_DRAG_TYPE);

  const columnProps = (day: string) => ({
    onDragOver: (event: DragEvent<HTMLElement>) => {
      const key = carriedRef.current;
      if (key === null || !ours(event)) return;
      const carried = find(key);
      const home = carried ? daySpan(carried) : null;
      // Another day's column takes no drop-off or pick-up: no slot, and the browser shows the drop is refused.
      if (carried?.plan && home && home.day !== day) {
        slotRef.current = null;
        setSlot(null);
        return;
      }
      event.preventDefault();
      event.dataTransfer.dropEffect = 'move';
      const next = slotAt(event, key, day);
      slotRef.current = next;
      setSlot((current) => (current && next && current.key === key && current.day === next.day && current.from === next.from ? current : next));
    },
    onDrop: (event: DragEvent<HTMLElement>) => {
      const key = carriedRef.current;
      if (key === null || !ours(event)) return;
      event.preventDefault();
      // The slot the outline showed last, which is where the pointer is unless no dragover came first.
      const landed = slotRef.current ?? slotAt(event, key, day);
      endCarry();
      if (landed) moveTo(key, landed);
    },
  });

  const editOf = (instance: Instance, day?: string): BlockEdit | undefined => {
    const object = objects.find((o) => o.id === instance.object);
    const collection = collections.find((c) => c.id === instance.collection);
    if (!isBlockEditable(instance, object, collection) || daySpan(instance) === null) return undefined;
    const key = instance.key;
    /** Minutes from the block's start to the top of the part shown in `day`'s column (0 for the first part). */
    const partOffset = () => {
      const span = daySpan(instance);
      return span && day ? Math.max(0, daysBetween(span.day, day) * 1440 - span.from) : 0;
    };
    const resize = (edge: Edge, value: number) => {
      const real = find(key);
      const span = real ? daySpan(real) : null;
      if (!real || !span) return null;
      const start = edge === 'start' ? value : span.from;
      const end = edge === 'end' ? value : span.to;
      const first = normalize(span.day, start);
      return { real, span, fields: edge === 'end' ? resizedFields(fieldsOf(real), end) : resizedStartFields(fieldsOf(real), start), preview: { key, day: first.day, from: first.minutes, to: first.minutes + (end - start) } };
    };
    return {
      dimmed: carried === key || liftedKey === key,
      resizing: resizing?.key === key,
      onDragStart: (event) => {
        cancel();
        event.dataTransfer.setData(BLOCK_DRAG_TYPE, key);
        event.dataTransfer.effectAllowed = 'move';
        // The block sits 1 px below its slot in the column (see EventBlock), which the drop maths counts from the slot's top; a later part of an event over midnight counts from the event's start.
        setGrabOffset(event.clientY - (event.currentTarget.getBoundingClientRect().top - 1) + partOffset() * pxPerMinute());
        carriedRef.current = key;
        setCarried(key);
      },
      onDragEnd: endCarry,
      onLift: (clientX, clientY, offsetPx) => {
        cancel();
        lift(key, clientX, clientY, offsetPx + partOffset() * pxPerMinute());
      },
      onResizing: (edge, value) => {
        if (value !== null) cancel();
        const next = value === null ? null : resize(edge, value);
        setResizing(next?.preview ?? null);
      },
      onResized: (edge, value, viaKey = false) => {
        const next = resize(edge, value);
        if (!next) return;
        const same = edge === 'end' ? value === next.span.to : value === next.span.from;
        if (same) return;
        if (viaKey) batch.stage(batch.original(key) ?? next.real, next.fields, next.preview);
        else submit(next.real, next.fields, next.preview);
      },
      onKeyDown: (event) => {
        if (batch.has(key) && (event.key === 'Escape' || event.key === 'Enter') && !event.altKey) {
          event.preventDefault();
          event.stopPropagation();
          if (event.key === 'Enter') batch.commit();
          else batch.revert();
          return true;
        }
        const action = blockKeyAction(event, 'time');
        const span = daySpan(find(key) ?? instance);
        if (!action || !span) return false;
        event.preventDefault();
        event.stopPropagation();
        keepFocusOn(key);
        if (action.kind === 'end') {
          const end = Math.max(span.from + SNAP_MINUTES, Math.min(span.to + action.steps * SNAP_MINUTES, Math.ceil(span.to / 1440) * 1440));
          const next = end !== span.to ? resize('end', end) : null;
          if (next) batch.stage(batch.original(key) ?? next.real, next.fields, next.preview);
          return true;
        }
        const stepped = span.from + action.steps * SNAP_MINUTES;
        // An event over midnight steps through the days; one within a day stays in its day.
        const from = span.to > 1440 ? stepped : clampStart(stepped, span.to - span.from);
        const at = normalize(addDays(span.day, action.days), from);
        const current = find(key) ?? instance;
        if ((at.day === span.day && at.minutes === span.from) || (current.plan && at.day !== span.day)) return true;
        batch.stage(batch.original(key) ?? current, movedFields(fieldsOf(current), span, at.day, at.minutes), { key, day: at.day, from: at.minutes, to: at.minutes + (span.to - span.from) });
        return true;
      },
      onBlur: (event) => {
        if (batch.has(key) && !(event.relatedTarget instanceof Node && event.currentTarget.contains(event.relatedTarget))) batch.commit();
      },
    };
  };

  const preview = resizing ?? waiting?.preview ?? heldNow;

  return {
    preview,
    slot,
    ask: waiting ? { key: waiting.key } : null,
    editOf,
    columnProps,
    onGridLeave: (event) => {
      if (!(event.relatedTarget instanceof Node && event.currentTarget.contains(event.relatedTarget))) {
        slotRef.current = null;
        setSlot(null);
      }
    },
    choose,
    cancel,
  };
}
