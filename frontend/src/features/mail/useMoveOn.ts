/**
 * @file useMoveOn.ts
 * @description What the mail page does when an action of the person's takes the open thread out of the list (mailLeave): `go` gets the thread to open next (lib/mailFlow `nextAfterLeaving`: the one below, else the one above, never one that left with it), or null to show the list alone. With `onward` false (a phone) it is always null: the phone goes back to its list.
 * Used by: the mail page.
 */
import { useEffect, useRef } from 'react';
import { nextAfterLeaving } from '@/lib/mailFlow';
import { onThreadsLeave } from '@/stores/mailLeave';

export function useMoveOn(open: string | null, onward: boolean, go: (next: string | null) => void): void {
  // The latest `go`, so a page that draws again does not follow the store again.
  const latest = useRef(go);
  useEffect(() => {
    latest.current = go;
  }, [go]);
  useEffect(
    () =>
      onThreadsLeave(({ ids, before }) => {
        if (!open || !ids.includes(open)) return;
        latest.current(onward ? nextAfterLeaving(before, open, ids) : null);
      }),
    [open, onward],
  );
}
