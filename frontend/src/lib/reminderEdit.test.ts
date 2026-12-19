/**
 * @file reminderEdit.test.ts
 * @description The words for a trigger (the offered choices, others in plain words, for an all-day event too), which reminders the row may change, and adding, changing and removing one without touching the others.
 */
import { describe, expect, it } from 'vitest';
import type { Reminder } from '@/api/davTypes';
import { defaultWords, isEditable, triggerWords, withReminder, withTrigger, withoutReminder } from './reminderEdit';

const r = (trigger: string, id = 'a', related: Reminder['related'] = 'start'): Reminder => ({ id, trigger, related });

describe('triggerWords', () => {
  it('uses the words of the offered choices', () => {
    expect(triggerWords('-PT15M', 'start', false)).toBe('15 minutes before');
    expect(triggerWords('PT0S', 'start', false)).toBe('At the time');
    expect(triggerWords('-PT15H', 'start', true)).toBe('The day before at 09:00');
  });

  it('says what another app set, in plain words', () => {
    expect(triggerWords('-PT45M', 'start', false)).toBe('45 minutes before');
    expect(triggerWords('-PT1H30M', 'start', false)).toBe('1 hour 30 minutes before');
    expect(triggerWords('PT10M', 'start', false)).toBe('10 minutes after');
    expect(triggerWords('-PT5M', 'end', false)).toBe('5 minutes before the end');
    expect(triggerWords('2026-11-12T07:00:00Z', undefined, false)).toBe('At a set time');
  });
});

describe('isEditable', () => {
  it('is true for a relative reminder from the start only', () => {
    expect(isEditable(r('-PT15M'))).toBe(true);
    expect(isEditable(r('-PT15M', 'a', 'end'))).toBe(false);
    expect(isEditable(r('2026-11-12T07:00:00Z'))).toBe(false);
  });
});

describe('editing a list', () => {
  it('adds the first choice not yet used, or the calendar default when it is free', () => {
    expect(withReminder([], false).map((x) => x.trigger)).toEqual(['PT0S']);
    expect(withReminder([r('PT0S')], false).map((x) => x.trigger)).toEqual(['PT0S', '-PT5M']);
    expect(withReminder([], false, '-PT15M').map((x) => x.trigger)).toEqual(['-PT15M']);
    expect(withReminder([r('-PT15M')], false, '-PT15M')[1]?.trigger).toBe('PT0S');
  });

  it('changes and removes one and keeps the ids of the others', () => {
    const list = [r('-PT15M', 'x'), r('-P1D', 'y')];
    expect(withTrigger(list, 0, '-PT1H')).toEqual([r('-PT1H', 'x'), r('-P1D', 'y')]);
    expect(withoutReminder(list, 0)).toEqual([r('-P1D', 'y')]);
  });
});

describe('defaultWords', () => {
  it('names the default for the kind of event, None when there is none', () => {
    expect(defaultWords({ alarmTimed: '-PT15M', alarmDay: '' }, false)).toBe('15 minutes before');
    expect(defaultWords({ alarmTimed: '-PT15M', alarmDay: '' }, true)).toBe('None');
    expect(defaultWords(undefined, false)).toBe('None');
  });
});
