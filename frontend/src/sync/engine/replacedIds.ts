/**
 * @file replacedIds.ts
 * @description The real ids of events created on this device, by the temporary id they were drawn with. A block drawn before its create reached the server still names the temporary id; a delete or patch made from it must address the saved event, not an id the server never heard of. Kept in memory for the session: a reload redraws every block from the server's ids.
 * Used by: the queue processor (writes the ids), the calendar operations (read them), the phone list (keeps its rows) and the calendar's card and sheet (keep their fields).
 */
const replaced = new Map<string, string>();

/** Notes that the event drawn as `from` is `to` on the server. */
export function noteReplaced(from: string, to: string): void {
  replaced.set(from, to);
}

/** The id to address: the real one when `id` was a temporary id that has since been replaced, else `id`. */
export function liveId(id: string): string {
  return replaced.get(id) ?? id;
}

/** Forgets every replaced id (tests, sign-out). */
export function resetReplacedIds(): void {
  replaced.clear();
}

/** The id an event was first drawn with: the temporary id when `id` is the real one that replaced it, else `id`. A row keyed by it does not remount (and drop an open menu) when the server's id arrives. */
export function drawnId(id: string): string {
  for (const [from, to] of replaced) if (to === id) return from;
  return id;
}

/**
 * The React key of what shows one instance (its row, its open card and sheet): the id it was first drawn with and its occurrence. The server
 * keys a single event by its id and the device keyed it by the temporary id and its start, so a key taken from `instance.key` changes when the
 * create is answered, and the card remounts under the person: the field they were in loses the focus and what they type goes nowhere.
 */
export function drawnKey(instance: { object: string; recurrenceId: string | null }): string {
  return `${drawnId(instance.object)}/${instance.recurrenceId ?? ''}`;
}

/**
 * The instance a selection names. When a created event's real id arrives, the selection moves to it at once, but the answer on screen still
 * draws the event by its temporary id until the window is read again: that drawing is the one meant, so the open card does not close and open
 * again in between.
 */
export function selectedIn<T extends { key: string; object: string; recurrenceId: string | null }>(instances: readonly T[] | undefined, key: string | null): T | undefined {
  if (!key || !instances) return undefined;
  return instances.find((i) => i.key === key) ?? instances.find((i) => i.recurrenceId === null && i.object !== key && liveId(i.object) === key);
}
