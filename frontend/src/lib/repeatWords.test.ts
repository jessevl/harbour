/**
 * @file repeatWords.test.ts
 * @description A repeat rule in words: the plain repeats, an interval, the nth weekday, and the end by count or date.
 */
import { describe, expect, it } from 'vitest';
import { describeRepeat } from './repeatWords';

describe('describeRepeat', () => {
  it('says the plain repeats', () => {
    expect(describeRepeat('FREQ=WEEKLY;BYDAY=WE')).toBe('Every Wednesday');
    expect(describeRepeat('FREQ=DAILY')).toBe('Every day');
    expect(describeRepeat('FREQ=WEEKLY;INTERVAL=2;BYDAY=MO')).toBe('Every 2 weeks on Monday');
    expect(describeRepeat('FREQ=MONTHLY')).toBe('Every month');
  });
  it('names the common sets of days and lists the others', () => {
    expect(describeRepeat('FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR')).toBe('Every weekday');
    expect(describeRepeat('FREQ=WEEKLY;BYDAY=FR,TH,WE,TU,MO')).toBe('Every weekday');
    expect(describeRepeat('FREQ=WEEKLY;BYDAY=SA,SU')).toBe('Every weekend');
    expect(describeRepeat('FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR,SA,SU')).toBe('Every day');
    expect(describeRepeat('FREQ=WEEKLY;BYDAY=MO,WE,FR')).toBe('Every Monday, Wednesday and Friday');
    expect(describeRepeat('FREQ=WEEKLY;BYDAY=TU,TH')).toBe('Every Tuesday and Thursday');
    expect(describeRepeat('FREQ=WEEKLY;INTERVAL=2;BYDAY=MO,TU,WE,TH,FR')).toBe('Every 2 weeks, on weekdays');
    expect(describeRepeat('FREQ=WEEKLY;INTERVAL=2;BYDAY=MO,TH')).toBe('Every 2 weeks on Monday and Thursday');
    expect(describeRepeat('FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR;COUNT=5')).toBe('Every weekday, 5 times');
  });
  it('says the nth weekday and the end', () => {
    expect(describeRepeat('FREQ=MONTHLY;BYDAY=2TU')).toBe('Every month on the second Tuesday');
    expect(describeRepeat('FREQ=MONTHLY;BYDAY=-1FR')).toBe('Every month on the last Friday');
    expect(describeRepeat('FREQ=DAILY;COUNT=10')).toBe('Every day, 10 times');
    expect(describeRepeat('FREQ=YEARLY;UNTIL=20301231')).toBe('Every year, until 31 Dec 2030');
  });
});
