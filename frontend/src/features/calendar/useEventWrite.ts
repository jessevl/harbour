/**
 * @file useEventWrite.ts
 * @description How a change made by dragging or by keys is written, shared by the hours grid, the all-day row, Month and Lanes: the occurrence of a repeating event asks where the change goes first ("Only this event", "This and following", "All events", through ScopePopover) and the choice writes; anything else is written at once. A drop-off or pick-up of the care plan changes its occurrence without asking. One patch goes through the sync layer with the same fields and rules as the event panel; a failure says so in a toast, and what was written is announced to a screen reader.
 * Used by: the block-edit hook and the day-drag hook.
 */
import { useCallback, useState } from 'react';
import { toastWarning } from '@frameer/components';
import type { CalObject, Instance } from '@/api/davTypes';
import { queuePatch } from '@/sync/dav/operations';
import { changeWords, announce } from './announce';
import { editContext, fieldsOf, isRepeating, patchOf, type EditFields, type EditScope } from './eventEdit';

/** A change that waits for the person to say which events it is for. */
interface Waiting<P> {
  key: string;
  /** The event as the change started from (its `started` values). */
  instance: Instance;
  fields: EditFields;
  /** What the caller shows meanwhile (the block at its proposal). */
  preview: P;
}

export interface EventWrite<P> {
  /** The change that waits for a choice of scope. */
  waiting: Waiting<P> | null;
  /** Writes `fields` as the change to `instance`, or holds it for the choice. */
  submit: (instance: Instance, fields: EditFields, preview: P) => void;
  choose: (scope: EditScope) => void;
  cancel: () => void;
}

/** `onWritten` runs when a change was written (the caller holds it at its place), `onFailed` when it could not be saved. */
export function useEventWrite<P>(objects: readonly CalObject[], tz: string, onWritten: (preview: P) => void, onFailed: () => void): EventWrite<P> {
  const [waiting, setWaiting] = useState<Waiting<P> | null>(null);

  const write = useCallback(
    (instance: Instance, fields: EditFields, scope: EditScope, preview: P) => {
      const object = objects.find((o) => o.id === instance.object);
      const base = fieldsOf(instance);
      // A start moved to another day with the end where it was is the end pinned, not the whole event moved.
      const pinned = fields.day !== base.day && fields.endDay === base.endDay && fields.end === base.end;
      const { to, started } = patchOf(base, fields, { ...editContext(object, tz, scope), ...(pinned ? { pinEnd: true } : {}) });
      if (Object.keys(to).length === 0) return;
      onWritten(preview);
      announce(`${instance.summary}: ${changeWords(fields)}`);
      queuePatch(instance.object, { scope, ...(scope !== 'series' && instance.recurrenceId ? { recurrenceId: instance.recurrenceId } : {}), to, started }).catch(() => {
        onFailed();
        toastWarning('That change could not be saved.');
      });
    },
    [objects, tz, onWritten, onFailed],
  );

  const submit = useCallback(
    (instance: Instance, fields: EditFields, preview: P) => {
      const object = objects.find((o) => o.id === instance.object);
      // A drop-off or pick-up of the care plan changes that day only: no choice to ask.
      if (instance.plan && isRepeating(instance, object)) write(instance, fields, 'occurrence', preview);
      else if (isRepeating(instance, object)) setWaiting({ key: instance.key, instance, fields, preview });
      // An event that does not repeat is its own series.
      else write(instance, fields, 'series', preview);
    },
    [objects, write],
  );

  const choose = useCallback(
    (scope: EditScope) => {
      if (waiting) write(waiting.instance, waiting.fields, scope, waiting.preview);
      setWaiting(null);
    },
    [waiting, write],
  );

  return { waiting, submit, choose, cancel: () => setWaiting(null) };
}
