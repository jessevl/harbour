/**
 * @file scheduler.ts
 * @description The one place a write asks for the queue to run: the engine sets the handler (a debounced `processQueue`), the operations call `scheduleSync`. A seam so operations do not import the engine that imports them.
 * Used by: the operations and the engine.
 */
type Handler = (delayMs: number) => void;

let handler: Handler | null = null;

/** Set by the engine when it starts; null when it stops. */
export function setScheduler(next: Handler | null): void {
  handler = next;
}

/** Asks for the queue to run after `delayMs` (writes made close together are sent together). */
export function scheduleSync(delayMs = 100): void {
  handler?.(delayMs);
}
