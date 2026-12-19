/**
 * @file monthChips.test.ts
 * @description Month cell priorities: meetings before chores, handoffs combined, chips as many as the lines hold; the day's count is its events, not its care handoffs.
 */
import { describe, expect, it } from 'vitest';
import type { CalCollection, Instance } from '@/api/davTypes';
import { eventCount, eventWords, monthItems } from './monthChips';

const col = (id: string, extra: Partial<CalCollection>): [string, CalCollection] => [id, { id, owner: '', work: false, family: false, ...extra } as CalCollection];
const collections = new Map([col('mine', { owner: 'me' }), col('fam', { family: true }), col('job', { work: true, owner: 'me' })]);
const ev = (key: string, collection: string, start: string, extra: Partial<Instance> = {}): Instance => ({ key, collection, start: `2026-11-10T${start}:00+01:00`, end: `2026-11-10T${start}:00+01:00`, allDay: false, summary: key, ...extra }) as Instance;

describe('monthItems', () => {
  it('ranks own and work timed events before the family ones and all-day', () => {
    const items = monthItems([ev('bins', 'fam', '07:00'), ev('day', 'mine', '00:00', { allDay: true }), ev('standup', 'job', '09:00'), ev('dentist', 'mine', '15:00')], collections, 'me', 10);
    expect(items.all.map((i) => i.key)).toEqual(['standup', 'dentist', 'day', 'bins']);
  });
  it('keeps handoffs off the chips: they are listed apart and in the popover', () => {
    const h = (key: string) => ev(key, 'fam', '08:00', { handoff: 'drop' });
    const items = monthItems([h('a'), h('b'), h('c'), ev('meet', 'job', '10:00')], collections, 'me', 10);
    expect(items.chips.map((c) => c.instance.key)).toEqual(['meet']);
    expect(items.handoffs.map((i) => i.key)).toEqual(['a', 'b', 'c']);
    expect(items.all.map((i) => i.key)).toEqual(['meet', 'a', 'b', 'c']);
    expect(items.more).toBe(0);
  });
  it('shows as many chips as fit and counts the rest', () => {
    const list = ['a', 'b', 'c', 'd', 'e'].map((k, i) => ev(k, 'job', `0${i + 1}`));
    expect(monthItems(list, collections, 'me', 3)).toMatchObject({ more: 3 });
    expect(monthItems(list, collections, 'me', 3).chips).toHaveLength(2);
    expect(monthItems(list, collections, 'me', 5).more).toBe(0);
  });
});

describe('the day\'s count', () => {
  it('counts the events and leaves the care handoffs out', () => {
    const day = [ev('a', 'mine', '09:00'), ev('drop', 'fam', '08:00', { handoff: 'drop' }), ev('b', 'job', '10:00'), ev('pick', 'fam', '15:00', { handoff: 'pick' })];
    expect(eventCount(day)).toBe(2);
    expect(eventCount(day.filter((i) => i.handoff))).toBe(0);
    expect(eventCount([])).toBe(0);
  });
  it('says it in words', () => {
    expect(eventWords(1)).toBe('1 event');
    expect(eventWords(3)).toBe('3 events');
  });
});
