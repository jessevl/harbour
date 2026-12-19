/**
 * @file careWeek.ts
 * @description Pure helpers of the care week: the care day's axis and where a block sits on it (08:00 to 18:00 in a cell, the dashed line at 12:30 where the halves meet), "Full day" or "Half day", the status line under the grid, what a helpers' cell says, where a handoff happens, and the weekday numbers the server uses (1 is Monday). Times are wall-clock `HH:MM` in the household's zone; nothing here reads a clock.
 * Used by: the day panel, the sick sheet, Add care's preview, the care bands of the calendar and the plan.
 */
import { CARE_KIND_BY_ID, type CareKindId } from '@/generated/careKinds';
import type { CareBlock, CareStatus, Handoff, HelpersDay } from '@/api/careTypes';
import { weekdayShort } from '@/lib/calendarDates';
import { joinNames, kindNames, kindWords, type PeopleById } from '@/ui/care/careWords';

/** The care day in minutes after midnight: its start, the line between the halves, its end. */
export interface CareAxis {
  start: number;
  midday: number;
  end: number;
}

export function minutesOf(time: string): number {
  return Number(time.slice(0, 2)) * 60 + Number(time.slice(3, 5));
}

export function axisOf(day: { start: string; midday: string; end: string }): CareAxis {
  return { start: minutesOf(day.start), midday: minutesOf(day.midday), end: minutesOf(day.end) };
}

/** The seed's day, used until the settings arrive. */
export const DEFAULT_AXIS: CareAxis = axisOf({ start: '08:00', midday: '12:30', end: '18:00' });

/** Where `time` sits in a cell of `height` pixels, clamped to the cell. */
export function yOf(time: string, axis: CareAxis, height: number): number {
  const t = Math.min(Math.max(minutesOf(time), axis.start), axis.end);
  return ((t - axis.start) / (axis.end - axis.start)) * height;
}

/** Where the line between the morning and the afternoon sits in a cell of `height` pixels. */
export function middayY(axis: CareAxis, height: number): number {
  return ((axis.midday - axis.start) / (axis.end - axis.start)) * height;
}

/** A block's top and height in a cell of `height` pixels. */
export function blockBox(block: Pick<CareBlock, 'from' | 'to'>, axis: CareAxis, height: number): { top: number; height: number } {
  const top = yOf(block.from, axis, height);
  return { top, height: Math.max(yOf(block.to, axis, height) - top, 0) };
}

/** "Full day" when the block runs across the line between the halves, else "Half day". */
export function spanWord(block: Pick<CareBlock, 'from' | 'to'>, axis: CareAxis): 'Full day' | 'Half day' {
  return minutesOf(block.from) < axis.midday && minutesOf(block.to) > axis.midday ? 'Full day' : 'Half day';
}

/** A child's blocks of a day, earliest first. */
export function blocksOf(blocks: readonly CareBlock[], child: string): CareBlock[] {
  return blocks.filter((b) => b.child === child).sort((a, b) => minutesOf(a.from) - minutesOf(b.from));
}

/** The status line's pieces: who needs care, whether every handoff has someone. */
export function statusParts(status: CareStatus): string[] {
  const children = `${status.children} ${status.children === 1 ? 'child' : 'children'} · ${status.careDays} care ${status.careDays === 1 ? 'day' : 'days'}`;
  const open = status.openHandoffs.map((h) => `${weekdayShort(h.date)} ${h.time}`);
  let handoffs = 'Every handoff has someone';
  if (open.length > 0 && open.length <= 3) handoffs += `, except ${joinNames(open)}`;
  else if (open.length > 3) handoffs = `${open.length} handoffs have no one yet`;
  return [children, handoffs];
}

/** What a helpers' cell says: "Free", "Away", "At ours from 12:00", "Nina, Tim from 12:30" (the children in household order, as the server lists them). */
export function helpersCell(day: HelpersDay, people: PeopleById): string[] {
  if (day.state === 'free') return ['Free'];
  if (day.state === 'away') return ['Away'];
  return day.entries.map((e) => (e.kind === 'helper-ours' ? `At ours from ${e.from}` : `${e.children.map((id) => people.get(id)?.name ?? '').join(', ')} from ${e.from}`));
}

const isKind = (value: string): value is CareKindId => value in CARE_KIND_BY_ID;

/** Where a handoff happens, as a tooltip: the places' names, or what the kind says ("At Oma’s"). */
export function handoffWhere(handoff: Handoff, placeNames: ReadonlyMap<string, string>, people: PeopleById, helpers: readonly string[]): string {
  if (handoff.where) return handoff.where;
  const names = kindNames(people, helpers);
  return handoff.at.map((at) => placeNames.get(at) ?? (isKind(at) ? kindWords(at, names, 'short') : at)).join(', ');
}

/** A date's weekday as the server numbers them (1 is Monday). */
export function weekdayNumber(date: string): number {
  const d = new Date(`${date}T12:00:00Z`).getUTCDay();
  return d === 0 ? 7 : d;
}

/** What sits under a child's name in the week: their school group ("Group 5"), else their age ("2 years"). */
export function childSub(group: string | undefined, birthDate: string, today: string): string {
  if (group) return group.charAt(0).toUpperCase() + group.slice(1);
  if (birthDate === '') return '';
  const [by = 0, bm = 0, bd = 0] = birthDate.split('-').map(Number);
  const [ty = 0, tm = 0, td = 0] = today.split('-').map(Number);
  const months = (ty - by) * 12 + (tm - bm) - (td < bd ? 1 : 0);
  if (months < 0) return '';
  if (months < 12) return `${months} ${months === 1 ? 'month' : 'months'}`;
  const years = Math.floor(months / 12);
  return `${years} ${years === 1 ? 'year' : 'years'}`;
}

/** The text of one block: its label, else the kind's short words with the helpers' names. */
export function blockWords(block: CareBlock, people: PeopleById): string {
  return block.label || kindWords(block.kind, kindNames(people, block.people), 'short');
}
