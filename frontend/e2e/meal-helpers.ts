/**
 * @file meal-helpers.ts
 * @description Dinners of the seeded week as the Today specs need them: read, set and put back through the meals record API as Jelle, so a spec starts from the dinners it names whatever an earlier spec left (the calendar spec fills Saturday) and leaves the week as it found it.
 */
import { expect, type APIRequestContext } from '@playwright/test';
import { adminToken } from './test-config';

export interface MealRow {
  id: string;
  date: string;
  dish: string;
  cook: string;
  verb: string;
  anyone: boolean;
  noCooking: boolean;
  reason: string;
}

/** The fields a dinner is written with. */
export type MealFields = Partial<Omit<MealRow, 'id'>> & { date: string };

async function headers(request: APIRequestContext) {
  return { Authorization: await adminToken(request) };
}

/** Every dinner, with its day as `YYYY-MM-DD`. */
export async function listMeals(request: APIRequestContext): Promise<MealRow[]> {
  const response = await request.get('/api/collections/meals/records?perPage=500', { headers: await headers(request) });
  expect(response.ok()).toBe(true);
  const body: { items: MealRow[] } = await response.json();
  return body.items.map((meal) => ({ ...meal, date: meal.date.slice(0, 10) }));
}

/** Makes `date` have exactly this dinner (or none, for null). */
export async function setMeal(request: APIRequestContext, date: string, fields: MealFields | null): Promise<void> {
  const auth = await headers(request);
  for (const meal of (await listMeals(request)).filter((m) => m.date === date)) {
    expect((await request.delete(`/api/collections/meals/records/${meal.id}`, { headers: auth })).status()).toBe(204);
  }
  if (fields) expect((await request.post('/api/collections/meals/records', { headers: auth, data: { verb: 'cooks', ...fields } })).ok()).toBe(true);
}

/** Puts the days back as `before` (a `listMeals` taken earlier) had them. */
export async function restoreMeals(request: APIRequestContext, before: readonly MealRow[], dates: readonly string[]): Promise<void> {
  for (const date of dates) {
    const kept = before.find((m) => m.date === date);
    await setMeal(request, date, kept ? { date, dish: kept.dish, cook: kept.cook, verb: kept.verb, anyone: kept.anyone, noCooking: kept.noCooking, reason: kept.reason } : null);
  }
}
