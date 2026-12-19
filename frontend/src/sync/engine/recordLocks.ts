/**
 * @file recordLocks.ts
 * @description Per-key serialisation shared by the queue processor and the realtime handlers: while a write for a key (an object, or a collection) is in flight, realtime messages for the same key wait behind it. Once they run they can tell their own echo (a version the device already knows, see versions.ts) from a change by another device.
 *
 * Used by: the queue processor and the realtime manager.
 */
const chains = new Map<string, Promise<unknown>>();

/** Runs `fn` after every earlier call for the same key has finished. */
export function withRecordLock<T>(key: string, fn: () => Promise<T>): Promise<T> {
  const previous = chains.get(key) ?? Promise.resolve();
  const result = previous.then(fn, fn);
  const tail = result.catch(() => undefined);
  chains.set(key, tail);
  void tail.then(() => {
    if (chains.get(key) === tail) chains.delete(key);
  });
  return result;
}
