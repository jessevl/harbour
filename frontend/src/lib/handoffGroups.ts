/**
 * @file handoffGroups.ts
 * @description Care handoffs that share a slot in one day column, as pure functions: two or more drop-offs or pick-ups whose times overlap become one group, drawn as one combined bar ("Drop-offs · Pip, Nina, Tim") that opens a small list, because side by side they were truncated to "Dro..." in a week's narrow column. A lone handoff and every normal event keep the ordinary layout. The group takes the place of its handoffs in the day's layout through a stand-in instance whose key starts with "group:".
 * Used by: the time grid (day and week) and its HandoffMarker.
 */
import type { Instance } from '@/api/davTypes';
import type { Person } from '@/api/types';
import { dayOf, minutesOf } from '@/lib/calendarDates';

export const GROUP_PREFIX = 'group:';
const MIN_CHIP_MINUTES = 40;

/** `end`, or `start` plus `minutes` when that is later and still on the same day. */
function longer(start: string, end: string, minutes: number, day: string): string {
  const want = new Date(Date.parse(start) + minutes * 60_000);
  if (Date.parse(end) >= want.getTime()) return end;
  const offset = start.slice(19);
  const local = new Date(want.getTime() + offsetMinutes(offset) * 60_000);
  const text = local.toISOString().slice(0, 19);
  return text.slice(0, 10) === day ? `${text}${offset}` : end;
}

function offsetMinutes(offset: string): number {
  if (offset === 'Z' || offset === '') return 0;
  const sign = offset.startsWith('-') ? -1 : 1;
  return sign * (Number(offset.slice(1, 3)) * 60 + Number(offset.slice(4, 6)));
}

export interface HandoffGroup {
  /** The stand-in instance the layout places (its summary is the chip's label). */
  stand: Instance;
  members: Instance[];
  label: string;
  /** The people named, in order, without repeats. */
  people: Person[];
  names: string[];
}

function span(instance: Instance, day: string): [number, number] {
  const from = dayOf(instance.start) < day ? 0 : minutesOf(instance.start);
  const to = dayOf(instance.end) > day ? 1440 : minutesOf(instance.end);
  return [from, Math.max(to, from + 1)];
}

/** "Drop off Nina and Tim" -> ["Nina", "Tim"], for a handoff that names nobody in `for`. */
function namesInTitle(title: string): string[] {
  const rest = title.replace(/^(drop[- ]?off|pick[- ]?up)s?\s+/i, '');
  return rest.split(/,\s*|\s+and\s+/i).map((name) => name.trim()).filter((name) => name !== '');
}

export function groupLabel(members: readonly Instance[]): string {
  if (members.every((m) => m.handoff === 'drop')) return 'Drop-offs';
  if (members.every((m) => m.handoff === 'pick')) return 'Pick-ups';
  return 'Handoffs';
}

/** Splits a day's instances into the ones laid out as usual and the groups of overlapping handoffs. */
export function groupHandoffs(instances: readonly Instance[], day: string, people: readonly Person[]): { rest: Instance[]; groups: HandoffGroup[] } {
  const handoffs = instances.filter((i) => i.handoff && !i.allDay).map((instance) => ({ instance, span: span(instance, day) })).sort((a, b) => a.span[0] - b.span[0]);
  const clusters: Array<{ end: number; items: Instance[] }> = [];
  for (const { instance, span: [from, to] } of handoffs) {
    const last = clusters[clusters.length - 1];
    if (last && from < last.end) {
      last.items.push(instance);
      last.end = Math.max(last.end, to);
    } else clusters.push({ end: to, items: [instance] });
  }
  const grouped = new Set<Instance>();
  const groups: HandoffGroup[] = [];
  const byId = new Map(people.map((p) => [p.id, p]));
  for (const { items } of clusters) {
    const first = items[0];
    if (!first || items.length < 2) continue;
    for (const item of items) grouped.add(item);
    // A handoff is for the children it takes (the plan's), whoever does it; without a plan the names in its title, else who it is for.
    const children = [...new Set(items.flatMap((i) => i.plan?.children ?? []))].flatMap((id) => byId.get(id) ?? []);
    const titled = [...new Set(items.flatMap((i) => namesInTitle(i.summary)))];
    const byName = new Map(people.map((p) => [p.name, p]));
    const known = children.length > 0 ? children : titled.length > 0 ? titled.flatMap((name) => byName.get(name) ?? []) : [...new Set(items.flatMap((i) => i.for))].flatMap((id) => byId.get(id) ?? []);
    const names = children.length > 0 ? children.map((p) => p.name) : titled.length > 0 ? titled : known.map((p) => p.name);
    const label = groupLabel(items);
    const start = items.reduce((a, i) => (i.start < a ? i.start : a), first.start);
    // The chip is tall enough for two lines, so a narrow column still reads it.
    const latest = items.reduce((a, i) => (i.end > a ? i.end : a), first.end);
    const end = longer(start, latest, MIN_CHIP_MINUTES, day);
    groups.push({ stand: { ...first, key: `${GROUP_PREFIX}${first.key}`, summary: `${label} · ${names.join(', ')}`, start, end, for: [], car: false }, members: items, label, people: known, names });
  }
  return { rest: instances.filter((i) => !grouped.has(i)), groups };
}

export interface Marker {
  key: string;
  label: string;
  /** The handoffs it stands for: one, or several that share a slot. */
  members: Instance[];
  /** The children it is for (their colours) and their names. */
  people: Person[];
  names: string[];
  /** Who does it: the adults and contacts it is for, without the children; none when nobody does it yet. */
  doers: Person[];
  /** The colours of the bar, in order: who does each handoff, or the children of one nobody does yet. */
  paint: Person[];
  /** Nobody does it yet (every handoff of a group). */
  open: boolean;
  /** Minutes from midnight, and the height in minutes. */
  from: number;
  to: number;
}

/** The children a handoff is for: the plan's, else who it is for. */
function childrenOf(instance: Instance, byId: Map<string, Person>): Person[] {
  const ids = instance.plan?.children && instance.plan.children.length > 0 ? instance.plan.children : instance.for;
  return ids.flatMap((id) => byId.get(id) ?? []);
}

/** Who does a handoff: the people it is for that are not its children and not kids. */
function doersOf(instance: Instance, byId: Map<string, Person>): Person[] {
  const children = new Set(instance.plan?.children ?? []);
  return instance.for.filter((id) => !children.has(id)).flatMap((id) => byId.get(id) ?? []).filter((p) => p.role !== 'kid');
}

const unique = (people: readonly Person[]): Person[] => [...new Map(people.map((p) => [p.id, p])).values()];

/** Every timed handoff of a day, the groups and the single ones, as the bars of the column; `isOpen` says nobody does a handoff yet. */
export function handoffMarkers(rest: readonly Instance[], groups: readonly HandoffGroup[], day: string, people: readonly Person[], isOpen: (instance: Instance) => boolean): { markers: Marker[]; others: Instance[] } {
  const byId = new Map(people.map((p) => [p.id, p]));
  const singles = rest.filter((i) => i.handoff && !i.allDay);
  const bounds = (instance: Instance) => span(instance, day);
  // A handoff somebody does is in their colour; one nobody does yet is in its child's, so it still says whose it is.
  const nobody = (i: Instance) => isOpen(i) || doersOf(i, byId).length === 0;
  const paintOf = (i: Instance) => (nobody(i) ? childrenOf(i, byId) : doersOf(i, byId));
  const of = (key: string, label: string, members: Instance[], kids: Person[], names: string[], stand: Instance): Marker => ({
    key,
    label,
    members,
    people: kids,
    names,
    doers: unique(members.filter((m) => !nobody(m)).flatMap((m) => doersOf(m, byId))),
    paint: unique(members.flatMap(paintOf)),
    open: members.every(isOpen),
    from: bounds(stand)[0],
    to: Math.max(bounds(stand)[1], bounds(stand)[0] + 20),
  });
  const markers: Marker[] = [
    ...groups.map((g) => of(g.stand.key, g.label, g.members, g.people, g.names, g.stand)),
    ...singles.map((i) => of(i.key, i.summary, [i], childrenOf(i, byId), childrenOf(i, byId).map((p) => p.name), i)),
  ].sort((a, b) => a.from - b.from);
  return { markers, others: rest.filter((i) => !(i.handoff && !i.allDay)) };
}
