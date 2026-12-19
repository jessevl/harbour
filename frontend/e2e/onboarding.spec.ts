/**
 * @file onboarding.spec.ts
 * @description Onboarding against the fakes: Mila accepts her invitation, picks Outlook, the same account and Move them into Harbour, signs in with the fake device code, sees the move run, picks Titles, makes a device password with its QR code for her phone and opens Harbour, all in under three minutes; a reload resumes where she was; "Something else" finds a CalDAV server from `mila@fastmail.fake.harbour.test`; iCloud says so when Apple refuses the password; Google's browser sign-in comes back to the flow; a denied or expired Microsoft code says so and a new code works; "I'll do this later" opens the calendar, and Settings › Profile's "Finish setting up" picks up at the card where it was said.
 * Runs in file order on one worker: the Microsoft fake's controls (hold, decline, approve) are global to the server, so the timed test, which needs its defaults (approved on the third poll), comes first.
 */
import { expect, test } from '@playwright/test';
import { LATER, START, acceptInvitation, card, fake, inviteAdult, notePaced, pageToken, removeInvited } from './onboarding-helpers';
import { paceSignIn } from './test-config';

test.use({ storageState: { cookies: [], origins: [] } });
// Accepting invitations is paced (onboarding-helpers.ts), so a test may wait a minute before it starts.
test.describe.configure({ timeout: 150_000 });

// The household goes back to the seed after each test (onboarding-helpers.ts removeInvited).
test.afterEach(async ({ request }) => removeInvited(request));

test('Mila finishes onboarding against the fakes in under three minutes', async ({ page, request }) => {
  test.setTimeout(240_000);
  const path = await inviteAdult(request);
  notePaced();
  await paceSignIn(2);
  const started = Date.now();

  await page.goto(path);
  await expect(page.getByRole('heading', { level: 1, name: 'Welcome, Mila.' })).toBeVisible();
  await page.getByLabel(/email address/i).fill('mila.timed@harbour.test');
  await page.getByLabel(/^password$/i).fill('a long enough password');
  await page.getByLabel(/^repeat the password$/i).fill('a long enough password');
  await page.getByRole('button', { name: 'Join the household' }).click();

  // 1 Welcome
  await expect(page).toHaveURL(/\/onboarding$/);
  await expect(page.getByRole('heading', { level: 1, name: 'Welcome, Mila.' })).toBeVisible();
  await expect(page.getByText(/Jelle set up Harbour for your family\./)).toBeVisible();
  await expect(page.getByRole('progressbar', { name: 'Step 1 of 5' })).toBeVisible();
  await page.getByRole('button', { name: START }).click();

  // 2 Email: Outlook; Gmail is listed and cannot be picked
  await expect(page.getByRole('heading', { level: 1, name: 'Where is your email now?' })).toBeVisible();
  await expect(page.getByRole('button', { name: /^Gmail/ })).toHaveAttribute('aria-disabled', 'true');
  await expect(card(page).getByText(/Gmail comes later/).first()).toBeVisible();
  await page.getByRole('button', { name: /^Outlook or Hotmail/ }).click();
  await page.getByRole('button', { name: 'Continue' }).click();

  // 3 Calendar: the account just picked is ticked and marked Likely
  await expect(page.getByRole('heading', { level: 1, name: 'And your calendar?' })).toBeVisible();
  await expect(page.getByRole('checkbox', { name: /The same Outlook account/ })).toBeChecked();
  await expect(page.getByRole('checkbox', { name: /The same Outlook account/ }).getByText('Likely')).toBeVisible();
  await page.getByRole('button', { name: 'Continue' }).click();

  // 4 Contacts: Move them into Harbour
  await expect(page.getByRole('heading', { level: 1, name: 'And your contacts?' })).toBeVisible();
  await page.getByRole('radio', { name: /Move them into Harbour/ }).click();
  await page.getByRole('button', { name: 'Continue' }).click();

  // 5 Sign in: the fake approves on the third poll
  await expect(page.getByRole('heading', { level: 1, name: 'One sign-in for all three.' })).toBeVisible();
  await expect(page.getByTestId('device-code')).toBeVisible();
  await expect(page.getByText('Waiting for Microsoft')).toBeVisible();

  // 6 Done: the move runs
  await expect(page.getByRole('heading', { level: 1, name: 'You’re in.' })).toBeVisible({ timeout: 90_000 });
  const rows = page.getByRole('list', { name: 'What was connected' });
  await expect(rows.getByText('Mail')).toBeVisible();
  await expect(rows.getByText(/Moving \d+ of 312|Moved from Outlook|Getting ready to move/)).toBeVisible();
  await expect(rows.getByText('Moved from Outlook')).toBeVisible({ timeout: 90_000 });
  await page.getByRole('radio', { name: 'Titles' }).click();
  await expect(page.getByRole('radio', { name: 'Titles' })).toBeChecked();

  // Set up my phone too: a device password and its QR code
  await page.getByRole('button', { name: 'Set up my phone too' }).click();
  await expect(page.getByRole('heading', { level: 1, name: 'Set up your phone.' })).toBeVisible();
  await page.getByRole('button', { name: 'Make password' }).click();
  await expect(page.getByTestId('new-device')).toBeVisible();
  await expect(page.getByTestId('qr-code')).toBeVisible();
  await expect(page.getByTestId('field-password')).not.toBeEmpty();
  await page.getByRole('button', { name: 'I have copied it' }).click();
  await expect(page.getByRole('heading', { level: 1, name: 'You’re in.' })).toBeVisible();
  await page.getByRole('button', { name: 'Open Harbour' }).click();

  await expect(page).toHaveURL(/\/calendar(\?|$)/);
  // Her events are in the week (the fake's generated appointments span 100 days either side of 9 November, and 'Dentist Nina' is on the 9th).
  await expect(page.getByText(/Appointment \d+|Dentist Nina|Team stand-up/).first()).toBeVisible({ timeout: 60_000 });
  const seconds = (Date.now() - started) / 1000;
  console.log(`Mila's onboarding took ${seconds.toFixed(1)} s`);
  expect(seconds).toBeLessThan(180);

  // The choices were kept: the family level is Titles on her connector, and the flow is done.
  const token = await pageToken(page);
  const connectors: unknown = await (await request.get('/api/connectors', { headers: { Authorization: token } })).json();
  const list = Array.isArray(connectors) ? connectors : [];
  expect(list.some((c: unknown) => typeof c === 'object' && c !== null && 'familyLevel' in c && c.familyLevel === 'titles' && 'provider' in c && c.provider === 'microsoft')).toBe(true);
  await page.goto('/onboarding');
  await expect(page).toHaveURL(/\/calendar(\?|$)/);
});

test('a reload resumes at the saved step with the choices', async ({ page, request }) => {
  const path = await inviteAdult(request);
  await acceptInvitation(page, path);
  await page.getByRole('button', { name: START }).click();
  await page.getByRole('button', { name: /^Outlook or Hotmail/ }).click();
  await page.getByRole('button', { name: 'Continue' }).click();
  await expect(page.getByRole('heading', { level: 1, name: 'And your calendar?' })).toBeVisible();
  await page.getByRole('checkbox', { name: /A link to a calendar/ }).click();
  await page.getByRole('button', { name: 'Continue' }).click();
  await expect(page.getByRole('heading', { level: 1, name: 'And your contacts?' })).toBeVisible();

  await page.reload();
  await expect(page.getByRole('heading', { level: 1, name: 'And your contacts?' })).toBeVisible();
  await expect(page.getByRole('progressbar', { name: 'Step 4 of 5' })).toBeVisible();
  // The calendar choices came back too.
  await page.getByRole('button', { name: 'Back' }).click();
  await expect(page.getByRole('checkbox', { name: /The same Outlook account/ })).toBeChecked();
  await expect(page.getByRole('checkbox', { name: /A link to a calendar/ })).toBeChecked();
});

test('"I\'ll do this later" opens the calendar at any step', async ({ page, request }) => {
  const path = await inviteAdult(request);
  await acceptInvitation(page, path);
  await page.getByRole('button', { name: LATER }).click();
  await expect(page).toHaveURL(/\/calendar(\?|$)/);
  // Said later: she comes back to the card where she said it.
  await page.goto('/onboarding');
  await expect(page.getByRole('heading', { level: 1, name: 'Welcome, Mila.' })).toBeVisible();
  await page.getByRole('button', { name: START }).click();
  await page.getByRole('button', { name: LATER }).click();
  await expect(page).toHaveURL(/\/calendar(\?|$)/);
  // Settings › Profile offers to finish, and picks up at the Email card.
  await page.goto('/settings/account');
  await page.getByTestId('finish-setup').getByRole('button', { name: 'Pick up where I was' }).click();
  await expect(page).toHaveURL(/\/onboarding$/);
  await expect(page.getByRole('heading', { level: 1, name: 'Where is your email now?' })).toBeVisible();
});

test('Something else finds a provider and its calendar from the address', async ({ page, request }) => {
  test.setTimeout(120_000);
  const path = await inviteAdult(request);
  await acceptInvitation(page, path);
  await page.getByRole('button', { name: START }).click();
  await page.getByRole('button', { name: /^Something else/ }).click();
  await page.getByRole('button', { name: 'Continue' }).click();

  await expect(page.getByRole('heading', { level: 1, name: 'What’s your email address?' })).toBeVisible();
  await page.getByLabel('Email address').fill('mila@fastmail.fake.harbour.test');
  await expect(page.getByTestId('found-provider')).toBeVisible();
  await expect(page.getByText('It also has a calendar and contacts. We’ll offer them next.')).toBeVisible();
  await page.getByLabel('Password for this address').fill('any password works at the fake');
  await page.getByRole('button', { name: 'Continue' }).click();

  await expect(page.getByRole('checkbox', { name: /The same Fastmail account/ })).toBeChecked();
  await page.getByRole('button', { name: 'Continue' }).click();
  await expect(page.getByRole('radio', { name: /Keep them in Fastmail/ })).toBeVisible();
  await page.getByRole('radio', { name: /Keep them in Fastmail/ }).click();
  await page.getByRole('button', { name: 'Continue' }).click();

  await expect(page.getByRole('heading', { level: 1, name: 'You’re in.' })).toBeVisible({ timeout: 60_000 });
  const rows = page.getByRole('list', { name: 'What was connected' });
  await expect(rows.getByText('Calendar', { exact: true })).toBeVisible();
  await expect(rows.getByText(/Kept in Fastmail/)).toBeVisible();
});

test('an address with mail only offers a calendar in Harbour, and Google comes back to the flow', async ({ page, request }) => {
  test.setTimeout(120_000);
  const path = await inviteAdult(request);
  await acceptInvitation(page, path);
  await page.getByRole('button', { name: START }).click();
  await page.getByRole('button', { name: /^Something else/ }).click();
  await page.getByRole('button', { name: 'Continue' }).click();
  await page.getByLabel('Email address').fill('mila@harbour.test');
  await expect(page.getByText(/We found mail only/)).toBeVisible();
  await page.getByLabel('Password for this address').fill(process.env.HARBOUR_FAKE_PASSWORD ?? 'harbour-dev-only');
  await page.getByRole('button', { name: 'Continue' }).click();

  // No calendar server: only Harbour's own, another account or a link.
  await expect(page.getByRole('checkbox', { name: /The same/ })).toHaveCount(0);
  await page.getByRole('checkbox', { name: /Google or iCloud/ }).click();
  await page.getByRole('button', { name: 'Continue' }).click();
  await page.getByRole('button', { name: 'Continue' }).click();

  // The mail account is made, then Google asks for the browser sign-in and the fake consent page sends it back.
  await expect(page.getByRole('heading', { level: 1, name: 'Another calendar.' })).toBeVisible({ timeout: 30_000 });
  await page.getByRole('button', { name: 'Google' }).click();
  await expect(page.getByText(/Gmail comes later/)).toBeVisible();
  await page.getByRole('button', { name: 'Continue with Google' }).click();
  await expect(page.getByRole('heading', { level: 1, name: 'You’re in.' })).toBeVisible({ timeout: 30_000 });
  await expect(page).toHaveURL(/\/onboarding$/);
  const rows = page.getByRole('list', { name: 'What was connected' });
  await expect(rows.getByText('Mail')).toBeVisible();
  await expect(rows.getByText('Your own, in Harbour')).toBeVisible();
});

test('iCloud says so when Apple refuses the password, and works with the next', async ({ page, request }) => {
  test.setTimeout(120_000);
  const path = await inviteAdult(request);
  await acceptInvitation(page, path);
  await page.getByRole('button', { name: START }).click();
  await page.getByRole('button', { name: /^iCloud Mail/ }).click();
  await page.getByRole('button', { name: 'Continue' }).click();
  await page.getByRole('button', { name: 'Continue' }).click();
  await page.getByRole('button', { name: 'Continue' }).click();

  await expect(page.getByRole('heading', { level: 1, name: 'Sign in to iCloud.' })).toBeVisible();
  await fake(request, 'icloud', 'revoke');
  await page.getByLabel('Email address').fill('mila@icloud.com');
  await page.getByLabel('App-specific password').fill('abcd-efgh-ijkl-mnop');
  await page.getByRole('button', { name: 'Sign in' }).click();
  await expect(page.getByRole('alert')).toContainText('Apple did not accept this app-specific password.');
  await expect(page.getByLabel('App-specific password')).toHaveValue('');

  await fake(request, 'icloud', 'restore');
  await page.getByLabel('App-specific password').fill('abcd-efgh-ijkl-mnop');
  await page.getByRole('button', { name: 'Sign in' }).click();
  await expect(page.getByRole('heading', { level: 1, name: 'You’re in.' })).toBeVisible({ timeout: 30_000 });
  await expect(page.getByRole('list', { name: 'What was connected' }).getByText('Calendar', { exact: true })).toBeVisible();
});

test('a denied or expired Microsoft code says so, and a new code works', async ({ page, request }) => {
  test.setTimeout(180_000);
  const path = await inviteAdult(request);
  await acceptInvitation(page, path);
  await page.getByRole('button', { name: START }).click();
  await page.getByRole('button', { name: /^Outlook or Hotmail/ }).click();
  await page.getByRole('button', { name: 'Continue' }).click();
  await page.getByRole('button', { name: 'Continue' }).click();
  await page.getByRole('button', { name: 'Continue' }).click();

  // Hold approval, so the code stays open, then decline it at Microsoft.
  await fake(request, 'microsoft', 'hold');
  await expect(page.getByTestId('device-code')).toBeVisible();
  await fake(request, 'microsoft', 'decline');
  await expect(page.getByRole('alert')).toContainText('You chose not to allow Harbour at Microsoft', { timeout: 30_000 });

  await fake(request, 'microsoft', 'hold');
  await page.getByRole('button', { name: 'Get a new code' }).click();
  await expect(page.getByTestId('device-code')).toBeVisible();
  await fake(request, 'microsoft', 'expire');
  await expect(page.getByRole('alert')).toContainText('The code ran out', { timeout: 30_000 });

  await fake(request, 'microsoft', 'approve');
  await page.getByRole('button', { name: 'Get a new code' }).click();
  await expect(page.getByRole('heading', { level: 1, name: 'You’re in.' })).toBeVisible({ timeout: 60_000 });
});
