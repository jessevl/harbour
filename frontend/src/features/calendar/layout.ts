/**
 * @file layout.ts
 * @description Lays the timed instances of one day out in one pass: overlapping ones share the width in columns (a cluster ends where nothing overlaps it any more), positions come from the clock of the instance's own zone, and a block never gets shorter than 22 px. Nothing re-expands recurrence here; the server's instances are placed as they are.
 * Used by: the time grid (day, week and lanes views) and the render benchmark.
 */
import type { Instance } from '@/api/davTypes';
import { clockOf, dayOf, minutesOf } from '@/lib/calendarDates';

/** Pixels per hour when the grid has not measured its window (and in tests). */
export const HOUR_PX = 50;
/** The hour height follows the window: 07:00 to 19:00 fits, never tighter than MIN_HOUR_PX and never looser than MAX_HOUR_PX (a taller window shows more hours instead). */
export const MIN_HOUR_PX = 44;
export const MAX_HOUR_PX = 52;
/** The working day the grid opens on and fits: 07:00 to 19:00. */
export const DAY_OPENS = 7 * 60;
export const DAY_HOURS = 12;

// One time grid is on screen at a time; it sets the hour height it measured and the blocks, markers and drags read it.
const metrics = { hourPx: HOUR_PX };
export const hourPx = (): number => metrics.hourPx;
export function setHourPx(px: number): void {
  metrics.hourPx = px;
}
/** The hour height that fits 07:00 to 19:00 into `available` px of hours (a window of unknown height keeps HOUR_PX). */
export function fitHourPx(available: number): number {
  if (!(available > 0)) return HOUR_PX;
  return Math.max(MIN_HOUR_PX, Math.min(MAX_HOUR_PX, Math.floor(available / DAY_HOURS)));
}
const MIN_BLOCK_PX = 22;
/** Blocks, slots and lengths snap to this many minutes. */
export const SNAP_MINUTES = 15;

export interface Placed {
  instance: Instance;
  /** Pixels from midnight. */
  top: number;
  height: number;
  column: number;
  columns: number;
  /** Set on the "+N" block that stands for the events beyond the second that start together: they open as a list. */
  more?: Instance[];
  /** Px at the right of the day the block leaves to a "+N" block that starts with it. */
  reserve?: number;
  /** Two blocks that only partly overlap: the earlier one keeps the whole width (its title and time stay readable above where the later one starts) and the later one is indented and on top, as Google Calendar lays them out. */
  indent?: boolean;
}

/** The share of the width the later of two partly overlapping blocks takes, at the right. */
export const INDENT_SHARE = 0.75;
/** The earlier block needs this much height above the later one's start for its title and its time. */
export const INDENT_MIN_PX = 36;

/** The width of the "+N" block of a fold. */
export const MORE_PX = 30;

/** Two overlapping blocks share the width evenly while each keeps at least this many px; narrower, they cascade. */
export const MIN_SHARE_PX = 100;
/** Three or more overlapping blocks always cascade: each is this share of the column, offset to the right of the one before, the latest on top. */
export const CASCADE_SHARE = 0.6;

/**
 * Where column `column` of `columns` sits in a day's width, as CSS. Two blocks that each keep MIN_SHARE_PX share the
 * width evenly; narrower, and always from three on, they cascade: each is at least 60 % of the width and starts a step
 * further right than the one before, so the latest is on top and the left edge of every block stays free to click. One
 * formula for both: the even position is the cascade step when the width is half.
 */
export function columnBox(column: number, columns: number, reserve = 0, indent = false): { left: string; width: string } {
  const last = column === columns - 1;
  const avail = reserve > 0 ? `(100% - ${reserve}px)` : '100%';
  if (indent && columns === 2) {
    return column === 0
      ? { left: '4px', width: `calc(${avail} - 8px)` }
      : { left: `calc(${avail} * ${Math.round((1 - INDENT_SHARE) * 1000) / 1000} + 4px)`, width: `calc(${avail} * ${INDENT_SHARE} - 8px)` };
  }
  if (columns <= 1) return { left: '4px', width: `calc(${avail} - 8px)` };
  const num = (n: number) => `${Math.round(n * 1000) / 1000}`;
  const block = columns === 2 ? `max(${avail} * 0.5, min(${avail} * ${CASCADE_SHARE}, ${MIN_SHARE_PX}px))` : `${avail} * ${CASCADE_SHARE}`;
  return {
    left: `calc(${num(column / (columns - 1))} * (${avail} - ${block}) + 4px)`,
    width: `calc(${block} - ${last ? 8 : 4}px)`,
  };
}

/** Minutes of `day` an instance covers: [from, to). Later days of a multi-day timed instance start at 0, earlier ones end at 24:00. */
function spanOnDay(instance: Instance, day: string): [number, number] {
  const from = dayOf(instance.start) < day ? 0 : minutesOf(instance.start);
  const to = dayOf(instance.end) > day ? 1440 : minutesOf(instance.end);
  return [from, Math.max(to, from + 1)];
}

/** From this many events at one start, the third and later fold into one "+N" block. */
const FOLD_FROM = 3;
/** The "+N" block is as tall as a short event. */
const MORE_MINUTES = 30;

/** A block that shares a day with others keeps at least this much width for its own text, and each block after it shows this much of itself beside the next one. */
const READABLE_PX = 76;
const READABLE_STRIP_PX = 52;
/** How many overlapping blocks a day column of `availPx` shows side by side: the first has READABLE_PX, each next one READABLE_STRIP_PX more. */
export function visibleColumns(availPx: number): number {
  return Math.max(1, Math.floor((availPx - READABLE_PX) / READABLE_STRIP_PX) + 1);
}

/**
 * `columnPx` (the day column's width, when known) keeps every title readable: of events that overlap, only as many as
 * `visibleColumns` fit are drawn, and the rest are one "+N" block that opens a list, like the fold of events that start together.
 */
export function layoutDay(instances: readonly Instance[], day: string, columnPx?: number): Placed[] {
  const sorted = instances
    .filter((instance) => !instance.allDay)
    .map((instance) => ({ instance, span: spanOnDay(instance, day) }))
    .sort((a, b) => a.span[0] - b.span[0] || b.span[1] - a.span[1]);
  // Events that start together cascade over each other; past the second they would only hide each other's titles, so the rest are one "+N" block.
  const spans: typeof sorted = [];
  const folds: Array<{ instance: Instance; from: number; more: Instance[] }> = [];
  for (let i = 0; i < sorted.length; ) {
    const start = sorted[i]?.span[0];
    let end = i;
    while (sorted[end]?.span[0] === start) end += 1;
    const group = sorted.slice(i, end);
    if (group.length >= FOLD_FROM) {
      const [first, second, ...rest] = group;
      const stand = rest[0];
      if (first && second && stand) {
        spans.push(first, second);
        folds.push({ instance: stand.instance, from: stand.span[0], more: rest.map((r) => r.instance) });
      }
    } else spans.push(...group);
    i = end;
  }

  const placed: Placed[] = [];
  let cluster: Array<{ placed: Placed; end: number }> = [];
  let clusterEnd = -1;
  const columnEnds: number[] = [];

  const clusters: Placed[][] = [];
  const closeCluster = () => {
    const columns = Math.max(1, columnEnds.length);
    for (const entry of cluster) entry.placed.columns = columns;
    // Two blocks that overlap only partly, the later starting low enough under the earlier's first lines: indented, not squeezed side by side.
    const [first, later] = cluster;
    if (cluster.length === 2 && columns === 2 && first && later && later.placed.top - first.placed.top >= INDENT_MIN_PX && later.placed.top - first.placed.top > 0) {
      first.placed.indent = true;
      later.placed.indent = true;
    }
    if (cluster.length > 0) clusters.push(cluster.map((entry) => entry.placed));
    cluster = [];
    columnEnds.length = 0;
    clusterEnd = -1;
  };

  for (const { instance, span } of spans) {
    const [from, to] = span;
    if (cluster.length > 0 && from >= clusterEnd) closeCluster();
    let column = columnEnds.findIndex((end) => end <= from);
    if (column === -1) column = columnEnds.length;
    columnEnds[column] = to;
    const top = (from / 60) * hourPx();
    const entry: Placed = { instance, top, height: Math.max(((to - from) / 60) * hourPx(), MIN_BLOCK_PX), column, columns: 1 };
    cluster.push({ placed: entry, end: to });
    clusterEnd = Math.max(clusterEnd, to);
    placed.push(entry);
  }
  closeCluster();
  // A fold's "+N" block sits at the right of the day, level with the two blocks it follows, which leave it room.
  for (const fold of folds) {
    for (const entry of placed) if (Math.abs(entry.top - (fold.from / 60) * hourPx()) < 1) entry.reserve = MORE_PX + 4;
    placed.push({ instance: fold.instance, top: (fold.from / 60) * hourPx(), height: Math.max((MORE_MINUTES / 60) * hourPx(), MIN_BLOCK_PX), column: 0, columns: 1, more: fold.more, reserve: MORE_PX });
  }
  if (columnPx !== undefined) {
    // The width a day's events share, less the day's margins.
    const avail = columnPx - 12;
    for (const members of clusters) {
      const columns = members[0]?.columns ?? 1;
      if (columns <= visibleColumns(avail)) continue;
      // Read-only events and other people's busy time give way first; what a person can open and change (and may have just made) stays, at least two of them, however narrow the day.
      const yours = (entry: Placed) => (entry.instance.readOnly || entry.instance.level !== 'everything' ? 1 : 0);
      const roomy = visibleColumns(avail - MORE_PX - 4);
      const keep = Math.max(roomy, Math.min(2, members.filter((entry) => yours(entry) === 0).length));
      const shownMembers = [...members].sort((x, y) => yours(x) - yours(y) || x.top - y.top).slice(0, keep).sort((x, y) => x.top - y.top || y.height - x.height);
      const hidden = members.filter((entry) => !shownMembers.includes(entry)).sort((x, y) => x.top - y.top);
      const first = hidden[0];
      if (!first) continue;
      // The blocks that stay take the columns again among themselves.
      const ends: number[] = [];
      for (const entry of shownMembers) {
        let column = ends.findIndex((end) => end <= entry.top);
        if (column === -1) column = ends.length;
        ends[column] = entry.top + entry.height;
        entry.column = column;
      }
      for (const entry of members) {
        if (hidden.includes(entry)) placed.splice(placed.indexOf(entry), 1);
        else {
          entry.columns = Math.max(1, ends.length);
          entry.reserve = MORE_PX + 4;
        }
      }
      // Joins a fold that is already there (events that start together), else stands at the first one it hides.
      const standing = placed.find((entry) => entry.more !== undefined && Math.abs(entry.top - first.top) < 1);
      if (standing?.more) standing.more = [...hidden.map((entry) => entry.instance), ...standing.more];
      else placed.push({ instance: first.instance, top: first.top, height: Math.max((MORE_MINUTES / 60) * hourPx(), MIN_BLOCK_PX), column: 0, columns: 1, more: hidden.map((entry) => entry.instance), reserve: MORE_PX });
    }
  }
  return placed;
}

/** A slot made by dragging: minutes after midnight on a day. */
export interface Slot {
  day: string;
  from: number;
  to: number;
}

/** "16:45" for minutes after midnight. */
export const hhmm = (minutes: number) => `${String(Math.floor(minutes / 60)).padStart(2, '0')}:${String(minutes % 60).padStart(2, '0')}`;

/** The slot's label: "16:45 to 18:15"; a slot to the bottom of the day ends at "00:00" (the next day's start). */
export function slotLabel(slot: Slot): string {
  return `${hhmm(slot.from)} to ${clockOf(slot.to)}`;
}

/** What a timed block has to show besides its title. */
export interface BlockWants {
  /** Dots for several people, or the car mark. */
  bottom: boolean;
  place: boolean;
  everyone: boolean;
  /** The title will not fit on one line: it takes its second line before the time row does. */
  wraps?: boolean;
}

/** How a block spends its height: the lines of the title, and which of the other lines fit. */
export interface BlockLines {
  titleLines: number;
  time: boolean;
  /** The row of dots and the car mark under the text; false puts them at the end of the title line. */
  bottom: boolean;
  place: boolean;
  everyone: boolean;
}

const TITLE_LINE = 16;
const ROW = 18;
/** The block's padding and border take 13 px of its height. */
const CHROME = 13;
/** The title may take this many lines extra before the place and "Everyone" are given theirs. */
const TITLE_FIRST = 2;

/**
 * Which lines a block of `height` px shows. The title always has its first line; then, in this order, the time, the
 * bottom row (people and car), two more title lines, the place, "Everyone", and whatever is left goes to the title
 * again. A line that does not fit is left out whole, so nothing is cut in half.
 */
export function blockLines(height: number, wants: BlockWants): BlockLines {
  let room = height - CHROME - TITLE_LINE;
  const take = (cost: number, wanted = true) => {
    // `!(room >= cost)`, not `room < cost`: a height that is not a number must not take lines for ever.
    if (!wanted || !(room >= cost)) return false;
    room -= cost;
    return true;
  };
  let extra = 0;
  // A title that needs two lines gets the second one before the time: "Planning with Mila and Koos" is more use than "15:00 to 16:00", which the panel says anyway.
  if (wants.wraps && take(TITLE_LINE)) extra += 1;
  const time = take(ROW);
  const bottom = take(ROW, wants.bottom);
  while (extra < TITLE_FIRST && take(TITLE_LINE)) extra += 1;
  const place = take(ROW, wants.place);
  const everyone = take(ROW, wants.everyone);
  while (take(TITLE_LINE)) extra += 1;
  return { titleLines: 1 + extra, time, bottom, place, everyone };
}

/** Width of one character of a block's title (12.5 px semibold) in px, on average. */
const CHAR_PX = 6.9;
/** The width a block's text has in a day column `columnPx` wide when `columns` blocks share it (as columnBox does), less its padding and the marks at the end of a short block's title line. */
export function textPx(columnPx: number, columns: number, marks = 0, indent?: { column: number }): number {
  if (indent && columns === 2) return Math.max(0, columnPx * (indent.column === 0 ? 1 : INDENT_SHARE) - 8 - 8 - marks);
  const share = columns <= 1 ? 1 : columns === 2 ? Math.max(0.5, Math.min(CASCADE_SHARE, MIN_SHARE_PX / columnPx)) : CASCADE_SHARE;
  return Math.max(0, columnPx * share - 8 - (columns > 1 ? 8 : 16) - marks);
}

/** Whether a title is likely to need more than one line in `widthPx` of text. A little slack, so a title that only just fits is not given a second line it does not use. */
export function titleWraps(title: string, widthPx: number): boolean {
  return title.length * CHAR_PX > widthPx * 1.05;
}

/** The timed instances of `day` that end before the grid opens (07:00), for the "1 earlier" hint. */
export function earlierOn(instances: readonly Pick<Instance, 'start' | 'end' | 'allDay'>[], day: string): { count: number; first: number } {
  let count = 0;
  let first = DAY_OPENS;
  for (const instance of instances) {
    if (instance.allDay || dayOf(instance.start) !== day) continue;
    const from = minutesOf(instance.start);
    if (dayOf(instance.end) === day && minutesOf(instance.end) > DAY_OPENS) continue;
    if (from >= DAY_OPENS) continue;
    count += 1;
    first = Math.min(first, from);
  }
  return { count, first };
}
