/**
 * @file layout.test.ts
 * @description The day layout: blocks sit at 50 px an hour from the clock of their own zone, overlapping ones share the width in one pass, a cluster ends where nothing overlaps it, short ones keep 22 px, all-day instances are not laid out, and a multi-day instance is cut at midnight.
 */
import { describe, expect, it } from 'vitest';
import { buildH3Range, H3_DEFAULT_PEOPLE } from '@/api/fixtures/h3Week';
import type { Instance } from '@/api/davTypes';
import { HOUR_PX, blockLines, columnBox, earlierOn, fitHourPx, layoutDay, textPx, titleWraps, visibleColumns } from './layout';

const week = buildH3Range(H3_DEFAULT_PEOPLE);
const on = (day: string) => week.instances.filter((i) => i.start.startsWith(day));
const at = (placed: ReturnType<typeof layoutDay>, summary: string) => placed.find((p) => p.instance.summary === summary);

function instance(start: string, end: string): Instance {
  const base = week.instances[0];
  if (!base) throw new Error('no fixture');
  return { ...base, key: `${start}-${end}`, start, end, allDay: false };
}

describe('layoutDay', () => {
  it('places a block by the clock: 09:00 to 12:00 is 450 px down and 150 px tall', () => {
    const placed = at(layoutDay(on('2026-11-09'), '2026-11-09'), 'Deep work');
    expect(placed).toMatchObject({ top: 9 * HOUR_PX, height: 3 * HOUR_PX, column: 0, columns: 1 });
  });

  it('puts Tuesday\'s meeting and dentist side by side', () => {
    const placed = layoutDay(on('2026-11-10'), '2026-11-10');
    expect(at(placed, 'Meeting')).toMatchObject({ column: 0, columns: 2 });
    expect(at(placed, 'Dentist')).toMatchObject({ column: 1, columns: 2 });
  });

  it('leaves out all-day instances and keeps a short block at 22 px', () => {
    const placed = layoutDay(on('2026-11-13'), '2026-11-13');
    expect(placed.some((p) => p.instance.allDay)).toBe(false);
    expect(at(placed, 'Drop-off 08:45')?.height).toBeGreaterThanOrEqual(22);
  });

  it('ends a cluster where nothing overlaps: a later block gets the whole width again', () => {
    const placed = layoutDay([instance('2026-11-09T09:00:00+01:00', '2026-11-09T10:00:00+01:00'), instance('2026-11-09T09:30:00+01:00', '2026-11-09T10:30:00+01:00'), instance('2026-11-09T11:00:00+01:00', '2026-11-09T12:00:00+01:00')], '2026-11-09');
    expect(placed.map((p) => p.columns)).toEqual([2, 2, 1]);
  });

  it('uses the third column for three that overlap at once', () => {
    const placed = layoutDay([instance('2026-11-09T09:00:00+01:00', '2026-11-09T11:00:00+01:00'), instance('2026-11-09T09:30:00+01:00', '2026-11-09T10:30:00+01:00'), instance('2026-11-09T10:00:00+01:00', '2026-11-09T10:45:00+01:00')], '2026-11-09');
    expect(placed.map((p) => p.column)).toEqual([0, 1, 2]);
    expect(placed.every((p) => p.columns === 3)).toBe(true);
  });

  it('folds the third and later events that start together into one "+N" block beside the first two', () => {
    const same = (n: number) => Array.from({ length: n }, (_, i) => ({ ...instance('2026-11-09T15:00:00+01:00', '2026-11-09T15:30:00+01:00'), key: `same-${i}` }));
    const three = layoutDay(same(3), '2026-11-09');
    expect(three).toHaveLength(3);
    expect(three.filter((p) => p.more).map((p) => p.more?.length)).toEqual([1]);
    const four = layoutDay(same(4), '2026-11-09');
    const fold = four.find((p) => p.more);
    expect(four).toHaveLength(3);
    expect(fold?.more?.map((i) => i.key)).toEqual(['same-2', 'same-3']);
    // The two blocks left cascade in two columns and leave the fold room.
    expect(four.filter((p) => !p.more).map((p) => [p.column, p.columns, p.reserve])).toEqual([[0, 2, 34], [1, 2, 34]]);
    expect(layoutDay(same(2), '2026-11-09').some((p) => p.more)).toBe(false);
  });

  it('cuts an event that runs past midnight at 24:00, and starts its second day at 00:00', () => {
    const night = instance('2026-11-09T22:00:00+01:00', '2026-11-10T02:00:00+01:00');
    expect(layoutDay([night], '2026-11-09')[0]).toMatchObject({ top: 22 * HOUR_PX, height: 2 * HOUR_PX });
    expect(layoutDay([night], '2026-11-10')[0]).toMatchObject({ top: 0, height: 2 * HOUR_PX });
  });
});

describe('blockLines', () => {
  const wants = { bottom: true, place: true, everyone: false };

  it('gives a one-hour block its title and time, and the dots go inline', () => {
    expect(blockLines(50, wants)).toMatchObject({ titleLines: 1, time: true, bottom: false, place: false });
  });

  it('shows the bottom row once the time and a title line fit', () => {
    expect(blockLines(75, wants)).toMatchObject({ titleLines: 1, time: true, bottom: true });
  });

  it('lets the title wrap over the room that is left, before the place gets a line', () => {
    expect(blockLines(100, wants)).toMatchObject({ titleLines: 3, bottom: true, place: false });
    expect(blockLines(140, wants)).toMatchObject({ titleLines: 4, place: true });
    expect(blockLines(300, wants).titleLines).toBeGreaterThan(5);
  });


  it('leaves out what is not wanted', () => {
    expect(blockLines(200, { bottom: false, place: false, everyone: false })).toMatchObject({ bottom: false, place: false, everyone: false });
  });
});

describe('earlierOn', () => {
  const at = (start: string, end: string, allDay = false) => ({ start, end, allDay });
  it('counts the timed events of the day that are over before 07:00, and where the first starts', () => {
    const early = [at('2026-11-10T05:30:00+01:00', '2026-11-10T06:15:00+01:00'), at('2026-11-10T06:00:00+01:00', '2026-11-10T06:30:00+01:00'), at('2026-11-10T09:00:00+01:00', '2026-11-10T10:00:00+01:00')];
    expect(earlierOn(early, '2026-11-10')).toEqual({ count: 2, first: 330 });
    expect(earlierOn(early, '2026-11-11').count).toBe(0);
  });
  it('leaves out an event that is still going at 07:00, and all-day items', () => {
    expect(earlierOn([at('2026-11-10T06:30:00+01:00', '2026-11-10T07:30:00+01:00'), at('2026-11-10T00:00:00+01:00', '2026-11-11T00:00:00+01:00', true)], '2026-11-10').count).toBe(0);
  });
});

describe('fitHourPx', () => {
  it('fits 07:00 to 19:00 into the room, between 44 and 52 px an hour', () => {
    expect(fitHourPx(640)).toBe(52);
    expect(fitHourPx(400)).toBe(44);
    expect(fitHourPx(1200)).toBe(52);
    expect(fitHourPx(0)).toBe(HOUR_PX);
  });
});

describe('two blocks that overlap only partly', () => {
  const t = (from: string, to: string) => instance(`2026-11-09T${from}:00+01:00`, `2026-11-09T${to}:00+01:00`);
  it('indent the later one when it starts a title and a time below the earlier one (Football under a 16:00 event)', () => {
    const placed = layoutDay([t('16:00', '17:00'), t('16:45', '18:15')], '2026-11-09');
    expect(placed.map((p) => [p.column, p.columns, p.indent])).toEqual([[0, 2, true], [1, 2, true]]);
  });
  it('keep the even columns when the later one starts too close for the earlier one to show its lines, or together', () => {
    expect(layoutDay([t('16:00', '17:00'), t('16:10', '17:30')], '2026-11-09').some((p) => p.indent)).toBe(false);
    expect(layoutDay([t('16:00', '17:00'), t('16:00', '17:30')], '2026-11-09').some((p) => p.indent)).toBe(false);
  });
  it('are not indented from three on: those cascade', () => {
    expect(layoutDay([t('16:00', '18:00'), t('16:45', '18:15'), t('17:00', '18:30')], '2026-11-09').some((p) => p.indent)).toBe(false);
  });
  it('give the earlier the whole width and the later 75 % at the right', () => {
    const A = '100%';
    expect(columnBox(0, 2, 0, true)).toEqual({ left: '4px', width: `calc(${A} - 8px)` });
    expect(columnBox(1, 2, 0, true)).toEqual({ left: `calc(${A} * 0.25 + 4px)`, width: `calc(${A} * 0.75 - 8px)` });
    expect(textPx(145, 2, 0, { column: 0 })).toBeGreaterThan(textPx(145, 2, 0, { column: 1 }));
  });
});

describe('columnBox', () => {
  const A = '100%';
  it('shares the width of two blocks evenly while each keeps 100 px, else they cascade at 60 %', () => {
    expect(columnBox(0, 2)).toEqual({ left: `calc(0 * (${A} - max(${A} * 0.5, min(${A} * 0.6, 100px))) + 4px)`, width: `calc(max(${A} * 0.5, min(${A} * 0.6, 100px)) - 4px)` });
  });

  it('is full width for one column', () => {
    expect(columnBox(0, 1)).toEqual({ left: '4px', width: `calc(${A} - 8px)` });
  });

  it('cascades three or more: each 60 % wide, every one a step further right, the latest on top', () => {
    expect(columnBox(1, 3).left).toBe(`calc(0.5 * (${A} - ${A} * 0.6) + 4px)`);
    expect(columnBox(2, 3)).toEqual({ left: `calc(1 * (${A} - ${A} * 0.6) + 4px)`, width: `calc(${A} * 0.6 - 8px)` });
  });
});

describe('a title that wraps', () => {
  const wants = { bottom: false, place: false, everyone: false };
  it('takes its second line before the time row when the block has room for one of them', () => {
    expect(blockLines(52, { ...wants, wraps: true })).toMatchObject({ titleLines: 2, time: false });
    expect(blockLines(52, wants)).toMatchObject({ titleLines: 1, time: true });
    // Room for both: nobody loses a line.
    expect(blockLines(90, { ...wants, wraps: true })).toMatchObject({ time: true });
  });
  it('is judged by the characters the block can show', () => {
    expect(titleWraps('Planning with Mila and Koos', textPx(108, 1))).toBe(true);
    expect(titleWraps('Gym', textPx(108, 1))).toBe(false);
    expect(textPx(108, 3)).toBeLessThan(textPx(108, 1));
  });
});

describe('titles stay readable when blocks overlap', () => {
  const at = (key: string, from: string, to: string) => ({ ...instance(`2026-11-09T${from}:00+01:00`, `2026-11-09T${to}:00+01:00`), key });
  const three = [at('a', '09:00', '11:00'), at('b', '09:30', '10:30'), at('c', '10:00', '10:45')];
  it('shows as many overlapping blocks as the column keeps readable, and the rest as one "+N"', () => {
    expect(visibleColumns(100)).toBe(1);
    expect(visibleColumns(140)).toBe(2);
    expect(visibleColumns(230)).toBe(3);
    // 108 px: two blocks (events a person can change always keep two places) and a "+1" for the third.
    const narrow = layoutDay(three, '2026-11-09', 108);
    expect(narrow.filter((p) => !p.more).map((p) => p.instance.key)).toEqual(['a', 'b']);
    expect(narrow.find((p) => p.more)?.more?.map((i) => i.key)).toEqual(['c']);
    expect(narrow.find((p) => p.instance.key === 'a')).toMatchObject({ columns: 2, reserve: 34 });
    // Read-only events and busy time give way first: the two the person can change stay.
    const mixed = [{ ...three[0], readOnly: true }, three[1], three[2]] as typeof three;
    const kept = layoutDay(mixed, '2026-11-09', 108);
    expect(kept.filter((p) => !p.more).map((p) => p.instance.key)).toEqual(['b', 'c']);
    expect(kept.find((p) => p.more)?.more?.map((i) => i.key)).toEqual(['a']);
    // 180 px: two blocks and a "+1" (the +N takes 34 px).
    const medium = layoutDay(three, '2026-11-09', 180);
    expect(medium.filter((p) => !p.more).map((p) => p.instance.key)).toEqual(['a', 'b']);
    expect(medium.find((p) => p.more)?.more?.map((i) => i.key)).toEqual(['c']);
  });
  it('keeps every block when the width is not known or is wide enough, and folds into a fold already there', () => {
    expect(layoutDay(three, '2026-11-09').some((p) => p.more)).toBe(false);
    expect(layoutDay(three, '2026-11-09', 400).some((p) => p.more)).toBe(false);
    const same = Array.from({ length: 4 }, (_, i) => at(`s${i}`, '15:00', '15:30'));
    const folded = layoutDay(same, '2026-11-09', 108);
    expect(folded.filter((p) => p.more)).toHaveLength(1);
    expect(folded.find((p) => p.more)?.more?.map((i) => i.key)).toEqual(['s2', 's3']);
  });
});
