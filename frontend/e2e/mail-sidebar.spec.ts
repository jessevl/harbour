/**
 * @file mail-sidebar.spec.ts
 * @description The mail sidebar with three accounts (Jelle, the Home mailbox and mila@harbour.test, added in Settings and removed at the end): an account opens to its folders in place and opening another closes it, the account of the folder on the stage opens by itself, folders pin from their menu into a Pinned section that adds the account where two names clash, an account is hidden from its menu and "1 hidden account" shows it again, a section folds, and all of it is kept on this device across a reload. Every change is put back, since the seed is shared with the other specs.
 */
import { expect, test, type Page } from '@playwright/test';
import { openMail } from './mail-open';
import { TEST_USER } from './test-config';

test.use({ viewport: { width: 1440, height: 920 }, actionTimeout: 10_000 });

async function addMila(page: Page): Promise<void> {
  await page.getByRole('link', { name: 'Settings', exact: true }).first().click();
  await page.getByTestId('pane').getByRole('link', { name: 'Mail accounts' }).click();
  await page.getByRole('button', { name: 'Add an account' }).click();
  const form = page.getByRole('form', { name: 'Add a mail account' });
  await form.getByLabel('Email address').fill('mila@harbour.test');
  await form.getByRole('button', { name: 'Find the settings' }).click();
  await form.getByLabel('Password').fill(TEST_USER.password);
  await form.getByRole('button', { name: 'Add account' }).click();
  await expect(page.getByTestId('mail-accounts-settings').getByRole('region', { name: 'Mail accounts' }).getByTestId('mail-account')).toHaveCount(3);
}

async function removeMila(page: Page): Promise<void> {
  await page.getByRole('link', { name: 'Settings', exact: true }).first().click();
  await page.getByTestId('pane').getByRole('link', { name: 'Mail accounts' }).click();
  const added = page.getByTestId('mail-accounts-settings').getByRole('region', { name: 'Mail accounts' }).getByTestId('mail-account').filter({ hasText: 'mila@harbour.test' });
  await added.getByRole('button', { name: 'mila@harbour.test', exact: true }).click();
  await added.getByRole('button', { name: 'Remove mila@harbour.test' }).click();
  await added.getByRole('group', { name: 'Remove mila@harbour.test' }).getByRole('button', { name: 'Remove', exact: true }).click();
  await expect(page.getByTestId('mail-accounts-settings').getByRole('region', { name: 'Mail accounts' }).getByTestId('mail-account')).toHaveCount(2);
}

test('folders open under their account one at a time; pins, hiding and folds are kept on this device', async ({ page }) => {
  test.setTimeout(120_000);
  await openMail(page);
  await addMila(page);
  try {
    await page.getByRole('link', { name: 'Mail', exact: true }).first().click();
    const pane = page.getByTestId('pane');
    const mila = pane.getByRole('button', { name: /^mila/ });
    const jelle = pane.getByRole('button', { name: /^Jelle/ });

    // One account open at a time.
    await jelle.click();
    await expect(pane.getByRole('list', { name: 'Folders of Jelle' })).toBeVisible();
    await mila.click();
    await expect(pane.getByRole('list', { name: /^Folders of mila/ })).toBeVisible();
    await expect(pane.getByRole('list', { name: 'Folders of Jelle' })).toHaveCount(0);

    // Right opens and Left closes an account.
    await jelle.focus();
    await page.keyboard.press('ArrowRight');
    await expect(pane.getByRole('list', { name: 'Folders of Jelle' })).toBeVisible();
    await page.keyboard.press('ArrowLeft');
    await expect(pane.getByRole('list', { name: 'Folders of Jelle' })).toHaveCount(0);

    // The folder on the stage opens its account by itself.
    await jelle.click();
    await pane.getByRole('list', { name: 'Folders of Jelle' }).getByRole('link', { name: /^Inbox/ }).click();
    await expect(page).toHaveURL(/\/mail\/folders\//);
    await mila.click();
    await page.reload();
    await expect(pane.getByRole('list', { name: 'Folders of Jelle' })).toBeVisible();

    // Pin both Inboxes from their menus: the account is added to the names.
    await pane.getByRole('list', { name: 'Folders of Jelle' }).getByRole('link', { name: /^Inbox/ }).click({ button: 'right' });
    await page.getByRole('menuitem', { name: 'Pin to the top' }).click();
    await expect(pane.getByRole('region', { name: 'Pinned' }).getByRole('link')).toHaveCount(1);
    await mila.click();
    await pane.getByRole('list', { name: /^Folders of mila/ }).getByRole('link', { name: /^Inbox/ }).click({ button: 'right' });
    await page.getByRole('menuitem', { name: 'Pin to the top' }).click();
    const pinned = pane.getByRole('region', { name: 'Pinned' }).getByRole('link');
    await expect(pinned).toHaveCount(2);
    await expect(pinned.first()).toContainText('Inbox · Jelle');
    await expect(pinned.last()).toContainText('Inbox · mila');

    // Hide Mila from her menu; "1 hidden account" shows her again.
    await mila.click({ button: 'right' });
    await page.getByRole('menuitem', { name: 'Hide from the sidebar' }).click();
    await expect(mila).toHaveCount(0);
    await expect(pane.getByRole('button', { name: /1 hidden account/ })).toBeVisible();

    // Fold Accounts; all of it survives a reload.
    await pane.getByRole('button', { name: 'Accounts', exact: true }).click();
    await expect(jelle).toHaveCount(0);
    await page.reload();
    await expect(pane.getByRole('region', { name: 'Pinned' }).getByRole('link')).toHaveCount(2);
    await expect(jelle).toHaveCount(0);
    await pane.getByRole('button', { name: 'Accounts', exact: true }).click();
    await expect(pane.getByRole('button', { name: /1 hidden account/ })).toBeVisible();

    // Put it back.
    await pane.getByRole('button', { name: /1 hidden account/ }).click();
    await expect(mila).toBeVisible();
  } finally {
    await page.evaluate(() => {
      for (const key of Object.keys(window.localStorage)) if (key.startsWith('harbour-mail-pane:')) window.localStorage.removeItem(key);
    });
    await removeMila(page);
  }
});
