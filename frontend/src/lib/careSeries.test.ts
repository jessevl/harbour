/**
 * @file careSeries.test.ts
 * @description The plan's care as series: rules grouped by series with drafts, the words of a row ("Mon to Thu, full days · from 1 Sep"), the day a change starts by default (the next day the care runs), and the requests a changed series turns into (a weekday dropped is deleted from the date, one kept is changed from the date, one added is created).
 */
import { describe, expect, it } from 'vitest';
import type { PlanRule, RuleDraft } from '@/api/careTypes';
import { choicesFromSeries, groupSeries, isWhole, nextRunDay, seriesChange, seriesWhen } from './careSeries';

const rule = (weekday: number, extra: Partial<PlanRule> = {}): PlanRule => ({
  id: `r${weekday}`, series: 's1', child: 'nina', weekday, kind: 'day', place: 'berkhof', halves: ['am', 'pm'], from: '08:00', to: '18:00', weeks: 'every', start: '2026-09-01', end: null, termOnly: true,
  drop: { time: '07:55', by: 'mila' }, pick: { time: '18:00', by: 'jelle', minutes: 20 }, follows: false, draft: false, ...extra,
});
const monToThu = [1, 2, 3, 4].map((d) => rule(d));
const series = groupSeries(monToThu, [])[0] ?? { series: '', child: '', draft: false, rules: [] };

describe('care series', () => {
  it('groups rules by series and keeps drafts apart', () => {
    const list = groupSeries([...monToThu, rule(5, { id: 'x', series: 's2', child: 'tim', halves: ['pm'] })], [rule(1, { id: 'd', series: 's3', draft: true })]);
    expect(list.map((s) => [s.series, s.rules.length, s.draft])).toEqual([['s1', 4, false], ['s2', 1, false], ['s3', 1, true]]);
  });

  it('says when and how, and what is not running yet', () => {
    expect(seriesWhen(series)).toBe('Mon to Thu, full days · from 1 Sep');
    expect(seriesWhen(groupSeries([rule(5, { halves: ['pm'], end: '2027-07-09', weeks: 'A' })], [])[0] ?? series)).toBe('Fri, afternoons · from 1 Sep · until 9 Jul · week A');
    expect(isWhole(series, '2026-11-04')).toBe(false);
    expect(isWhole(series, '2026-08-01')).toBe(true);
  });

  it('starts a change on the next day the care runs', () => {
    expect(nextRunDay(series, '2026-11-06')).toBe('2026-11-09'); // a Friday: Monday
    expect(nextRunDay(series, '2026-11-02')).toBe('2026-11-03');
    expect(nextRunDay(series, '2026-08-01')).toBe('2026-09-01'); // not started: its first day
  });

  it('fills the choices from the rules, with the length of each handoff', () => {
    const { choices, changes } = choicesFromSeries(series, '2026-11-09');
    expect(choices).toMatchObject({ child: 'nina', kind: 'day', place: 'berkhof', start: '2026-11-09', end: '' });
    expect(choices.picks).toHaveLength(8);
    expect(changes[1]).toEqual({ dropBy: 'mila', dropTime: '07:55', dropMinutes: 15, pickBy: 'jelle', pickTime: '18:00', pickMinutes: 20 });
  });

  it('turns Mon to Thu into Mon to Wed from a date: Thursday ends, the others change from the date', () => {
    const draft = (weekday: number): RuleDraft => ({ child: 'nina', weekday, kind: 'day', place: 'berkhof', halves: ['am', 'pm'], from: '08:00', to: '18:00', weeks: 'every', start: '2026-11-09', end: null, termOnly: true, drop: null, pick: null });
    const change = seriesChange(series, [1, 2, 3].map(draft), '2026-11-09');
    expect(change.remove).toEqual(['r4']);
    expect(change.patch.map((p) => p.id)).toEqual(['r1', 'r2', 'r3']);
    expect(change.patch[0]?.body).toMatchObject({ fromDate: '2026-11-09', halves: ['am', 'pm'], from: '08:00' });
    expect(change.patch[0]?.body).not.toHaveProperty('start');
    expect(change.create).toEqual([]);
    expect(seriesChange(series, [1, 5].map(draft), '').create.map((r) => r.weekday)).toEqual([5]);
    expect(seriesChange(series, [1].map(draft), '').patch[0]?.body).toMatchObject({ start: '2026-11-09' });
  });
});
