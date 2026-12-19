/**
 * @file compose-format.spec.ts
 * @description Text colour, highlight, size and alignment really reach the saved draft, from every place the toolbar is: the compose window (a desktop's row with the common tools), the same draft expanded to the compose page (the full row), the inline reply, and the phone's compose sheet (colour and size behind "More formatting"). Each selects a word with the keys, applies the four through the toolbar's own buttons and reads the HTML the server holds. Drafts the tests made are put back.
 */
import { expect, test, type APIRequestContext, type Page } from '@playwright/test';
import { auth, draftIds, putBack, startReply } from './compose-helpers';
import { openMail } from './mail-open';

test.describe.configure({ mode: 'serial' });

let keep = new Set<string>();

test.beforeEach(async ({ request }) => {
  keep = await draftIds(request);
});
test.afterEach(async ({ request }) => {
  await putBack(request, keep);
});

/** Presses a toolbar tool; behind "More formatting" when the row does not carry it. */
async function tool(page: Page, name: string): Promise<void> {
  const bar = page.getByTestId('compose-toolbar');
  const target = page.getByRole('button', { name, exact: true });
  // Open "More formatting" only when the tool is not already on screen (in the row, or in a panel still open from
  // the previous pick): pressing More while its panel is open would fold it.
  if (!(await target.first().isVisible())) await bar.getByRole('button', { name: 'More formatting' }).click();
  await target.first().click();
}

/** Types a line, selects its last word with the keys and applies colour, highlight, size and alignment to it. */
async function format(page: Page): Promise<void> {
  const body = page.getByTestId('compose-body');
  await body.click();
  await page.keyboard.type('Dear Wil sunny');
  await expect(body).toContainText('Dear Wil sunny');
  for (let i = 0; i < 'sunny'.length; i += 1) await page.keyboard.press('Shift+ArrowLeft');
  await tool(page, 'Text colour and highlight');
  await page.getByRole('button', { name: 'Text colour: Red' }).click();
  await expect(body.locator('span[style*="color"]')).toHaveText('sunny');
  await tool(page, 'Text colour and highlight');
  await page.getByRole('button', { name: 'Highlight: Yellow' }).click();
  await tool(page, 'Text size and alignment');
  await page.getByRole('button', { name: /Large/ }).click();
  await tool(page, 'Text size and alignment');
  await page.getByRole('button', { name: 'Align centre' }).click();
  await expect(body.locator('span[style*="background"]')).toHaveText('sunny');
}

/** The HTML of the draft the test made, once the server holds the last format (the phone shows no "Saved" mark, so the server is asked). */
async function savedHtml(request: APIRequestContext): Promise<string> {
  let html = '';
  await expect
    .poll(
      async () => {
        const ids = [...(await draftIds(request))].filter((id) => !keep.has(id));
        const id = ids[0];
        if (!id) return '';
        const saved = (await (await request.get(`/api/mail/drafts/${id}`, { headers: await auth(request) })).json()) as { body: { html: string } };
        html = saved.body.html;
        return html;
      },
      { timeout: 15_000 },
    )
    .toContain('text-align:center');
  return html;
}

function expectStyled(html: string): void {
  expect(html).toContain('color:#c5221f');
  expect(html).toContain('background-color:#fff475');
  expect(html).toContain('font-size:large');
  expect(html).toContain('text-align:center');
}

test.describe('on a desktop', () => {
  test.use({ viewport: { width: 1440, height: 900 } });

  test('the compose window shows colour, size and underline in the row, and its colour, highlight, size and alignment are saved', async ({ page, request }) => {
    await openMail(page);
    await page.getByRole('button', { name: 'Write a mail' }).first().click();
    const bar = page.getByTestId('compose-toolbar');
    await expect(bar).toBeVisible();
    for (const name of ['Underline', 'Text colour and highlight', 'Text size and alignment', 'Quote']) await expect(bar.getByRole('button', { name, exact: true })).toBeVisible();
    await format(page);
    expectStyled(await savedHtml(request));
  });

  test('the compose page (full row) saves them too', async ({ page, request }) => {
    await openMail(page);
    await page.getByRole('button', { name: 'Write a mail' }).first().click();
    await page.getByRole('button', { name: /Expand/ }).click();
    await expect(page.getByTestId('compose-toolbar')).toHaveAttribute('data-mode', 'full');
    await format(page);
    expectStyled(await savedHtml(request));
  });

  test('the inline reply saves them too', async ({ page, request }) => {
    await openMail(page);
    await startReply(page);
    await format(page);
    expectStyled(await savedHtml(request));
  });
});

test.describe('on a phone', () => {
  test.use({ viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true });

  test('colour, highlight, size and alignment from "More formatting" are saved', async ({ page, request }) => {
    await openMail(page);
    await page.getByRole('button', { name: 'Write a mail' }).first().click();
    await expect(page.getByTestId('compose-toolbar')).toHaveAttribute('data-mode', 'short');
    await format(page);
    expectStyled(await savedHtml(request));
  });
});
