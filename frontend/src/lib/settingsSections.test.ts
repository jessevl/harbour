/**
 * @file settingsSections.test.ts
 * @description The Settings pages: five groups in order with their pages, no colour on any page, who sees what (Storage, Backups and Compass for admins, Week and holidays and the Care plan for adults), and the old addresses that moved.
 */
import { describe, expect, it } from 'vitest';
import { SETTINGS_GROUPS, SETTINGS_MOVED, isSettingsSection, visibleGroups } from './settingsSections';

const labels = (groups: ReturnType<typeof visibleGroups>) => groups.map((group) => [group.title, group.sections.map((s) => s.label)]);

describe('settings sections', () => {
  it('groups the seventeen pages under You, Mail, Calendar, Family, and Connections and server', () => {
    expect(labels(SETTINGS_GROUPS)).toEqual([
      ['You', ['Profile', 'Appearance', 'Notifications', 'Keyboard']],
      ['Mail', ['Mail accounts', 'Mail list']],
      ['Calendar', ['Calendars', 'Who sees what', 'Week and holidays']],
      ['Family', ['People', 'Care plan']],
      ['Connections and server', ['Connected accounts', 'Phones and apps', 'Sign-in and security', 'Storage', 'Backups', 'Compass']],
    ]);
  });

  it('gives a page an icon and one short line, and no colour of its own', () => {
    for (const section of SETTINGS_GROUPS.flatMap((group) => group.sections)) {
      expect(Object.keys(section)).not.toContain('hue');
      expect(section.description.length).toBeLessThan(60);
    }
  });

  it('shows an admin every page, a member neither Storage, Backups nor Compass', () => {
    expect(visibleGroups({ role: 'adult', admin: true }).flatMap((g) => g.sections)).toHaveLength(17);
    const member = visibleGroups({ role: 'adult', admin: false }).flatMap((g) => g.sections.map((s) => s.id));
    expect(member).not.toContain('storage');
    expect(member).not.toContain('backups');
    expect(member).not.toContain('compass');
    expect(member).toContain('care-plan');
    expect(member).toContain('week');
  });

  it('keeps the adults’ pages from anyone else, and from everyone until the household is known', () => {
    for (const viewer of [{ role: 'contact', admin: false }, null]) {
      const ids = visibleGroups(viewer).flatMap((g) => g.sections.map((s) => s.id));
      expect(ids).not.toContain('care-plan');
      expect(ids).not.toContain('week');
      expect(ids).not.toContain('storage');
      expect(ids).toContain('account');
    }
  });

  it('sends the addresses that moved to the page that holds them now', () => {
    expect(SETTINGS_MOVED).toEqual({ personal: 'calendars', 'work-feed': 'calendars', 'calendar-feeds': 'calendars', 'family-space': 'week' });
    for (const to of Object.values(SETTINGS_MOVED)) expect(isSettingsSection(to)).toBe(true);
  });
});
