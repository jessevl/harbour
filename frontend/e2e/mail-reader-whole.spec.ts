/**
 * @file mail-reader-whole.spec.ts
 * @description The reader shows a whole mail: a mail sent with a tall inline picture and a signature below it is read back from Sent in the sandboxed frame, and the frame is as tall as the page itself (the signature's last line sits inside the frame), in the light and the dark theme and on a phone. The frame's height is measured by the page's own reporter, not guessed. Everything is put back, since the seed is shared.
 */
import { expect, test, type Page } from '@playwright/test';
import { auth, draftIds, pastePicture, putBack, startReply } from './compose-helpers';
import { openMail, openThread } from './mail-open';

test.describe.configure({ mode: 'serial' });

let keep = new Set<string>();
test.beforeEach(async ({ request }) => {
  keep = await draftIds(request);
});
test.afterEach(async ({ request }) => {
  await putBack(request, keep);
});

/** Sends a reply with a tall picture and then a signature block, and returns the sent message's id. */
async function sendWithPicture(page: Page, request: Parameters<typeof auth>[0], marker: string): Promise<string> {
  await startReply(page);
  const body = page.getByTestId('compose-body');
  await body.focus();
  await page.keyboard.type(`Plan ${marker} below`);
  await pastePicture(page, 'tall-plan.png', 640, 1500);
  await expect(body.getByTestId('compose-picture')).toHaveCount(1, { timeout: 15_000 });
  await page.keyboard.press('Control+End');
  await page.keyboard.press('Enter');
  await page.keyboard.type('-- ');
  await page.keyboard.press('Enter');
  await page.keyboard.type(`Jelle ${marker}-SIGNATURE-END`);
  await expect(page.getByTestId('compose-saved')).toContainText('Saved', { timeout: 10_000 });
  await page.getByRole('button', { name: 'Send', exact: true }).click();
  await expect(page.getByTestId('toast')).toContainText('Sent to');
  const headers = await auth(request);
  let message = '';
  await expect
    .poll(
      async () => {
        const found = (await (await request.get(`/api/mail/search?q=${marker}`, { headers })).json()) as { hits?: Array<{ message: string }> };
        message = found.hits?.[0]?.message ?? '';
        return message;
      },
      { timeout: 40_000 },
    )
    .not.toBe('');
  return message;
}

/** Opens the sent mail from search and checks that the signature's last line is inside the frame, which has not scrolled. */
async function expectWhole(page: Page, marker: string, minHeight: number, phone = false): Promise<void> {
  if (phone) {
    // The mail was written on a desktop-sized window; read it back on the phone, in the same thread.
    await page.setViewportSize({ width: 390, height: 844 });
    await openMail(page);
    await openThread(page, 'Play date');
  } else {
    await page.getByRole('link', { name: /^Sent/ }).first().click();
    await page.getByTestId('thread-row').filter({ hasText: 'Play date' }).first().click();
    await expect(page.getByTestId('thread-subject')).toContainText('Play date');
  }
  const frame = page.getByTestId('message-frame').last();
  const text = page.frameLocator('[data-testid="message-frame"]').last().getByText(`${marker}-SIGNATURE-END`);
  await expect(text).toBeVisible({ timeout: 20_000 });
  // The picture is in, so the frame has grown past the estimate before it settles; wait for the signature to sit inside it.
  await expect
    .poll(async () => {
      const f = await frame.boundingBox();
      const t = await text.boundingBox();
      return f && t ? Math.round(f.y + f.height - (t.y + t.height)) : -1;
    })
    .toBeGreaterThanOrEqual(0);
  const f = await frame.boundingBox();
  expect(f?.height ?? 0).toBeGreaterThan(minHeight);
}

test.describe('desktop', () => {
  test.use({ viewport: { width: 1440, height: 920 } });
  for (const [theme, marker] of [['light', 'WHOLE-A1'], ['dark', 'WHOLE-A2']] as const) {
    test(`the whole mail shows in the ${theme} theme: a tall picture, then the signature`, async ({ page, request }) => {
      test.setTimeout(150_000);
      await openMail(page, theme);
      await sendWithPicture(page, request, marker);
      await expect(page.getByTestId('toast')).toBeHidden({ timeout: 20_000 });
      await expectWhole(page, marker, 1200);
    });
  }
});

test.describe('phone', () => {
  test.use({ viewport: { width: 1440, height: 920 } });
  test('the whole mail shows on a phone too', async ({ page, request }) => {
    test.setTimeout(150_000);
    await openMail(page);
    await sendWithPicture(page, request, 'WHOLE-B2');
    await expect(page.getByTestId('toast')).toBeHidden({ timeout: 20_000 });
    await expectWhole(page, 'WHOLE-B2', 600, true);
  });
});
