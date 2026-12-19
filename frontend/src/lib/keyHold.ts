/**
 * @file keyHold.ts
 * @description The moment between asking to write (r, a, f, c or a Reply button) and the editor having the focus: the server makes the draft first, so for a tenth of a second or more the page still has the focus and a fast typist's first words would reach the list's one-key shortcuts (e archives, # trashes). From the request on, printable keys are caught before the shortcuts see them and kept; the editor takes the focus, then types them where the cursor is. Any other key, a click or tap, a failed start or four seconds end the hold, and what was kept is dropped; keys that reach a field while something is kept join it, so nothing is typed out of order.
 * Used by: replyStart (a reply or forward), useOpenDraft (a new mail), ComposeEditor and the recipient field (which end the hold when they have the focus).
 */

const LIMIT_MS = 4000;

let kept = '';
let stop: (() => void) | null = null;

const editable = (target: EventTarget | null): boolean =>
  target instanceof HTMLElement && (target.isContentEditable || target instanceof HTMLInputElement || target instanceof HTMLTextAreaElement || target instanceof HTMLSelectElement);

/** Starts catching keys until `releaseKeys` (or the limit). A second call while holding keeps the first. */
export function holdKeys(): void {
  if (stop || typeof window === 'undefined') return;
  kept = '';
  const onKey = (event: KeyboardEvent) => {
    // A field with the focus while nothing is kept takes its keys itself. With keys kept, this key joins them so the
    // order holds: the editor's focus can arrive a moment before it takes what was kept (Slate defers it while a
    // selection change is pending), and a key let through then would land before the first words.
    if (editable(event.target) && !kept) return void releaseKeys();
    if (event.ctrlKey || event.metaKey || event.altKey) return;
    if (event.key.length === 1) {
      kept += event.key;
    } else if (event.key === 'Backspace') {
      kept = kept.slice(0, -1);
    } else if (event.key === 'Shift') {
      return;
    } else {
      return void releaseKeys();
    }
    event.preventDefault();
    event.stopImmediatePropagation();
  };
  // A click or tap anywhere means the person chose where to type: what was kept is dropped.
  const onPointer = () => void releaseKeys();
  window.addEventListener('keydown', onKey, true);
  window.addEventListener('pointerdown', onPointer, true);
  const timer = setTimeout(() => releaseKeys(), LIMIT_MS);
  stop = () => {
    clearTimeout(timer);
    window.removeEventListener('keydown', onKey, true);
    window.removeEventListener('pointerdown', onPointer, true);
  };
}

/** Ends the hold and returns what was typed during it ('' when nothing, or when no hold was on). */
export function releaseKeys(): string {
  if (!stop) return '';
  stop();
  stop = null;
  const text = kept;
  kept = '';
  return text;
}

/** Whether keys are being held right now. */
export function keysHeld(): boolean {
  return stop !== null;
}
