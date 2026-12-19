/**
 * @file shortcutGroups.ts
 * @description Sorts the keymap's rows into the groups the `?` sheet shows (Everywhere, Go to, Mail, Calendar), taking the group's name off the front of each label ("Mail: reply to the sender" becomes "Reply to the sender", "Go to Calendar" becomes "Calendar"), and sets the groups in columns: whole groups per column, balanced as well as the order allows; only when that would leave one column far taller than the others is a group split, and the part in the next column then starts with its heading again ("Mail, continued"), so no column ever starts with an orphan row.
 * Used by: ShortcutsSheet.
 */
import type { ShortcutRow } from '@frameer/lib/shortcuts';

/** The group a row belongs to and the row without the group's name in front ("Mail: reply" becomes "reply"). */
function groupOfRow(row: ShortcutRow): { group: string; row: ShortcutRow } {
  const prefixed = /^(Mail|Calendar): (.*)$/.exec(row.label);
  if (prefixed?.[1] && prefixed[2]) return { group: prefixed[1], row: { ...row, label: prefixed[2].charAt(0).toUpperCase() + prefixed[2].slice(1) } };
  if (row.label.startsWith('Go to ')) return { group: 'Go to', row: { ...row, label: row.label.slice(6) } };
  return { group: 'Everywhere', row };
}

/** The rows by group, in the order the groups first appear. */
export function groupRows(rows: readonly ShortcutRow[]): Array<{ group: string; rows: ShortcutRow[] }> {
  const out: Array<{ group: string; rows: ShortcutRow[] }> = [];
  for (const r of rows) {
    const { group, row } = groupOfRow(r);
    const into = out.find((g) => g.group === group);
    if (into) into.rows.push(row);
    else out.push({ group, rows: [row] });
  }
  return out;
}

export interface Section {
  /** The heading: the group's name, or "Mail, continued" for the rest of a split group. */
  title: string;
  /** The group's own name, for the section's label and test ids. */
  group: string;
  rows: ShortcutRow[];
}

/** A section's height in rows: its rows and the heading, which takes about two. */
const weight = (rows: number): number => rows + 2;
/** Splitting is a last resort: only when the best whole-group columns are this much taller than an even share. */
const SPLIT_ABOVE = 1.35;
/** A split leaves at least this many rows on each side. */
const MIN_PART = 3;

/** The groups in `count` columns, in order. Whole groups first (the split of the order into columns with the lowest tallest column); a group is split only when that is still lopsided. */
export function columnsOf(groups: ReadonlyArray<{ group: string; rows: ShortcutRow[] }>, count: number): Section[][] {
  const sections: Section[] = groups.map((g) => ({ title: g.group, group: g.group, rows: g.rows }));
  const n = Math.max(1, Math.min(count, sections.length));
  if (n === 1) return [sections];
  const sizes = sections.map((s) => weight(s.rows.length));
  const total = sizes.reduce((a, b) => a + b, 0);
  // The lowest possible tallest column over every way to cut the order into n runs of whole groups.
  let best: { height: number; cuts: number[] } = { height: Infinity, cuts: [] };
  const search = (from: number, left: number, cuts: number[], tallest: number): void => {
    if (left === 1) {
      const height = Math.max(tallest, sizes.slice(from).reduce((a, b) => a + b, 0));
      if (height < best.height) best = { height, cuts };
      return;
    }
    for (let at = from + 1; at <= sizes.length - (left - 1); at += 1) search(at, left - 1, [...cuts, at], Math.max(tallest, sizes.slice(from, at).reduce((a, b) => a + b, 0)));
  };
  search(0, n, [], 0);
  if (best.height <= (total / n) * SPLIT_ABOVE) {
    const edges = [0, ...best.cuts, sections.length];
    return edges.slice(0, -1).map((from, i) => sections.slice(from, edges[i + 1]));
  }
  // Still lopsided: fill the columns in order up to an even share, splitting the group that straddles an edge.
  const share = Math.ceil(total / n);
  const columns: Section[][] = [[]];
  let room = share;
  for (const section of sections) {
    let rest = section;
    for (;;) {
      const column = columns[columns.length - 1] ?? [];
      const fits = weight(rest.rows.length) <= room;
      const canSplit = columns.length < n && room - 2 >= MIN_PART && rest.rows.length - (room - 2) >= MIN_PART;
      if (fits || (!canSplit && (column.length === 0 || columns.length === n))) {
        column.push(rest);
        room -= weight(rest.rows.length);
        break;
      }
      if (canSplit) {
        const take = room - 2;
        column.push({ ...rest, rows: rest.rows.slice(0, take) });
        rest = { ...rest, title: `${section.group}, continued`, rows: rest.rows.slice(take) };
      }
      columns.push([]);
      room = share;
    }
  }
  return columns.filter((c) => c.length > 0);
}
