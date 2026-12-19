/**
 * @file whenIdle.ts
 * @description Runs a step once the browser is idle, so work that is not on the way to the next frame (preloading code, keeping a copy on the device) does not delay a click or a key.
 * Used by: the section pane, the idle preloader and the mail store.
 */
type IdleWindow = Window & { requestIdleCallback?: (run: () => void, options?: { timeout: number }) => number; cancelIdleCallback?: (id: number) => void };

/** Runs `run` once the browser is idle (or after a second where it cannot say); returns the cancel. */
export function whenIdle(run: () => void, timeout = 3000): () => void {
  if (typeof window === 'undefined') {
    run();
    return () => undefined;
  }
  const w = window as IdleWindow;
  if (w.requestIdleCallback && w.cancelIdleCallback) {
    const id = w.requestIdleCallback(run, { timeout });
    const cancel = w.cancelIdleCallback;
    return () => cancel(id);
  }
  const timer = window.setTimeout(run, Math.min(timeout, 1000));
  return () => window.clearTimeout(timer);
}
