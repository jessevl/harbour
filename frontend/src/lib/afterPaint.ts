/**
 * @file afterPaint.ts
 * @description Resolves once the browser has painted what was just changed (the next frame and the task `settle` ms after it), or after `limit` ms when frames are not coming (a hidden tab). It lets an action put its answer on screen first (a toast, a row gone) and do the heavy rest (opening the next thread, the network) after, so the press is answered inside a frame even on a slow phone.
 * Used by: the mail store (Archive, Snooze and moves).
 */
export function afterPaint(limit = 120, settle = 0): Promise<void> {
  return new Promise((resolve) => {
    let done = false;
    const finish = () => {
      if (done) return;
      done = true;
      resolve();
    };
    setTimeout(finish, limit);
    // `settle` more ms after the frame: frames can come back to back after a slow task, so time, not a second frame, is what lets a fading toast be seen above its clear first frame before the heavy work starts.
    if (typeof requestAnimationFrame === 'function') requestAnimationFrame(() => setTimeout(finish, settle));
  });
}
