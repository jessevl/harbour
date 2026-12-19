/**
 * @file rruleEdit.test.ts
 * @description Reading and building a repeat rule: intervals, weekdays, the nth weekday, the end by date and by count, UNTIL in the event's zone, and rules the panel leaves alone.
 */
import { describe, expect, it } from 'vitest';
import { buildRule, freshRule, isLastWeekday, nthOf, parseRule, untilValue, weekdayOf, type RepeatRule } from './rruleEdit';

const AMS = 'Europe/Amsterdam';
const ctx = { day: '2026-11-11', allDay: false, tzid: AMS };

function rule(text: string): RepeatRule {
  const parsed = parseRule(text, AMS);
  if (parsed.kind !== 'rule') throw new Error(`not a rule: ${text}`);
  return parsed.rule;
}

describe('the day', () => {
  it('knows its weekday and which one of the month it is', () => {
    expect(weekdayOf('2026-11-11')).toBe('WE');
    expect(weekdayOf('2026-11-15')).toBe('SU');
    expect(nthOf('2026-11-11')).toBe(2);
    expect(nthOf('2026-11-30')).toBe(5);
    expect(isLastWeekday('2026-11-25')).toBe(true);
    expect(isLastWeekday('2026-11-18')).toBe(false);
  });
});

describe('parseRule', () => {
  it('reads none, intervals and weekdays', () => {
    expect(parseRule('', AMS)).toEqual({ kind: 'none' });
    expect(rule('FREQ=WEEKLY;INTERVAL=2;BYDAY=WE,MO')).toMatchObject({ freq: 'WEEKLY', interval: 2, weekdays: ['MO', 'WE'], end: { kind: 'never' } });
    expect(rule('FREQ=DAILY')).toMatchObject({ freq: 'DAILY', interval: 1 });
  });
  it('reads the nth weekday of a month', () => {
    expect(rule('FREQ=MONTHLY;BYDAY=2TU').monthly).toEqual({ kind: 'weekday', n: 2 });
    expect(rule('FREQ=MONTHLY;BYDAY=-1FR').monthly).toEqual({ kind: 'weekday', n: -1 });
    expect(rule('FREQ=MONTHLY;BYMONTHDAY=14').monthly).toEqual({ kind: 'day' });
  });
  it('reads a count and an UNTIL, a UTC one in the event zone', () => {
    expect(rule('FREQ=DAILY;COUNT=10').end).toEqual({ kind: 'count', count: 10 });
    expect(rule('FREQ=DAILY;UNTIL=20261231').end).toEqual({ kind: 'until', day: '2026-12-31' });
    expect(rule('FREQ=DAILY;UNTIL=20261231T225959Z').end).toEqual({ kind: 'until', day: '2026-12-31' });
    expect(rule('FREQ=DAILY;UNTIL=20261231T230000Z').end).toEqual({ kind: 'until', day: '2027-01-01' });
  });
  it('leaves what it cannot show alone', () => {
    for (const text of ['FREQ=HOURLY', 'FREQ=MONTHLY;BYDAY=MO,TU,WE,TH,FR;BYSETPOS=-1', 'FREQ=YEARLY;BYYEARDAY=100', 'FREQ=MONTHLY;BYMONTHDAY=1,15', 'FREQ=DAILY;COUNT=3;UNTIL=20261231', 'FREQ=WEEKLY;BYDAY=1MO', 'nonsense']) {
      expect(parseRule(text, AMS)).toEqual({ kind: 'other' });
    }
  });
});

describe('buildRule', () => {
  it('writes none as an empty value', () => {
    expect(buildRule(null, ctx)).toBe('');
  });
  it('writes the rules the entry line wrote', () => {
    expect(buildRule(freshRule('WEEKLY', '2026-11-11'), ctx)).toBe('FREQ=WEEKLY;BYDAY=WE');
    expect(buildRule(freshRule('DAILY', '2026-11-11'), ctx)).toBe('FREQ=DAILY');
    expect(buildRule(freshRule('MONTHLY', '2026-11-11'), ctx)).toBe('FREQ=MONTHLY');
    expect(buildRule(freshRule('YEARLY', '2026-11-11'), ctx)).toBe('FREQ=YEARLY');
  });
  it('writes an interval, weekdays in week order and the nth weekday of the day', () => {
    expect(buildRule({ ...freshRule('WEEKLY', '2026-11-11'), interval: 2, weekdays: ['FR', 'MO'] }, ctx)).toBe('FREQ=WEEKLY;INTERVAL=2;BYDAY=MO,FR');
    expect(buildRule({ ...freshRule('WEEKLY', '2026-11-11'), weekdays: [] }, ctx)).toBe('FREQ=WEEKLY;BYDAY=WE');
    expect(buildRule({ ...freshRule('MONTHLY', '2026-11-11'), monthly: { kind: 'weekday', n: 2 } }, ctx)).toBe('FREQ=MONTHLY;BYDAY=2WE');
    expect(buildRule({ ...freshRule('MONTHLY', '2026-11-25'), monthly: { kind: 'weekday', n: -1 } }, { ...ctx, day: '2026-11-25' })).toBe('FREQ=MONTHLY;BYDAY=-1WE');
  });
  it('ends by count, or by UNTIL in the form of the start', () => {
    expect(buildRule({ ...freshRule('DAILY', '2026-11-11'), end: { kind: 'count', count: 5 } }, ctx)).toBe('FREQ=DAILY;COUNT=5');
    expect(buildRule({ ...freshRule('DAILY', '2026-11-11'), end: { kind: 'until', day: '2026-12-31' } }, ctx)).toBe('FREQ=DAILY;UNTIL=20261231T225959Z');
    expect(buildRule({ ...freshRule('DAILY', '2026-07-01'), end: { kind: 'until', day: '2026-07-31' } }, { ...ctx, day: '2026-07-01' })).toBe('FREQ=DAILY;UNTIL=20260731T215959Z');
    expect(buildRule({ ...freshRule('DAILY', '2026-11-11'), end: { kind: 'until', day: '2026-12-31' } }, { ...ctx, allDay: true })).toBe('FREQ=DAILY;UNTIL=20261231');
  });
  it('never ends before the series starts', () => {
    expect(untilValue('2026-11-11', { allDay: true, tzid: AMS })).toBe('20261111');
    expect(buildRule({ ...freshRule('DAILY', '2026-11-11'), end: { kind: 'until', day: '2026-01-01' } }, { ...ctx, allDay: true })).toBe('FREQ=DAILY;UNTIL=20261111');
  });
  it('reads back what it wrote', () => {
    for (const text of ['FREQ=WEEKLY;INTERVAL=3;BYDAY=MO,WE,FR;COUNT=12', 'FREQ=MONTHLY;BYDAY=-1WE;UNTIL=20271231T225959Z', 'FREQ=YEARLY;INTERVAL=2']) {
      expect(buildRule(rule(text), { ...ctx, day: '2026-11-25' })).toBe(text);
    }
  });
});
