/**
 * @file phoneLine.test.ts
 * @description What the phone sheet keeps of a line typed word by word: "tue" and then "15:30" is Tuesday at 15:30, not today at 15:30.
 */
import { describe, expect, it } from 'vitest';
import { parseEntry } from '@/lib/when';
import { absorb, NOTHING } from './phoneLine';

const ctx = { tz: 'Europe/Amsterdam', now: '2026-11-09T07:42:00+01:00', author: 'jelle', people: [], places: [] };
const hear = (...lines: string[]) => lines.reduce((heard, line) => absorb(heard, parseEntry(line, ctx), ctx.tz), NOTHING);

describe('absorb', () => {
  it('keeps the day heard first when the time comes later on its own', () => {
    const heard = hear('Dentist tue', 'Dentist 15:30');
    expect(heard.day).toBe('2026-11-10');
    expect(heard.allDay).toBe(false);
    expect(heard.range).toEqual({ from: 15 * 60 + 30, to: 16 * 60 + 30 });
  });
  it('keeps the time heard first when the day comes later', () => {
    const heard = hear('Dentist 15:30', 'Dentist tue');
    expect(heard.day).toBe('2026-11-10');
    expect(heard.allDay).toBe(false);
    expect(heard.range).toEqual({ from: 15 * 60 + 30, to: 16 * 60 + 30 });
  });
  it('takes a day alone as all day, and a new day as a change of day', () => {
    expect(hear('Dentist tue').allDay).toBe(true);
    expect(hear('Dentist tue', 'Dentist wed').day).toBe('2026-11-11');
  });
});
