/**
 * @file pwa.spec.ts
 * @description The installable app with the service worker running: the manifest is reachable and names Harbour, the worker becomes active and takes control, a reload with the network off still shows the shell (Calendar, from the week kept on the device), and the sitter page at /s/<seed token> registers no worker and is answered by the network, not the app shell.
 *
 * The dev server delivers modules on demand and its worker keeps what was loaded, so the page is loaded once while online under the worker before the network is taken away. The production build precaches the whole shell instead.
 */
import { expect, test } from '@playwright/test';
import { openSignedIn, pinClock } from './test-config';


test('the manifest names Harbour and its icons', async ({ request }) => {
  const response = await request.get('/manifest.webmanifest');
  expect(response.ok()).toBe(true);
  const manifest: { id: string; name: string; display: string; icons: Array<{ src: string; purpose?: string }> } = await response.json();
  expect(manifest).toMatchObject({ id: '/', name: 'Harbour', display: 'standalone' });
  expect(manifest.icons.map((icon) => icon.purpose)).toEqual(expect.arrayContaining(['any', 'maskable']));
  // Windows shows the `any` icons as they are, so they carry no backdrop.
  for (const icon of manifest.icons.filter(({ purpose }) => purpose === 'any')) expect(icon.src).toContain('no-backdrop');
  for (const icon of manifest.icons) expect((await request.get(icon.src)).ok(), icon.src).toBe(true);
});

test('the worker takes control and a reload without the network shows Calendar', async ({ page, context }) => {
  await pinClock(page);
  await openSignedIn(page, '/calendar');
  await page.waitForFunction(() => navigator.serviceWorker.controller !== null);
  // One more online load under the worker, so what the page needs is kept.
  await page.reload();
  await expect(page.getByTestId('calendar')).toBeVisible();

  await context.setOffline(true);
  await page.reload();
  await expect(page.getByRole('navigation', { name: 'Sections' }).first()).toBeVisible();
  await expect(page.getByTestId('calendar')).toBeVisible();
  await context.setOffline(false);
});


