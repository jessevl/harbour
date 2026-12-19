/**
 * @file care-helpers.ts
 * @description Steps the care specs share: the care API calls the specs use to read and to put things back.
 */
import { expect, type APIRequestContext, type Locator, type Page } from '@playwright/test';
import { TEST_USER, tokenFor } from './test-config';

export async function get<T>(request: APIRequestContext, path: string, who: { email: string; password: string } = TEST_USER): Promise<T> {
  const response = await request.get(path, { headers: { Authorization: await tokenFor(request, who) } });
  expect(response.ok(), `GET ${path}`).toBe(true);
  return (await response.json()) as T;
}

export async function send(request: APIRequestContext, method: 'POST' | 'DELETE', path: string, data?: unknown, who: { email: string; password: string } = TEST_USER) {
  const headers = { Authorization: await tokenFor(request, who) };
  const response = method === 'POST' ? await request.post(path, { headers, data: data ?? {} }) : await request.delete(path, { headers });
  expect(response.ok(), `${method} ${path}`).toBe(true);
  return response;
}

interface DayBlock {
  override: string | null;
  reason: string | null;
  child: string;
}

/** Removes the one-off changes of a day (covers, sick days) so the seed is back. */
export async function clearOverrides(request: APIRequestContext, date: string, reasons: string[]): Promise<void> {
  const day = await get<{ blocks: DayBlock[] }>(request, `/api/care/day?date=${date}`);
  const ids = new Set(day.blocks.filter((b) => b.override && b.reason && reasons.includes(b.reason)).map((b) => b.override as string));
  for (const id of ids) await send(request, 'DELETE', `/api/care/overrides/${id}`).catch(() => undefined);
}

/** Where the care plan's forms show: a dialog, a sheet on a phone (Settings › Care plan has no side panel). */
export function formHost(page: Page, name: string): Locator {
  return page.getByRole('dialog', { name });
}

/** The form has gone with its dialog. */
export async function expectFormClosed(host: Locator): Promise<void> {
  await expect(host).toHaveCount(0);
}
