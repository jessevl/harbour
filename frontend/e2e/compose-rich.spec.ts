/**
 * @file compose-rich.spec.ts
 * @description Rich text writing on the seeded household: the formats (the heading, underline, strikethrough, a nested list, Undo and Redo) are saved as the compose set in a second test; a reply to Wil opens with his mail quoted; a bold word (Ctrl+B), a link on chosen words (Ctrl+K), a list started with "- " and left with Enter, and a paste of formatted HTML (its script, other styles and unsafe link dropped, its colour kept) are saved as the compose set's HTML, come back after a reload, and the toolbar says what is on. The formatting toolbar has no serious axe problems. Everything is put back, since the seed is shared.
 */
import { expect, test, type Page } from '@playwright/test';
import { auth, draftIds, newDraftId, putBack, reloadUnpinned, reopenDraft, serious, startReply } from './compose-helpers';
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

async function paste(page: Page, html: string, text: string): Promise<void> {
  await page.getByTestId('compose-body').evaluate(
    (el, data) => {
      const dt = new DataTransfer();
      dt.setData('text/html', data.html);
      dt.setData('text/plain', data.text);
      // What Chromium sends the editor for a paste: a beforeinput with the clipboard's data.
      el.dispatchEvent(new InputEvent('beforeinput', { inputType: 'insertFromPaste', dataTransfer: dt, bubbles: true, cancelable: true }));
    },
    { html, text },
  );
}

test('a reply with a bold word, a link, a list and a paste keeps its formatting', async ({ page, request }) => {
  await openMail(page);
  await startReply(page);
  const body = page.getByTestId('compose-body');
  // The original is quoted below the cursor, folded until it is asked for.
  await expect(body.locator('blockquote')).toHaveCount(0);
  await page.getByTestId('show-quote').click();
  await expect(body.locator('blockquote')).toContainText('Linde keeps asking if Nina can come over');

  await body.focus();
  await page.keyboard.type('Hi Wil, ');
  await page.keyboard.press('Control+b');
  await page.keyboard.type('Saturday');
  await page.keyboard.press('Control+b');
  await page.keyboard.type(' works. See the plan');
  await expect(page.getByRole('button', { name: 'Bold' })).toHaveAttribute('aria-pressed', 'false');
  for (let i = 0; i < 'the plan'.length; i++) await page.keyboard.press('Shift+ArrowLeft');
  await page.keyboard.press('Control+k');
  await page.getByLabel('Link to').fill('example.org/plan');
  await page.getByLabel('Link to').press('Enter');
  await expect(body.locator('a[href="https://example.org/plan"]')).toHaveText('the plan');

  await expect(body).toBeFocused();
  await page.keyboard.press('End');
  await page.keyboard.press('Enter');
  await page.keyboard.type('- Bread');
  await page.keyboard.press('Enter');
  await page.keyboard.type('Milk');
  await expect(page.getByRole('button', { name: 'Bulleted list' })).toHaveAttribute('aria-pressed', 'true');
  await page.keyboard.press('Enter');
  await page.keyboard.press('Enter');
  await expect(page.getByRole('button', { name: 'Bulleted list' })).toHaveAttribute('aria-pressed', 'false');
  await paste(page, '<meta charset="utf-8"><p style="color:red">Bring <i>boots</i><script>window.pasted=1</script> <a href="javascript:alert(1)">here</a></p>', 'Bring boots here');
  await expect(body).toContainText('Bring boots here');
  await expect(body.locator('em')).toHaveText('boots');

  await expect(page.getByTestId('compose-saved')).toContainText('Saved', { timeout: 10_000 });
  const id = await newDraftId(request, keep);
  const saved = (await (await request.get(`/api/mail/drafts/${id}`, { headers: await auth(request) })).json()) as { body: { html: string; text: string } };
  expect(saved.body.html).toContain('<p>Hi Wil, <strong>Saturday</strong> works. See <a href="https://example.org/plan">the plan</a></p><ul><li>Bread</li><li>Milk</li></ul><p><span style="color:#ff0000">Bring </span><em><span style="color:#ff0000">boots</span></em><span style="color:#ff0000"> here</span></p>');
  // The paste's colour is part of the compose set; its script, its unsafe link and any other style are not.
  expect(saved.body.html).not.toMatch(/script|javascript|onclick/);
  expect([...saved.body.html.matchAll(/style="([^"]*)"/g)].every((m) => m[1] === 'color:#ff0000')).toBe(true);
  expect(saved.body.text).toContain('Hi Wil, Saturday works. See the plan <https://example.org/plan>\n- Bread\n- Milk\nBring boots here');
  expect(saved.body.text).toMatch(/\n> /);
  expect(await page.evaluate(() => 'pasted' in window)).toBe(false);

  // The draft opens again with its formatting.
  await reloadUnpinned(page);
  await reopenDraft(page);
  await expect(body.locator('strong')).toHaveText('Saturday');
  await expect(body.locator('a[href="https://example.org/plan"]')).toHaveText('the plan');
  await expect(body.locator('ul > li')).toHaveText(['Bread', 'Milk']);
  // The quote is folded again, and is sent in full.
  await expect(page.getByTestId('show-quote')).toBeVisible();
  await page.getByTestId('show-quote').click();
  await expect(body.locator('blockquote').first()).toBeVisible();
});

test('the formatting toolbar has no serious axe problems', async ({ page }) => {
  await openMail(page);
  await startReply(page);
  await expect(page.getByRole('toolbar', { name: 'Formatting' })).toBeVisible();
  await page.getByRole('button', { name: 'Link' }).click();
  await expect(page.getByLabel('Link to')).toBeFocused();
  expect(await serious(page)).toEqual([]);
  await page.getByLabel('Link to').press('Escape');
  await expect(page.getByLabel('Link to')).toBeHidden();
});

test('the heading, underline, strikethrough, a nested list and Undo are saved as the compose set', async ({ page, request }) => {
  test.setTimeout(90_000);
  // The list column is as wide in Search as in the Inbox now; a wider window keeps the whole toolbar (Heading) out of "More formatting".
  await page.setViewportSize({ width: 1700, height: 900 });
  await openMail(page);
  await startReply(page);
  const body = page.getByTestId('compose-body');
  await body.focus();
  await page.keyboard.type('## Plans');
  await expect(page.getByRole('button', { name: 'Heading' })).toHaveAttribute('aria-pressed', 'true');
  await page.keyboard.press('Enter');
  await expect(page.getByRole('button', { name: 'Heading' })).toHaveAttribute('aria-pressed', 'false');
  await page.keyboard.press('Control+u');
  await page.keyboard.type('now');
  await page.keyboard.press('Control+u');
  await page.keyboard.type(' and ');
  await page.keyboard.press('Control+Shift+x');
  await page.keyboard.type('later');
  await expect(page.getByRole('button', { name: 'Strikethrough' })).toHaveAttribute('aria-pressed', 'true');
  await page.keyboard.press('Control+Shift+x');
  await page.keyboard.press('Enter');

  await page.keyboard.type('- One');
  await page.keyboard.press('Enter');
  await page.keyboard.type('Two');
  await page.keyboard.press('Tab');
  await expect(body).toBeFocused();
  await page.keyboard.press('Enter');
  await page.keyboard.press('Enter');
  await page.keyboard.press('Enter');
  await page.keyboard.type('Gone');
  await page.keyboard.press('Control+z');
  await expect(body).not.toContainText('Gone');
  await page.getByRole('button', { name: 'Redo' }).click();
  await expect(body).toContainText('Gone');

  await expect(page.getByTestId('compose-saved')).toContainText('Saved', { timeout: 10_000 });
  const saved = (await (await request.get(`/api/mail/drafts/${await newDraftId(request, keep)}`, { headers: await auth(request) })).json()) as { body: { html: string; text: string } };
  expect(saved.body.html).toContain('<h3>Plans</h3><p><u>now</u> and <s>later</s></p><ul><li>One<ul><li>Two</li></ul></li></ul><p>Gone</p>');
  expect(saved.body.text).toContain('Plans\nnow and later\n- One\n  - Two\nGone');

  await reloadUnpinned(page);
  await reopenDraft(page);
  await expect(body.locator('h3')).toHaveText('Plans');
  await expect(body.locator('u')).toHaveText('now');
  await expect(body.locator('s')).toHaveText('later');
  await expect(body.locator('ul ul > li, ul > li').filter({ hasText: 'Two' }).first()).toBeVisible();
});
