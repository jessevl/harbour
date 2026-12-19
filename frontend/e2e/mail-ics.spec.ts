/**
 * @file mail-ics.spec.ts
 * @description A calendar file that came with a mail: the school-year letter is one finding that lists the file's events not yet over; nothing is in the calendar until the person ticks and presses Add; the picked events land in the Family calendar and Undo takes them out again. The seed is put back.
 */
import { expect, test, type APIRequestContext } from '@playwright/test';
import { finding, openMail, openThread } from './mail-open';
import { adminToken } from './test-config';

test.describe.configure({ mode: 'serial' });
test.use({ viewport: { width: 1440, height: 920 } });

const WEEK = '/api/calendar/range?from=2026-11-23&to=2026-11-30&tz=Europe/Amsterdam';

async function summaries(request: APIRequestContext): Promise<string[]> {
  const res = await request.get(WEEK, { headers: { Authorization: await adminToken(request) } });
  const body: { instances: Array<{ summary: string }> } = await res.json();
  return body.instances.map((i) => i.summary);
}

test('the school-year file offers its events, adds only the picked ones, and Undo takes them out', async ({ page, request }) => {
  await openMail(page);
  await openThread(page, 'School year 2026-2027');
  const card = finding(page, 'School year 2026-2027');
  await expect(card).toContainText('3 events');
  expect(await summaries(request)).not.toContain("Parents' evening");

  const picks = card.getByTestId('ics-picks');
  await expect(picks.getByRole('checkbox')).toHaveCount(3);
  await picks.getByRole('checkbox', { name: /Spring break/ }).uncheck();
  await picks.getByRole('button', { name: 'Add 2 events' }).click();
  await expect(card).toContainText('Added 2 events to the calendar');
  expect(await summaries(request)).toContain("Parents' evening");

  await card.getByRole('button', { name: 'Undo' }).click();
  await expect(card.getByTestId('ics-picks')).toBeVisible();
  expect(await summaries(request)).not.toContain("Parents' evening");
});
