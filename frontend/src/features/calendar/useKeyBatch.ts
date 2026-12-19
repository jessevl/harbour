/**
 * @file useKeyBatch.ts
 * @description Gathers the key presses that move or resize one event into one write. Each press changes where the event is shown at once (the caller's hold) and is announced, but nothing is written until the keys have rested for a moment (`KEY_IDLE_MS`), Enter is pressed, or focus leaves the event; Escape before that puts the event back. The one patch is made against the event as it was before the first press, so consecutive presses never write against a stale ETag and never raise the conflict notice.
 * Used by: the block-edit hook and the day-drag hook.
 */
import { useCallback, useEffect, useRef } from 'react';
import type { Instance } from '@/api/davTypes';
import { announce, changeWords } from './announce';
import type { EditFields } from './eventEdit';

/** How long the keys rest before the change is written, in milliseconds. */
export const KEY_IDLE_MS = 600;

interface Staged<P> {
  /** The event as it was before the first press: the patch's starting point. */
  instance: Instance;
  fields: EditFields;
  preview: P;
}

export interface KeyBatch<P> {
  /** The event as it was before the first press when one is staged for `key`, else undefined. */
  original: (key: string) => Instance | undefined;
  /** Shows a change and waits for more presses. `instance` is the event as it is now (the first press's one is kept). */
  stage: (instance: Instance, fields: EditFields, preview: P) => void;
  /** Whether a change is waiting for `key`. */
  has: (key: string) => boolean;
  /** Writes what is waiting. */
  commit: () => void;
  /** Puts the event back: nothing is written. */
  revert: () => void;
}

export function useKeyBatch<P>(submit: (instance: Instance, fields: EditFields, preview: P) => void, show: (preview: P | null) => void): KeyBatch<P> {
  const staged = useRef<Staged<P> | null>(null);
  const timer = useRef<number | null>(null);
  const latest = useRef({ submit, show });
  useEffect(() => {
    latest.current = { submit, show };
  });

  const stop = () => {
    if (timer.current !== null) window.clearTimeout(timer.current);
    timer.current = null;
  };
  const commit = useCallback(() => {
    stop();
    const waiting = staged.current;
    staged.current = null;
    if (waiting) latest.current.submit(waiting.instance, waiting.fields, waiting.preview);
  }, []);
  const revert = useCallback(() => {
    stop();
    staged.current = null;
    latest.current.show(null);
  }, []);
  const stage = useCallback(
    (instance: Instance, fields: EditFields, preview: P) => {
      const first = staged.current?.instance.key === instance.key ? staged.current.instance : instance;
      staged.current = { instance: first, fields, preview };
      latest.current.show(preview);
      announce(`${instance.summary}: ${changeWords(fields)}`);
      stop();
      timer.current = window.setTimeout(commit, KEY_IDLE_MS);
    },
    [commit],
  );
  // What is waiting is written when the view goes away.
  useEffect(() => commit, [commit]);

  return { original: (key) => (staged.current?.instance.key === key ? staged.current.instance : undefined), stage, has: (key) => staged.current?.instance.key === key, commit, revert };
}
