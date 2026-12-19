/**
 * @file weekAround.test.ts
 * @description The weeks either side joined for the tablet's sliding week: each instance, object, dinner, birthday and holiday once (an event over the weekend is in both weeks), the window from the first week's start to the last week's end, and a week not seen yet left out.
 */
import { describe, expect, it } from 'vitest';
import type { RangeAnswer } from '@/api/davTypes';
import { buildH3Range, H3_DEFAULT_PEOPLE } from '@/api/fixtures/h3Week';
import { joinWeeks } from './weekAround';

const base = buildH3Range(H3_DEFAULT_PEOPLE);
const week = (from: string, to: string, keys: string[]): RangeAnswer => ({
  ...base,
  from,
  to,
  instances: keys.map((key) => ({ ...(base.instances[0] as RangeAnswer['instances'][number]), key })),
  objects: keys.map((key) => ({ ...(base.objects[0] as RangeAnswer['objects'][number]), id: `o-${key}` })),
  meals: [],
  birthdays: [],
  holidays: [{ date: from, name: 'Day', note: '' } as NonNullable<RangeAnswer['holidays']>[number]],
});

describe('joinWeeks', () => {
  it('joins the three weeks with each item once', () => {
    const joined = joinWeeks(week('2026-11-02', '2026-11-09', ['a', 'weekend']), week('2026-11-09', '2026-11-16', ['weekend', 'b']), week('2026-11-16', '2026-11-23', ['c']));
    expect(joined.from).toBe('2026-11-02');
    expect(joined.to).toBe('2026-11-23');
    expect(joined.instances.map((i) => i.key)).toEqual(['a', 'weekend', 'b', 'c']);
    expect(joined.objects.map((o) => o.id)).toEqual(['o-a', 'o-weekend', 'o-b', 'o-c']);
    expect(joined.holidays?.map((h) => h.date)).toEqual(['2026-11-02', '2026-11-09', '2026-11-16']);
  });
  it('leaves out a week the session has not seen', () => {
    const joined = joinWeeks(null, week('2026-11-09', '2026-11-16', ['b']), null);
    expect(joined.from).toBe('2026-11-09');
    expect(joined.to).toBe('2026-11-16');
    expect(joined.instances.map((i) => i.key)).toEqual(['b']);
  });
});
