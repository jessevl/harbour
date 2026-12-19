/**
 * @file compose-local-draft.spec.ts
 * @description Text the server did not get survives a reload: a reply is written in place while the draft save answers 503, the page is reloaded, and the text is back in the compose window (the device kept it sealed in IndexedDB); once saves work again it is saved to the server, and the device's copy is gone. Everything is put back, since the seed is shared.
 */
import { expect, test } from '@playwright/test';
import { auth, draftIds, putBack, reloadUnpinned, startReply, typeBody } from './compose-helpers';
import { openMail } from './mail-open';

test.use({ viewport: { width: 1440, height: 920 } });

let keep = new Set<string>();

test.beforeEach(async ({ request }) => {
  keep = await draftIds(request);
});
test.afterEach(async ({ request }) => {
  await putBack(request, keep);
});

test('a reply whose save failed comes back after a reload and is saved', async ({ page, request }) => {
  await openMail(page);
  await startReply(page);
  // The draft is not in Drafts until its first save, so its id is read from the save that is refused.
  let id = '';
  await page.route(/\/api\/mail\/drafts\/[^/]+$/, (route) => {
    if (route.request().method() !== 'PUT') return route.continue();
    id = route.request().url().split('/').pop() ?? '';
    return route.fulfill({ status: 503, body: '{}' });
  });
  await typeBody(page, ['Kept on the device']);
  await expect(page.getByTestId('compose-saved')).toContainText('Not saved yet', { timeout: 10_000 });
  expect(id).not.toBe('');
  const before = (await (await request.get(`/api/mail/drafts/${id}`, { headers: await auth(request) })).json()) as { body: { text: string } };
  expect(before.body.text).not.toContain('Kept on the device');

  await page.unroute(/\/api\/mail\/drafts\/[^/]+$/);
  await reloadUnpinned(page);
  const body = page.getByTestId('compose-body');
  await expect(body).toContainText('Kept on the device', { timeout: 15_000 });
  await expect(page.getByTestId('compose-saved')).toContainText('Saved', { timeout: 15_000 });
  const after = (await (await request.get(`/api/mail/drafts/${id}`, { headers: await auth(request) })).json()) as { body: { text: string } };
  expect(after.body.text).toContain('Kept on the device');
});
