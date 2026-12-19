/**
 * @file moveMath.test.ts
 * @description The arithmetic of moving and resizing a block: snapping to 15 minutes, the drop keeping the grab offset and staying inside the day, the end of a resize going by the distance moved (never under 15 minutes, never past midnight), the fields a move or resize turns into across days and at midnight, which blocks may be dragged, and the preview of a block at its proposal.
 */
import { describe, expect, it } from 'vitest';
import { buildH3Range, h3Collections, H3_DEFAULT_PEOPLE } from '@/api/fixtures/h3Week';
import type { CalCollection, Instance } from '@/api/davTypes';
import { fieldsOf } from './eventEdit';
import { HOUR_PX } from './layout';
import { daySpan, dropStart, freeStart, isBlockEditable, lengthenedFields, movedFields, normalize, partOn, resizedEnd, resizedFields, resizedStart, resizedStartFields, shiftedFields, snapMinutes, steppedEnd, withPreview } from './moveMath';

const week = buildH3Range(H3_DEFAULT_PEOPLE);
const collections = h3Collections(H3_DEFAULT_PEOPLE);
const football = week.instances.find((i) => i.summary === 'Football') as Instance;
const timed = (over: Partial<Instance> = {}): Instance => ({ ...football, ...over });
const objectOf = (instance: Instance) => week.objects.find((o) => o.id === instance.object);
const collectionOf = (instance: Instance) => collections.find((c) => c.id === instance.collection);
const px = (minutes: number) => (minutes / 60) * HOUR_PX;

describe('snapping', () => {
  it('rounds to the nearest 15 minutes', () => {
    expect([0, 7, 8, 22, 23, 52].map(snapMinutes)).toEqual([0, 0, 15, 15, 30, 45]);
  });
});

describe('the day a block sits in', () => {
  it('is the day and the minutes of a block within one day, and midnight counts as 24:00', () => {
    expect(daySpan(football)).toEqual({ day: '2026-11-11', from: 16 * 60 + 45, to: 18 * 60 + 15 });
    expect(daySpan(timed({ start: '2026-11-11T23:00:00+01:00', end: '2026-11-12T00:00:00+01:00' }))).toEqual({ day: '2026-11-11', from: 1380, to: 1440 });
  });
  it('is nothing for an all-day block, and runs past 24:00 for one that goes over midnight', () => {
    expect(daySpan(timed({ allDay: true }))).toBeNull();
    expect(daySpan(timed({ start: '2026-11-11T22:00:00+01:00', end: '2026-11-12T06:00:00+01:00' }))).toEqual({ day: '2026-11-11', from: 1320, to: 1800 });
  });
  it('has a part on each day it covers', () => {
    const span = { day: '2026-11-11', from: 1320, to: 1800 };
    expect(partOn(span, '2026-11-10')).toBeNull();
    expect(partOn(span, '2026-11-11')).toEqual({ from: 1320, to: 1440 });
    expect(partOn(span, '2026-11-12')).toEqual({ from: 0, to: 360 });
    expect(partOn(span, '2026-11-13')).toBeNull();
    expect(partOn({ day: '2026-11-11', from: 600, to: 1440 }, '2026-11-12')).toBeNull();
  });
  it('turns minutes past or before midnight into a day and a time', () => {
    expect(normalize('2026-11-11', 1500)).toEqual({ day: '2026-11-12', minutes: 60 });
    expect(normalize('2026-11-11', -60)).toEqual({ day: '2026-11-10', minutes: 1380 });
  });
});

describe('dropping a block', () => {
  it('lands where the pointer is, snapped, less the point that was grabbed', () => {
    // Pointer at 10:00 in the column, grabbed 30 minutes below the block's top: the block starts at 09:30.
    expect(dropStart(px(600), px(30), 60)).toBe(570);
    // Grabbed by the top: the top is under the pointer.
    expect(dropStart(px(600), 0, 60)).toBe(600);
    // Snapped: 10:07 is 10:00, 10:08 is 10:15.
    expect(dropStart(px(607), 0, 60)).toBe(600);
    expect(dropStart(px(608), 0, 60)).toBe(615);
  });
  it('stays inside the day: not before midnight, and not so late that the block runs past it', () => {
    expect(dropStart(-40, 0, 60)).toBe(0);
    expect(dropStart(px(1430), 0, 60)).toBe(1380);
    expect(dropStart(px(1430), 0, 50)).toBe(1380);
  });
});

describe('resizing the bottom edge', () => {
  it('adds the distance the pointer moved to the end, snapped', () => {
    expect(resizedEnd(600, 660, px(30))).toBe(690);
    expect(resizedEnd(600, 660, px(7))).toBe(660);
    expect(resizedEnd(600, 660, px(8))).toBe(675);
  });
  it('is never shorter than 15 minutes and never past midnight', () => {
    expect(resizedEnd(600, 660, -px(500))).toBe(615);
    expect(resizedEnd(1380, 1410, px(500))).toBe(1440);
  });
  it('goes on to a later day when the pointer moved to a column on the right, and stays within the last day of the end otherwise', () => {
    expect(resizedEnd(1320, 1800, px(1500))).toBe(2880);
    expect(resizedEnd(600, 660, 0, 1)).toBe(2100);
    expect(resizedEnd(0, 1500, 0, -1)).toBe(60);
  });
  it('steps by 15 minutes with the arrow keys within the same limits', () => {
    expect(steppedEnd(600, 660, 1)).toBe(675);
    expect(steppedEnd(600, 660, -1)).toBe(645);
    expect(steppedEnd(600, 615, -1)).toBe(615);
    expect(steppedEnd(1380, 1440, 1)).toBe(1440);
  });
});

describe('resizing the top edge', () => {
  it('moves the start by the distance and the days, never past 15 minutes before the end or above its day', () => {
    expect(resizedStart(600, 660, px(30))).toBe(630);
    expect(resizedStart(600, 660, px(500))).toBe(645);
    expect(resizedStart(600, 660, -px(900))).toBe(0);
    expect(resizedStart(600, 3000, 0, -1)).toBe(-840);
    expect(freeStart(px(60), px(30))).toBe(30);
  });
});

describe('the fields a move or resize writes', () => {
  const base = fieldsOf(football);
  const span = { day: '2026-11-11', from: 1005, to: 1095 };
  it('moves to another day and time and keeps the length', () => {
    expect(movedFields(base, span, '2026-11-13', 9 * 60)).toMatchObject({ day: '2026-11-13', endDay: '2026-11-13', start: '09:00', end: '10:30' });
  });
  it('ends at midnight of the next day when the block reaches the end of the day', () => {
    expect(movedFields(base, span, '2026-11-13', 1350)).toMatchObject({ day: '2026-11-13', endDay: '2026-11-14', start: '22:30', end: '00:00' });
  });
  it('moves a block over midnight and keeps its length', () => {
    expect(movedFields(base, { day: '2026-11-11', from: 1320, to: 1800 }, '2026-11-13', 1380)).toMatchObject({ day: '2026-11-13', endDay: '2026-11-14', start: '23:00', end: '07:00' });
    expect(movedFields(base, { day: '2026-11-11', from: 1320, to: 1800 }, '2026-11-13', -120)).toMatchObject({ day: '2026-11-12', endDay: '2026-11-13', start: '22:00', end: '06:00' });
  });
  it('resizes the start across days, keeping the end', () => {
    expect(resizedStartFields(base, 600)).toMatchObject({ day: '2026-11-11', endDay: '2026-11-11', start: '10:00', end: '18:15' });
    expect(resizedStartFields(base, -60)).toMatchObject({ day: '2026-11-10', start: '23:00', end: '18:15', endDay: '2026-11-11' });
  });
  it('shifts by whole days and lengthens an all-day end, keeping at least one day', () => {
    const allDay = { ...base, start: '', end: '', day: '2026-11-11', endDay: '2026-11-13' };
    expect(shiftedFields(allDay, 2)).toMatchObject({ day: '2026-11-13', endDay: '2026-11-15', start: '' });
    expect(lengthenedFields(allDay, 1).endDay).toBe('2026-11-14');
    expect(lengthenedFields(allDay, -5).endDay).toBe('2026-11-12');
  });
  it('resizes the end only, at midnight too', () => {
    expect(resizedFields(base, 19 * 60)).toMatchObject({ day: '2026-11-11', endDay: '2026-11-11', start: '16:45', end: '19:00' });
    expect(resizedFields(base, 1440)).toMatchObject({ endDay: '2026-11-12', end: '00:00' });
    expect(resizedFields(base, 1440 + 360)).toMatchObject({ endDay: '2026-11-12', end: '06:00' });
  });
});

describe('which blocks may be dragged', () => {
  it('allows a timed event this person may write', () => {
    expect(isBlockEditable(football, objectOf(football), collectionOf(football))).toBe(true);
  });
  it('allows all-day events and events over midnight', () => {
    const object = objectOf(football);
    const collection = collectionOf(football) as CalCollection;
    expect(isBlockEditable(timed({ allDay: true }), object, collection)).toBe(true);
    expect(isBlockEditable(timed({ end: '2026-11-12T08:00:00+01:00' }), object, collection)).toBe(true);
  });
  it('refuses read-only events, events below the level that allows writing, and read-only calendars', () => {
    const object = objectOf(football);
    const collection = collectionOf(football) as CalCollection;
    expect(isBlockEditable(timed({ readOnly: true }), object, collection)).toBe(false);
    expect(isBlockEditable(timed({ level: 'titles' }), object, collection)).toBe(false);
    expect(isBlockEditable(football, object && { ...object, readOnly: true }, collection)).toBe(false);
    expect(isBlockEditable(football, object, { ...collection, readOnly: true })).toBe(false);
  });
  it('refuses computed calendars and a create still waiting', () => {
    const object = objectOf(football);
    const collection = collectionOf(football) as CalCollection;
    expect(isBlockEditable(football, object, { ...collection, computed: 'meals' })).toBe(false);
    expect(isBlockEditable(timed({ object: 'tmp-abc123' }), object, collection)).toBe(false);
    expect(isBlockEditable(football, undefined, collection)).toBe(false);
    expect(isBlockEditable(football, object, undefined)).toBe(false);
  });
});

describe('the preview', () => {
  it('places one block at its proposal, keeping the offset of its own times', () => {
    const shown = withPreview([football], { key: football.key, day: '2026-11-13', from: 540, to: 630 });
    expect(shown[0]).toMatchObject({ start: '2026-11-13T09:00:00+01:00', end: '2026-11-13T10:30:00+01:00' });
    expect(withPreview([football], { key: football.key, day: '2026-11-13', from: 1350, to: 1440 })[0]?.end).toBe('2026-11-14T00:00:00+01:00');
  });
  it('leaves the instances as they are without one, and the others when it names another', () => {
    const list = [football];
    expect(withPreview(list, null)).toBe(list);
    expect(withPreview(list, { key: 'other', day: '2026-11-13', from: 0, to: 15 })[0]).toEqual(football);
  });
});
