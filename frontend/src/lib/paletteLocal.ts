/**
 * @file paletteLocal.ts
 * @description What the command palette answers from the device before the server has been asked: events from the instances of the calendar windows the device holds (upcoming, one row per event, the soonest instance) and mail from the thread rows of the boxes it holds (recent, not drafts). `mergeGroup` then adds the server's answer under them. Pure, so the ranking and the merge are unit tested; the palette's hook reads the device.
 * Used by: usePaletteSearch.
 */
import type { Instance } from '@/api/davTypes';
import type { ThreadRow } from '@/api/mailTypes';
import { instanceRow, mailRow, PER_GROUP, rank, type PaletteRow } from '@/lib/paletteSearch';

/** Rows a device answer shows per group, leaving room for what only the server knows. */
export const LOCAL_PER_GROUP = 3;

const dayOf = (start: string) => start.slice(0, 10);

/** The upcoming events whose title, place or location match, best first (then soonest); one row per event, from its first instance on or after `today`. */
export function localEventRows(instances: readonly Instance[], query: string, today: string): PaletteRow[] {
  const soonest = new Map<string, { instance: Instance; r: number }>();
  for (const instance of instances) {
    if (instance.status === 'cancelled' || dayOf(instance.start) < today) continue;
    const r = rank(query, instance.summary, [instance.location ?? '', instance.place ?? ''].join(' '));
    if (r === null) continue;
    const held = soonest.get(instance.object);
    if (!held || instance.start < held.instance.start) soonest.set(instance.object, { instance, r });
  }
  const found = [...soonest.values()];
  found.sort((x, y) => x.r - y.r || x.instance.start.localeCompare(y.instance.start));
  return found.slice(0, LOCAL_PER_GROUP).map(({ instance }) => instanceRow(instance, instance.object));
}

/** The held threads whose subject, sender or snippet match, best first (then the newest); drafts are not mail to find. */
export function localMailRows(threads: readonly ThreadRow[], query: string): PaletteRow[] {
  const found = threads.flatMap((thread) => {
    if (thread.draft) return [];
    const r = rank(query, thread.subject, [thread.who, ...thread.participants.map((p) => p.name || p.address), thread.snippet].join(' '));
    return r === null ? [] : [{ thread, r }];
  });
  found.sort((x, y) => x.r - y.r || y.thread.lastDate.localeCompare(x.thread.lastDate));
  return found.slice(0, LOCAL_PER_GROUP).map(({ thread }) => mailRow(thread.id, thread.subject, thread.who, query));
}

/** The device's rows first, then the server's that are not among them, up to a group's size: nothing already shown moves when the answer arrives. */
export function mergeGroup(local: readonly PaletteRow[], remote: readonly PaletteRow[]): PaletteRow[] {
  const seen = new Set(local.map((row) => row.id));
  return [...local, ...remote.filter((row) => !seen.has(row.id))].slice(0, PER_GROUP);
}
