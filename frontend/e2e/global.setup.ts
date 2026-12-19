/**
 * @file global.setup.ts
 * @description Signs in Jelle once on every e2e backend and saves each session, so the rest of the suite starts signed in on its worker's backend (e2e/ports.ts), and notes the objects of each backend's seeded week. The server allows five password sign-ins a minute per address, which a suite that signed in for every test would exceed.
 */
import { expect, test as setup } from '@playwright/test';
import { writeFileSync } from 'node:fs';
import { E2E_WORKERS, SEED_WEEK, backendPort, seedWeekFor, storageStateFor } from './ports';
import { TEST_USER, TIMEOUTS } from './test-config';

setup('sign in Jelle on every backend', async ({ browser }) => {
  setup.setTimeout(120_000);
  for (let index = 0; index < E2E_WORKERS; index += 1) {
    const port = backendPort(index);
    const context = await browser.newContext({ baseURL: `http://localhost:${port}` });
    const page = await context.newPage();
    // The form by hand rather than login(): login() notes the sign-in in this worker's pacing log (test-config.ts), and these go to other backends. One sign-in per backend stays under the limit with what the specs keep in hand.
    await page.goto('/');
    await page.getByLabel(/email address/i).fill(TEST_USER.email);
    await page.getByLabel(/^password$/i).fill(TEST_USER.password);
    await page.getByRole('button', { name: /^sign in$/i }).click();
    await expect(page.getByRole('navigation', { name: 'Sections' }).first()).toBeVisible({ timeout: TIMEOUTS.login });
    await context.storageState({ path: storageStateFor(port) });
    // The objects of the seeded week while the backend is still fresh, so a spec can put the week back to exactly the seed
    // whatever an earlier spec on the same backend left in it (calendar.spec.ts).
    const token = await page.evaluate(() => (JSON.parse(localStorage.getItem('harbour-auth') ?? '{}') as { token?: string }).token ?? '');
    const week = (await (await context.request.get(SEED_WEEK, { headers: { Authorization: token } })).json()) as { instances: Array<{ object: string }> };
    writeFileSync(seedWeekFor(port), JSON.stringify([...new Set(week.instances.map((instance) => instance.object))]));
    await context.close();
  }
});
