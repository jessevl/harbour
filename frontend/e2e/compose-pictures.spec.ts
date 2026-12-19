/**
 * @file compose-pictures.spec.ts
 * @description Pictures and formatting in a mail being written, on the seeded household: a screenshot pasted into a reply appears in the text at the cursor, is selected with its small toolbar (Small, Medium, Full width, Remove), Backspace removes it and Undo brings it back; the picture and a coloured word are saved with the draft (the HTML names the picture as cid: and the draft lists it as an inline picture, not an attachment), and a sent message carries it, with a word in colour and size and a centred line: the fake provider's copy in Sent shows the picture and the styles. Everything is put back, since the seed is shared.
 */
import { expect, test } from '@playwright/test';
import { auth, draftIds, newDraftId, pastePicture, putBack, startReply } from './compose-helpers';
import { openMail } from './mail-open';

test.describe.configure({ mode: 'serial' });
test.use({ viewport: { width: 1440, height: 920 } });

let keep = new Set<string>();

test.beforeEach(async ({ request }) => {
  keep = await draftIds(request);
});
test.afterEach(async ({ request }) => {
  await putBack(request, keep);
});

test('a pasted picture is selected, resized, removed and brought back, and saved with the draft as an inline picture', async ({ page, request }) => {
  test.setTimeout(90_000);
  await openMail(page);
  await startReply(page);
  const body = page.getByTestId('compose-body');
  await body.focus();
  await page.keyboard.type('Here is the map:');
  await pastePicture(page, 'map.png', 3200, 2400);
  const picture = body.getByTestId('compose-picture');
  await expect(picture).toHaveCount(1, { timeout: 15_000 });
  await expect(picture.locator('img')).toBeVisible();
  // It was scaled down to 2000 px on the longest side before it went up.
  const width = await picture.locator('img').evaluate((img: HTMLImageElement) => new Promise<number>((resolve) => (img.complete ? resolve(img.naturalWidth) : img.addEventListener('load', () => resolve(img.naturalWidth)))));
  expect(width).toBe(2000);

  await picture.locator('img').click();
  const toolbar = page.getByRole('toolbar', { name: 'Picture' });
  await expect(toolbar).toBeVisible();
  await expect(toolbar.getByRole('button', { name: 'Medium' })).toHaveAttribute('aria-pressed', 'true');
  await toolbar.getByRole('button', { name: 'Small' }).click();
  await expect(picture).toHaveAttribute('data-size', 'small');
  await toolbar.getByRole('button', { name: 'Full width' }).click();
  await expect(picture).toHaveAttribute('data-size', 'full');
  await toolbar.getByRole('button', { name: 'Medium' }).click();

  await page.keyboard.press('Backspace');
  await expect(body.getByTestId('compose-picture')).toHaveCount(0);
  await page.keyboard.press('Control+z');
  await expect(body.getByTestId('compose-picture')).toHaveCount(1);
  await expect(page.getByTestId('compose-attachment')).toHaveCount(0);

  await expect(page.getByTestId('compose-saved')).toContainText('Saved', { timeout: 10_000 });
  const id = await newDraftId(request, keep);
  const saved = (await (await request.get(`/api/mail/drafts/${id}`, { headers: await auth(request) })).json()) as { body: { html: string; text: string }; attachments: Array<{ id: string; inline?: boolean }> };
  expect(saved.attachments.filter((a) => a.inline)).toHaveLength(1);
  const cid = saved.attachments.find((a) => a.inline)?.id ?? '';
  expect(saved.body.html).toContain(`<p><img src="cid:${cid}" alt="map" width="400" style="max-width:100%;height:auto"></p>`);
  expect(saved.body.text).toContain('[picture: map]');
});

test('a sent mail carries the picture: the fake provider keeps it as an inline part and Sent shows it', async ({ page, request }) => {
  test.setTimeout(120_000);
  await openMail(page);
  await startReply(page);
  const body = page.getByTestId('compose-body');
  await body.focus();
  await page.keyboard.type('Picture PICTURE-SENT-1 below');
  // The first word in red, large, and the line centred.
  await page.keyboard.press('Home');
  for (let i = 0; i < 'Picture'.length; i++) await page.keyboard.press('Shift+ArrowRight');
  await page.getByRole('button', { name: 'Text colour and highlight' }).click();
  await page.getByRole('button', { name: 'Text colour: Red' }).click();
  await page.getByRole('button', { name: 'Text size and alignment' }).click();
  await page.getByRole('button', { name: /^Large/ }).click();
  await page.getByRole('button', { name: 'Text size and alignment' }).click();
  await page.getByRole('button', { name: 'Align centre' }).click();
  await expect(body.locator('span[style*="color"]')).toHaveText('Picture');
  await page.keyboard.press('End');
  await pastePicture(page, 'floor-plan.png', 800, 600);
  await expect(body.getByTestId('compose-picture')).toHaveCount(1, { timeout: 15_000 });
  await expect(page.getByTestId('compose-saved')).toContainText('Saved', { timeout: 10_000 });

  await page.getByRole('button', { name: 'Send', exact: true }).click();
  await expect(page.getByTestId('toast')).toContainText('Sent to');
  await expect(page.getByTestId('toast')).toBeHidden({ timeout: 20_000 });

  // The fake provider took it and put it in Sent: its copy has the picture as an inline part, and the reader draws it.
  const headers = await auth(request);
  let message = '';
  await expect
    .poll(
      async () => {
        const found = (await (await request.get('/api/mail/search?q=PICTURE-SENT-1', { headers })).json()) as { hits?: Array<{ message: string }> };
        message = found.hits?.[0]?.message ?? '';
        return message;
      },
      { timeout: 40_000 },
    )
    .not.toBe('');
  const read = (await (await request.get(`/api/mail/messages/${message}/body?peek=1`, { headers })).json()) as { html: string; text: string; attachments: Array<{ type: string; inline: boolean }> };
  expect(read.attachments.filter((a) => a.inline && a.type === 'image/png')).toHaveLength(1);
  expect(read.attachments.filter((a) => !a.inline)).toHaveLength(0);
  expect(read.html).toMatch(/<img[^>]+src="[^"]*\/api\/mail\/img\//);
  // The colour, the size and the alignment went out as inline styles, which the reader keeps.
  expect(read.html).toContain('color:#c5221f');
  expect(read.html).toContain('font-size:large');
  expect(read.html).toContain('text-align:center');
});
