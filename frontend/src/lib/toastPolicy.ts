/**
 * @file toastPolicy.ts
 * @description How Harbour's toasts behave, on top of Frameer's store (which stacks every toast and wraps wherever a line runs out): one toast at a time, the newest replacing the one before so a run of actions never piles up over the grid (an error is replaced only by another error, so a later "Added" shows beside it and the error stays until its time or another error), the Undo of a replaced toast kept for `z` and Ctrl/Cmd+Z (undoLast takes it, newest first), dates and times kept in one piece ("Wed 9 Dec 14:00" never breaks after "9"), and on a phone the title on one line and the date and time on the next ("Added Dentist" over "Tue 1 Dec 15:30", no dot left at a line's end), whoever raised the toast. Where they sit and how wide they are is index.css.
 * Used by: RootLayout (installToastPolicy, once), undoLast.
 */
import { useToastStore } from '@frameer/components';

const NBSP = ' ';
const DAY = '(?:Mon|Tue|Wed|Thu|Fri|Sat|Sun)[a-z]*';
const MONTH = '(?:Jan|Feb|Mar|Apr|May|Jun|Jul|Aug|Sep|Oct|Nov|Dec)[a-z]*';
const CLOCK = '\\d{1,2}:\\d{2}';
/** "Wed 9 Dec 14:00", "Wed 9 Dec", "9 Dec 14:00", "Today 15:30", "Fri 09:00 New York": the parts a line must not break between. */
const WHEN = new RegExp(`\\b(?:${DAY} \\d{1,2} ${MONTH}(?: ${CLOCK})?|\\d{1,2} ${MONTH}(?: ${CLOCK})?|(?:Today|Tomorrow|Tonight|${DAY}) ${CLOCK}(?: [A-Z][a-z]+(?: [A-Z][a-z]+)?(?= ·|$))?)`, 'g');

/** The message with the spaces inside each date and time made non-breaking. */
export function keepTogether(message: string): string {
  return message.replace(WHEN, (found) => found.replace(/ /g, NBSP));
}

const PHONE = '(max-width: 767px)';
const WHEN_AFTER_DOT = new RegExp(` · (?=${WHEN.source})`);

/** On a phone: the date and time under the title ("Added Dentist" and "Tue 1 Dec 15:30"); elsewhere the one line with its dot. The line break is the message's own (index.css lays the message out with it). */
export function twoLines(message: string, phone: boolean): string {
  return phone ? message.replace(WHEN_AFTER_DOT, '\n') : message;
}

/** Undo functions of toasts that were replaced, newest last; they stay reachable by key for a while. */
const RETAIN_MS = 60_000;
const retained: Array<{ undo: () => void; at: number }> = [];

/** The undo of the newest replaced toast that is still fresh, taken off the list; undefined when none is. */
export function takeRetainedUndo(now = Date.now()): (() => void) | undefined {
  while (retained.length > 0) {
    const last = retained.pop();
    if (last && now - last.at <= RETAIN_MS) return last.undo;
  }
  return undefined;
}

export function clearRetainedUndo(): void {
  retained.length = 0;
}

let installed = false;

/** Makes `addToast` keep one toast at a time and dates whole. Safe to call twice. */
export function installToastPolicy(): void {
  if (installed) return;
  installed = true;
  const add = useToastStore.getState().addToast;
  useToastStore.setState({
    addToast: (toast) => {
      const { toasts, removeToast } = useToastStore.getState();
      // A new error replaces everything; anything else replaces what is not an error.
      for (const old of toasts) {
        if (toast.type !== 'error' && old.type === 'error') continue;
        if (old.onUndo) retained.push({ undo: old.onUndo, at: Date.now() });
        removeToast(old.id);
      }
      const phone = typeof window !== 'undefined' && typeof window.matchMedia === 'function' && window.matchMedia(PHONE).matches;
      return add({ ...toast, message: keepTogether(twoLines(toast.message, phone)) });
    },
  });
}
