/**
 * @file useDayDrag.ts
 * @description Moving events by whole days where the view lays out days and not hours: the all-day row of the week and day (an all-day event moves across days, and its last day changes with an edge on the chip of its last day), Month (a chip dragged to another day's cell keeps its time, and an all-day event stays all-day) and Lanes (a chip dragged to another day's cell, in any lane, keeps its time; who it is for does not change). The browser's own drag and drop carries the chip; the day it was picked up in is what counts, so a chip of the middle day of a long event moves the whole event by the distance dropped. Alt and the arrow keys on a focused chip do the same (blockKeys): left and right by a day, in Month up and down by a week, Alt and Shift with left and right the last day of an all-day event. The write is useEventWrite's (a repeating event asks where it goes), the chip shows at its place at once and a care plan's drop-off or pick-up stays on its day (no chip of it is draggable here).
 * Used by: the time grid (all-day row), Month and Lanes.
 */
import { useCallback, useEffect, useRef, useState, type DragEvent, type KeyboardEvent } from 'react';
import type { CalCollection, CalObject, Instance } from '@/api/davTypes';
import { addDays, dayOf, daysBetween } from '@/lib/calendarDates';
import type { ChipEdit, DayDrop } from '@/ui/chipEdit';
import { keepFocusOn } from './announce';
import { blockKeyAction, keysHint, type KeyAxis } from './blockKeys';
import type { DaySpan } from '@/lib/daySpan';
import { fieldsOf, type EditScope } from './eventEdit';
import { isBlockEditable, lengthenedFields, shiftedFields } from './moveMath';
import { useEventWrite } from './useEventWrite';
import { useKeyBatch } from './useKeyBatch';

/** What the browser's drag carries; only a chip of ours is accepted by the day cells. */
export const DAY_DRAG_TYPE = 'application/x-harbour-day-move';

/** The days an event is shown on while a change is held, waits for a choice or is dragged. */
interface Shown {
  key: string;
  day: string;
  endDay: string;
}

interface Inputs {
  instances: readonly Instance[];
  objects: readonly CalObject[];
  collections: readonly CalCollection[];
  tz: string;
  /** How the keys read: `day` (left and right) or `week` (up and down too). */
  axis: Exclude<KeyAxis, 'time'>;
}

export interface DayDragState extends DayDrop {
  /** The days an all-day event's edge is dragged to, as a span to draw (the chip itself stays where it is, so the edge being dragged is not taken away under the pointer). */
  resizeGhost: DaySpan | null;
  /** `instances` with the one that is held or waiting for a choice shown on its proposed days. */
  shown: (instances: readonly Instance[]) => readonly Instance[];
  /** What the chip of `instance` in the cell of `day` gets, or undefined when it may not be moved. */
  chipOf: (instance: Instance, day: string) => ChipEdit | undefined;
  /** The key of the event waiting for a choice of scope. */
  ask: string | null;
  choose: (scope: EditScope) => void;
  cancel: () => void;
}

/** The instance on its proposed days: its own times, other days. */
function withDays(instance: Instance, shown: Shown): Instance {
  return { ...instance, start: `${shown.day}${instance.start.slice(10)}`, end: `${shown.endDay}${instance.end.slice(10)}` };
}

export function useDayDrag({ instances, objects, collections, tz, axis }: Inputs): DayDragState {
  const [carried, setCarried] = useState<string | null>(null);
  const [over, setOver] = useState<string | null>(null);
  const [resizing, setResizing] = useState<Shown | null>(null);
  const [held, setHeld] = useState<Shown | null>(null);
  // The key of the carried chip and the day of the cell it was picked up in.
  const grab = useRef<{ key: string; day: string } | null>(null);

  // A change that is written but not yet in the instance counts as made, so the next key press (or drag) goes on from it.
  const find = useCallback(
    (key: string) => {
      const real = instances.find((instance) => instance.key === key);
      return real && held?.key === key ? withDays(real, held) : real;
    },
    [instances, held],
  );
  const failed = useCallback(() => setHeld(null), []);
  const { waiting, submit, choose, cancel } = useEventWrite<Shown>(objects, tz, setHeld, failed);
  // Key presses show at once and are written together once they rest, against the event as it was before the first.
  const batch = useKeyBatch<Shown>(submit, setHeld);

  useEffect(() => {
    if (!held) return undefined;
    const timer = window.setTimeout(() => setHeld(null), 3000);
    return () => window.clearTimeout(timer);
  }, [held]);

  const move = useCallback(
    (instance: Instance, days: number, viaKey = false) => {
      if (days === 0) return;
      const fields = shiftedFields(fieldsOf(instance), days);
      const shown = { key: instance.key, day: fields.day, endDay: fields.endDay };
      if (viaKey) batch.stage(batch.original(instance.key) ?? instance, fields, shown);
      else submit(instance, fields, shown);
    },
    [submit, batch],
  );
  const lengthen = useCallback(
    (instance: Instance, days: number, viaKey = false) => {
      const fields = lengthenedFields(fieldsOf(instance), days);
      if (fields.endDay === dayOf(instance.end)) return;
      const shown = { key: instance.key, day: fields.day, endDay: fields.endDay };
      if (viaKey) batch.stage(batch.original(instance.key) ?? instance, fields, shown);
      else submit(instance, fields, shown);
    },
    [submit, batch],
  );

  const ours = (event: DragEvent<HTMLElement>) => grab.current !== null && event.dataTransfer.types.includes(DAY_DRAG_TYPE);

  const chipOf: DayDragState['chipOf'] = (instance, day) => {
    const object = objects.find((o) => o.id === instance.object);
    const collection = collections.find((c) => c.id === instance.collection);
    // A drop-off or pick-up of the care plan stays on its day.
    if (!isBlockEditable(instance, object, collection) || instance.plan) return undefined;
    const key = instance.key;
    const edit: ChipEdit = {
      dimmed: carried === key,
      hint: keysHint(axis),
      props: {
        draggable: true,
        'data-key': key,
        onDragStart: (event) => {
          cancel();
          event.dataTransfer.setData(DAY_DRAG_TYPE, key);
          event.dataTransfer.effectAllowed = 'move';
          grab.current = { key, day };
          setCarried(key);
        },
        onDragEnd: () => {
          grab.current = null;
          setCarried(null);
          setOver(null);
        },
        onKeyDown: (event: KeyboardEvent<HTMLButtonElement>) => {
          if (batch.has(key) && (event.key === 'Escape' || event.key === 'Enter') && !event.altKey) {
            event.preventDefault();
            event.stopPropagation();
            if (event.key === 'Enter') batch.commit();
            else batch.revert();
            return;
          }
          const action = blockKeyAction(event, axis);
          const real = find(key);
          if (!action || !real || (action.kind === 'end' && !real.allDay)) return;
          event.preventDefault();
          event.stopPropagation();
          keepFocusOn(key);
          if (action.kind === 'move') move(real, action.days, true);
          else lengthen(real, action.days, true);
        },
        onBlur: (event) => {
          if (batch.has(key) && !(event.relatedTarget instanceof Node && event.currentTarget.contains(event.relatedTarget))) batch.commit();
        },
      },
    };
    // An all-day event's last day is changed from the chip of that day.
    if (instance.allDay && axis === 'day' && day === lastDayOf(instance)) {
      edit.resize = {
        onResizing: (days) => {
          if (days === null) {
            setResizing(null);
            return;
          }
          cancel();
          const fields = lengthenedFields(fieldsOf(instance), days);
          setResizing({ key, day: fields.day, endDay: fields.endDay });
        },
        onResized: (days, viaKey) => lengthen(find(key) ?? instance, days, viaKey),
      };
    }
    return edit;
  };

  const cellProps: DayDrop['cellProps'] = (day) => ({
    onDragOver: (event) => {
      if (!ours(event)) return;
      event.preventDefault();
      event.dataTransfer.dropEffect = 'move';
      setOver((current) => (current === day ? current : day));
    },
    onDrop: (event) => {
      const picked = grab.current;
      if (!picked || !ours(event)) return;
      event.preventDefault();
      grab.current = null;
      setOver(null);
      setCarried(null);
      const real = find(picked.key);
      if (real) move(real, daysBetween(picked.day, day));
    },
  });

  const proposal = waiting?.preview ?? held;
  return {
    shown: (list) => {
      const real = proposal ? list.find((instance) => instance.key === proposal.key) : undefined;
      // Once the instance itself is on those days the hold has nothing left to show.
      if (!proposal || !real || (dayOf(real.start) === proposal.day && dayOf(real.end) === proposal.endDay)) return list;
      return list.map((instance) => (instance === real ? withDays(instance, proposal) : instance));
    },
    resizeGhost: resizing ? { day: resizing.day, endDay: addDays(resizing.endDay, -1) } : null,
    chipOf,
    cellProps,
    over,
    ask: waiting?.key ?? null,
    choose,
    cancel,
  };
}

/** The last day an all-day event covers (its end is the day after). */
function lastDayOf(instance: Instance): string {
  const end = dayOf(instance.end);
  const first = dayOf(instance.start);
  return end <= first ? first : addDays(end, -1);
}
