/**
 * @file calendarMenu.test.ts
 * @description The menu of a calendar row: its items in order, Hide and Show by whether the calendar is shown, the colour row (ten hues, the current one on, no coral) only for someone who may change it, and the actions each item runs.
 */
import { describe, expect, it, vi } from 'vitest';
import { HUES } from '@/api';
import { calendarMenu, familyMenu } from './calendarMenu';

const acts = { showOnly: vi.fn(), toggleShown: vi.fn(), setHue: vi.fn(), settings: vi.fn() };

describe('calendarMenu', () => {
  it('lists Show only this, Hide, Colour and Settings, each with an icon', () => {
    const items = calendarMenu({ hue: 'blue' }, true, true, acts);
    expect(items.map((i) => i.label)).toEqual(['Show only this', 'Hide', 'Colour', 'Settings']);
    expect(items.every((i) => i.line)).toBe(true);
  });

  it('says Show for a calendar that is hidden, and leaves out Colour when it may not be changed', () => {
    expect(calendarMenu({ hue: 'blue' }, false, false, acts).map((i) => i.label)).toEqual(['Show only this', 'Show', 'Settings']);
  });

  it('offers the ten hues as swatches with the current one on, and never coral', () => {
    const choices = calendarMenu({ hue: 'teal' }, true, true, acts).find((i) => i.id === 'colour')?.choices;
    expect(choices?.kind).toBe('swatch');
    expect(choices?.options.map((o) => o.id)).toEqual([...HUES]);
    expect(choices?.options.filter((o) => o.on).map((o) => o.id)).toEqual(['teal']);
    expect(choices?.options.some((o) => /coral/i.test(o.id))).toBe(false);
  });

  it('saves a different colour and ignores the current one', () => {
    const choices = calendarMenu({ hue: 'teal' }, true, true, acts).find((i) => i.id === 'colour')?.choices;
    choices?.onToggle('teal');
    expect(acts.setHue).not.toHaveBeenCalled();
    choices?.onToggle('pink');
    expect(acts.setHue).toHaveBeenCalledWith('pink');
  });

  it('runs the action of Show only this and Settings', () => {
    const items = calendarMenu({ hue: 'blue' }, true, false, acts);
    items.find((i) => i.id === 'only')?.onClick();
    items.find((i) => i.id === 'settings')?.onClick();
    expect(acts.showOnly).toHaveBeenCalled();
    expect(acts.settings).toHaveBeenCalled();
  });
});

describe('the default reminder', () => {
  const set = vi.fn();
  const menu = () => calendarMenu({ hue: 'blue' }, true, true, acts, { timed: '-PT15M', day: '', set });

  it('is a submenu before Settings, for the calendars the person may change', () => {
    expect(menu().map((i) => i.label)).toEqual(['Show only this', 'Hide', 'Colour', 'Default reminder', 'Settings']);
    expect(calendarMenu({ hue: 'blue' }, true, true, acts).some((i) => i.id === 'reminder')).toBe(false);
  });

  it('checks the current choice of each kind and saves another', () => {
    const kids = menu().find((i) => i.id === 'reminder')?.children ?? [];
    expect(kids.filter((i) => i.checked).map((i) => i.id)).toEqual(['reminder-timed--PT15M', 'reminder-day-none']);
    expect(kids.filter((i) => i.heading).map((i) => i.heading)).toEqual(['Events with a time', 'All-day events']);
    kids.find((i) => i.id === 'reminder-timed--PT1H')?.onClick();
    expect(set).toHaveBeenCalledWith('timed', '-PT1H');
    kids.find((i) => i.id === 'reminder-day-none')?.onClick();
    expect(set).toHaveBeenCalledWith('day', '');
  });

  it('is the only item of the Everyone menu', () => {
    expect(familyMenu({ timed: '', day: '', set }).map((i) => i.label)).toEqual(['Default reminder']);
  });
});
