/**
 * @file sections.test.ts
 * @description Tests the section table: the order of the rail and the phone's tabs (Mail, Calendar, Contacts), which section a path belongs to, where the side panel is, and the breadcrumb for a settings page.
 */
import { describe, expect, it } from 'vitest';
import { NAV_SECTIONS, SECTIONS, crumbsFor, hasSidePanel, rowIsCurrent, sectionOfPath } from './sections';

describe('sections', () => {
  it('has a side panel only where it does something', () => {
    for (const path of ['/calendar', '/calendar?date=2026-11-12']) expect(hasSidePanel(path)).toBe(true);
    for (const path of ['/mail', '/mail/inbox/t1', '/contacts', '/contacts/new', '/settings/people', '/settings/care-plan', '/calendar/deleted']) expect(hasSidePanel(path)).toBe(false);
  });

  it('lists Mail, Calendar and Contacts in the rail, and the same three tabs on the phone with People', () => {
    expect(NAV_SECTIONS.map((id) => SECTIONS[id].label)).toEqual(['Mail', 'Calendar', 'Contacts']);
    expect(NAV_SECTIONS.map((id) => SECTIONS[id].phoneLabel ?? SECTIONS[id].label)).toEqual(['Mail', 'Calendar', 'People']);
  });

  it('maps paths to sections, with the Calendar as the fallback', () => {
    expect(sectionOfPath('/mail')).toBe('mail');
    expect(sectionOfPath('/settings/account')).toBe('settings');
    expect(sectionOfPath('/family/meals')).toBe('calendar');
    expect(sectionOfPath('/')).toBe('calendar');
    expect(sectionOfPath('/anything')).toBe('calendar');
  });

  it('lists Pinned, All accounts, the accounts, Rules and Saved replies in the Mail pane', () => {
    const [pinned, all, accounts, rules] = SECTIONS.mail.groups;
    expect([pinned?.title, pinned?.mail]).toEqual(['Pinned', 'pinned']);
    expect(all?.title).toBe('All accounts');
    expect(all?.rows.map((r) => [r.label, r.to])).toEqual([['Inbox', '/mail/inbox'], ['Snoozed', '/mail/snoozed'], ['Drafts', '/mail/drafts'], ['Scheduled', '/mail/scheduled'], ['Waiting for reply', '/mail/waiting'], ['Sent', '/mail/sent'], ['Archive', '/mail/archive'], ['Spam', '/mail/spam'], ['Trash', '/mail/trash']]);
    // The folders open under their account, so there is no folders group.
    expect([accounts?.title, accounts?.mail]).toEqual(['Accounts', 'accounts']);
    expect(rules?.rows.map((r) => r.to)).toEqual(['/mail/rules', '/mail/replies']);
  });

  it('keeps the Inbox current under its Updates, and a row current below its own path only', () => {
    const inbox = SECTIONS.mail.groups.flatMap((g) => g.rows).find((r) => r.id === 'inbox');
    if (!inbox) throw new Error('no Inbox row');
    expect(['/mail/inbox', '/mail/inbox/t1', '/mail/updates', '/mail/updates/t1'].map((p) => rowIsCurrent(inbox, p))).toEqual([true, true, true, true]);
    expect(['/mail/inboxes', '/mail/sent', '/mail/updatesx'].map((p) => rowIsCurrent(inbox, p))).toEqual([false, false, false]);
  });

  it('builds the breadcrumb of a settings page and of a named detail', () => {
    expect(crumbsFor('/settings/appearance', null).map((c) => c.label)).toEqual(['Settings', 'Appearance']);
    expect(crumbsFor('/settings/nothing', null).map((c) => c.label)).toEqual(['Settings']);
    expect(crumbsFor('/contacts', 'Mila').map((c) => c.label)).toEqual(['Contacts', 'Mila']);
  });
});
