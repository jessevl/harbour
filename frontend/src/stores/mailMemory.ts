/**
 * @file mailMemory.ts
 * @description Mail's memory for the session: the rows of the last 12 views and the last 30 threads opened or warmed, the least recently used dropped first, and the star and read changes still on their way to the provider, laid over whatever the server answers meanwhile. Nothing goes to the device: the provider is the truth for mail, a reload starts empty, and the session's record going (signing out) empties it.
 * Used by: mailStore.
 */
import type { ThreadDetail, ThreadRow } from '@/api/mailTypes';

/** A map that keeps its `cap` most recently used entries. */
export class Lru<V> {
  private readonly map = new Map<string, V>();

  constructor(readonly cap: number) {}

  get size(): number {
    return this.map.size;
  }

  has(key: string): boolean {
    return this.map.has(key);
  }

  /** Reads an entry and makes it the most recent. */
  get(key: string): V | undefined {
    const value = this.map.get(key);
    if (value === undefined) return undefined;
    this.map.delete(key);
    this.map.set(key, value);
    return value;
  }

  /** Stores an entry as the most recent, dropping the oldest past the cap. */
  set(key: string, value: V): void {
    this.map.delete(key);
    this.map.set(key, value);
    while (this.map.size > this.cap) {
      const oldest = this.map.keys().next();
      if (oldest.done) break;
      this.map.delete(oldest.value);
    }
  }

  /** Changes every entry in place, without making any of them more recent. */
  update(change: (value: V, key: string) => V): void {
    for (const [key, value] of this.map) this.map.set(key, change(value, key));
  }

  delete(key: string): void {
    this.map.delete(key);
  }

  clear(): void {
    this.map.clear();
  }
}

/** The part of a row that the star and read buttons change. */
export interface RowPatch {
  flagged?: boolean;
  unread?: boolean;
}

export function patchRow(row: ThreadRow, patch: RowPatch): ThreadRow {
  return { ...row, ...patch };
}

/** The rows with one thread's changed; the same array when the thread is not among them. */
export function patchRows(rows: ThreadRow[], thread: string, change: (row: ThreadRow) => ThreadRow): ThreadRow[] {
  return rows.some((r) => r.id === thread) ? rows.map((r) => (r.id === thread ? change(r) : r)) : rows;
}

/** Whether two rows say the same thing, field by field (arrays and objects by their text). */
function sameRow(a: ThreadRow, b: ThreadRow): boolean {
  for (const key of Object.keys(a) as (keyof ThreadRow)[]) {
    const x = a[key];
    const y = b[key];
    if (x === y) continue;
    if (typeof x !== 'object' || typeof y !== 'object' || JSON.stringify(x) !== JSON.stringify(y)) return false;
  }
  return Object.keys(b).length === Object.keys(a).length;
}

/**
 * The rows the server just sent, with each row that has not changed replaced by the object the screen already holds, and the very same array when nothing changed at all. A refresh after a thread is opened (it marks it read) otherwise gives every row of the list a new object, and each of the fifty draws again for nothing.
 */
export function reuseRows(before: readonly ThreadRow[], after: ThreadRow[]): ThreadRow[] {
  const held = new Map(before.map((row) => [row.id, row]));
  const next = after.map((row) => {
    const old = held.get(row.id);
    return old && sameRow(old, row) ? old : row;
  });
  return next.length === before.length && next.every((row, i) => row === before[i]) ? (before as ThreadRow[]) : next;
}

export function patchDetail(detail: ThreadDetail, thread: string, change: (row: ThreadRow) => ThreadRow): ThreadDetail {
  return detail.thread.id === thread ? { ...detail, thread: change(detail.thread) } : detail;
}

/**
 * The star and read changes on their way, per thread. Each change gets a number; only the latest of a thread is laid
 * over answers, and it ends when its own request does.
 */
export class Pending {
  private readonly changes = new Map<string, { mark: number; patch: RowPatch }>();
  private next = 0;

  begin(thread: string, patch: RowPatch): number {
    const before = this.changes.get(thread)?.patch ?? {};
    this.next += 1;
    this.changes.set(thread, { mark: this.next, patch: { ...before, ...patch } });
    return this.next;
  }

  /** Ends a change; answers whether it was the latest one of its thread. */
  end(thread: string, mark: number): boolean {
    if (this.changes.get(thread)?.mark !== mark) return false;
    this.changes.delete(thread);
    return true;
  }

  row(row: ThreadRow): ThreadRow {
    const change = this.changes.get(row.id);
    return change ? patchRow(row, change.patch) : row;
  }

  rows(rows: readonly ThreadRow[]): ThreadRow[] {
    return this.changes.size === 0 ? [...rows] : rows.map((r) => this.row(r));
  }

  detail(detail: ThreadDetail): ThreadDetail {
    return this.changes.has(detail.thread.id) ? { ...detail, thread: this.row(detail.thread) } : detail;
  }

  clear(): void {
    this.changes.clear();
  }
}
