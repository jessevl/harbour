/**
 * @file mealDays.test.ts
 * @description The week a recipe can go to: what each evening holds, and the first free one.
 */
import { describe, expect, it } from 'vitest';
import type { Meal } from '@/api/davTypes';
import { firstFreeDay, mealDays } from './mealDays';

const meal = (date: string, over: Partial<Meal> = {}): Meal => ({ id: date, date, dish: '', cook: '', verb: 'cooks', anyone: false, noCooking: false, reason: '', ...over });

describe('mealDays', () => {
  it('lists seven evenings from today with what they hold', () => {
    const days = mealDays('2026-11-09', [meal('2026-11-09', { dish: 'Pasta' }), meal('2026-11-10', { noCooking: true }), meal('2026-11-11', { anyone: true }), meal('2026-11-30', { dish: 'Later' })]);
    expect(days.map((d) => d.date)).toEqual(['2026-11-09', '2026-11-10', '2026-11-11', '2026-11-12', '2026-11-13', '2026-11-14', '2026-11-15']);
    expect(days.slice(0, 4).map((d) => d.planned)).toEqual(['Pasta', 'No cooking', 'Anyone', '']);
    expect(firstFreeDay(days, '2026-11-09')).toBe('2026-11-12');
  });
  it('falls back to today when the week is full', () => {
    const full = Array.from({ length: 7 }, (_, i) => meal(`2026-11-0${i + 1}`, { dish: 'X' }));
    expect(firstFreeDay(mealDays('2026-11-01', full), '2026-11-01')).toBe('2026-11-01');
  });
});
