/**
 * @file useEventDraft.ts
 * @description The automatic save of an event in the panel: text (title, place, notes) is written 600 ms after the last key, choices (day, times, who it is for, Needs the car) at once, and a change still waiting is written, not dropped, when the person leaves the field, presses Enter, selects another event, closes the panel or the panel goes away. Each write is one patch with the fields changed since the last write; its `from` values are the draft's last written values. The status moves from saving to saved (held 1.5 s) and back to idle; a write that could not be queued says failed and is retried by Save. A repeating event writes to the scope the person chose, which defaults to this event only.
 *
 * Used by: the event panel.
 */
import { useCallback, useEffect, useRef, useState } from 'react';
import type { CalCollection, CalObject, Instance } from '@/api/davTypes';
import type { Person } from '@/api/types';
import { eventHue, eventLanes } from '@/lib/eventPeople';
import { queuePatch } from '@/sync/dav/operations';
import { editContext, fieldsOf, isDirty, isRepeating, notesOf, patchOf, problemOf, type EditFields, type EditScope } from './eventEdit';

const TIME_KEYS = ['day', 'endDay', 'start', 'end'] as const;
type TimeKey = (typeof TIME_KEYS)[number];

export type SaveStatus = 'idle' | 'saving' | 'saved' | 'failed';

export const SAVE_DELAY_MS = 600;
export const SAVED_HOLD_MS = 1500;

interface Inputs {
  instance: Instance;
  object: CalObject | undefined;
  people: readonly Person[];
  collection: CalCollection | undefined;
  tz: string;
  /** Where the changes go from the start (the card hands its choice on when it grows into the sheet); this event only when unset. */
  scope?: EditScope;
}

export interface EventDraftState {
  draft: EditFields;
  /** What is wrong with the draft, in words; while there is something, nothing is written. */
  problem: string | null;
  status: SaveStatus;
  /** A text change is waiting for its pause. */
  waiting: boolean;
  /** A repeating event asks where changes go; the choice and its setter. */
  askable: boolean;
  scope: EditScope;
  setScope: (scope: EditScope) => void;
  /** Changes text; written after the pause. */
  type: (change: Partial<Pick<EditFields, 'title' | 'place' | 'notes'>>) => void;
  /** Changes a choice; written at once. */
  choose: (change: Partial<EditFields>) => void;
  /** Writes what is waiting now. Returns true when something was written. */
  flush: () => boolean;
}

export function useEventDraft(inputs: Inputs): EventDraftState {
  const { instance, object } = inputs;
  const incoming = { ...fieldsOf(instance, notesOf(object, instance.recurrenceId), object?.master.rrule ?? '', object?.master.reminders ?? []), zone: editContext(object, inputs.tz, 'series').tzid, conference: object?.master.conference ?? '', transp: instance.transp };
  const incomingKey = JSON.stringify(incoming);
  const [base, setBase] = useState(incoming);
  const [draft, setDraft] = useState(incoming);
  const [seen, setSeen] = useState(incomingKey);
  const [scope, setScope] = useState<EditScope>(inputs.scope ?? 'occurrence');
  const [inflight, setInflight] = useState(0);
  const [justSaved, setJustSaved] = useState(false);
  const [failed, setFailed] = useState(false);
  const askable = isRepeating(instance, object);

  // The event moved under the panel (another device, or our own write arriving): a draft with nothing waiting follows it.
  if (seen !== incomingKey) {
    setSeen(incomingKey);
    if (!isDirty(base, draft)) {
      setBase(incoming);
      setDraft(incoming);
    } else {
      // A block dragged or resized under the panel moved the times: a draft that did not touch them follows, so a later
      // write neither puts the old times back nor reports a conflict against them.
      const times = (from: EditFields, keep: (key: TimeKey) => boolean) => Object.fromEntries(TIME_KEYS.map((key) => [key, keep(key) ? from[key] : draft[key]]));
      setBase({ ...base, ...times(incoming, () => true) });
      setDraft({ ...draft, ...times(incoming, (key) => draft[key] === base[key]) });
    }
  }

  const latest = useRef({ base, draft, scope, askable, inputs });
  const hold = useRef<ReturnType<typeof setTimeout> | null>(null);
  const chain = useRef<Promise<void>>(Promise.resolve());
  useEffect(() => {
    latest.current = { base, draft, scope, askable, inputs };
  });

  const flush = useCallback((): boolean => {
    const cur = latest.current;
    const next = cur.draft;
    if (problemOf(cur.base, next) !== null) return false;
    const { instance: inst, object: obj, people, collection, tz } = cur.inputs;
    const scoped: EditScope = cur.askable ? cur.scope : 'series';
    const { to, started } = patchOf(cur.base, next, editContext(obj, tz, scoped));
    if (Object.keys(to).length === 0) return false;

    const before = cur.base;
    cur.base = next;
    cur.draft = next;
    setBase(next);
    setDraft(next);
    setFailed(false);
    setInflight((n) => n + 1);
    // Writes are queued one after the other, so a later patch's `from` counts the earlier one.
    chain.current = chain.current
      .then(() =>
        queuePatch(inst.object, {
          scope: scoped,
          ...(scoped !== 'series' && inst.recurrenceId ? { recurrenceId: inst.recurrenceId } : {}),
          to,
          started,
          // Who it is for sets the colour and the lanes the block shows until the server answers (the server's rule).
          ...('for' in to && collection ? { preview: { hue: eventHue(next.forIds, people, collection), lanes: eventLanes(next.forIds, people, collection) } } : {}),
        }),
      )
      .then(
        () => {
          setJustSaved(true);
          if (hold.current) clearTimeout(hold.current);
          hold.current = setTimeout(() => setJustSaved(false), SAVED_HOLD_MS);
        },
        () => {
          // Not queued: the draft differs from the last written values again, and Save tries again.
          if (latest.current.base === next) {
            latest.current.base = before;
            setBase(before);
          }
          setFailed(true);
        },
      )
      .finally(() => setInflight((n) => n - 1));
    return true;
  }, []);

  const pending = isDirty(base, draft);
  const problem = problemOf(base, draft);
  const waiting = pending && problem === null && !failed;

  useEffect(() => {
    if (!waiting) return;
    const timer = setTimeout(() => flush(), SAVE_DELAY_MS);
    return () => clearTimeout(timer);
  }, [waiting, draft, flush]);

  // A change made just before the panel goes away is not lost to the pause.
  useEffect(
    () => () => {
      flush();
      if (hold.current) clearTimeout(hold.current);
    },
    [flush],
  );

  const status: SaveStatus = failed ? 'failed' : waiting || inflight > 0 ? 'saving' : justSaved ? 'saved' : 'idle';
  return {
    draft,
    problem,
    status,
    waiting,
    askable,
    scope,
    setScope: (next) => {
      // What is waiting goes where it was meant to before the scope changes.
      flush();
      setScope(next);
    },
    type: (change) => {
      setFailed(false);
      setJustSaved(false);
      setDraft((current) => ({ ...current, ...change }));
    },
    choose: (change) => {
      setJustSaved(false);
      // The draft takes the choice even when it cannot be written yet (an end before the start); the hint says why.
      latest.current.draft = { ...latest.current.draft, ...change };
      setDraft((current) => ({ ...current, ...change }));
      flush();
    },
    flush,
  };
}
