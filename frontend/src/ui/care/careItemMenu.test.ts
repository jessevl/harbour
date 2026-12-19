/**
 * @file careItemMenu.test.ts
 * @description A care item's menu: the care day for everyone, the dialogs, the usual week and Remove care for adults only, and each runs its action.
 * Used by: the test run.
 */
import { describe, expect, it, vi } from 'vitest';
import { careItemMenu } from './careItemMenu';

describe('careItemMenu', () => {
  it('gives an adult the care day and the usual week', () => {
    const openDay = vi.fn();
    const changeUsualWeek = vi.fn();
    const items = careItemMenu({ adult: true, openDay, changeUsualWeek });
    expect(items.map((i) => i.id)).toEqual(['care-day', 'usual-week']);
    items.forEach((i) => i.onClick());
    expect(openDay).toHaveBeenCalled();
    expect(changeUsualWeek).toHaveBeenCalled();
  });

  it('adds Ill, Swap and Remove for an adult, and Remove only with a rule', () => {
    const [sick, swap, remove] = [vi.fn(), vi.fn(), vi.fn()];
    const base = { adult: true, openDay: vi.fn(), changeUsualWeek: vi.fn(), sick, swap };
    const items = careItemMenu({ ...base, remove });
    expect(items.map((i) => i.id)).toEqual(['care-day', 'sick', 'swap', 'usual-week', 'remove']);
    expect(items.at(-1)?.variant).toBe('danger');
    items.forEach((i) => i.onClick());
    expect([sick, swap, remove].every((f) => f.mock.calls.length === 1)).toBe(true);
    expect(careItemMenu(base).map((i) => i.id)).not.toContain('remove');
  });

  it('gives a kid the care day alone', () => {
    expect(careItemMenu({ adult: false, openDay: vi.fn(), changeUsualWeek: vi.fn(), sick: vi.fn(), swap: vi.fn(), remove: vi.fn() }).map((i) => i.id)).toEqual(['care-day']);
  });
});

describe('careItemMenu: icons', () => {
  it('gives every item a line icon', () => {
    const items = careItemMenu({ adult: true, openDay: vi.fn(), changeUsualWeek: vi.fn(), sick: vi.fn(), swap: vi.fn(), remove: vi.fn() });
    expect(items.filter((i) => !i.line).map((i) => i.id)).toEqual([]);
  });
});
