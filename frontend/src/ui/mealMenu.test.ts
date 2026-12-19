/**
 * @file mealMenu.test.ts
 * @description A dinner's menu: nothing for a kid or an unplanned day; for an adult, Change, Who cooks as one row of avatars, the adults and Anyone (one chosen), No cooking as a check that stays open, Move to another day and Clear.
 * Used by: the test run.
 */
import { describe, expect, it, vi } from 'vitest';
import type { Meal } from '@/api/davTypes';
import type { Person } from '@/api/types';
import { mealMenu } from './mealMenu';

const person = (id: string, name: string, role: Person['role']): Person => ({ id, name, initial: name.charAt(0), hue: 'blue', role, admin: false, email: '', hasSignIn: true, birthDate: '', schoolGroup: '' });
const people = [person('j', 'Jelle', 'adult'), person('m', 'Mila', 'adult'), person('n', 'Nina', 'kid')];
const meal = (over: Partial<Meal> = {}): Meal => ({ id: 'm1', date: '2026-11-09', dish: 'Pasta pesto', cook: 'j', verb: 'cooks', anyone: false, noCooking: false, reason: '', ...over });
const actions = () => ({ change: vi.fn(), setCook: vi.fn(), setNoCooking: vi.fn(), moveDay: vi.fn(), clear: vi.fn() });

describe('mealMenu', () => {
  it('is empty for a kid and for a day with no dinner', () => {
    expect(mealMenu(meal(), people, false, actions())).toEqual([]);
    expect(mealMenu(undefined, people, true, actions())).toEqual([]);
    expect(mealMenu(meal({ dish: '' }), people, true, actions())).toEqual([]);
  });

  it('lists Change, Who cooks, No cooking, Move and Clear for an adult', () => {
    const items = mealMenu(meal(), people, true, actions());
    expect(items.map((i) => i.id)).toEqual(['change', 'cook', 'no-cooking', 'move', 'clear']);
    expect(items.find((i) => i.id === 'clear')?.variant).toBe('danger');
  });

  it('offers the adults and Anyone, with the cook checked', () => {
    const cook = mealMenu(meal({ cook: 'm' }), people, true, actions()).find((i) => i.id === 'cook');
    expect(cook?.choices).toMatchObject({ kind: 'avatar', multiple: false });
    expect(cook?.line).toBe('meal');
    expect((cook?.choices?.options ?? []).map((c) => `${c.label}:${c.on}`)).toEqual(['Jelle:false', 'Mila:true', 'Anyone:false']);
    const anyone = mealMenu(meal({ cook: '', anyone: true }), people, true, actions()).find((i) => i.id === 'cook');
    expect((anyone?.choices?.options ?? []).filter((c) => c.on).map((c) => c.label)).toEqual(['Anyone']);
  });

  it('makes No cooking a check that keeps the menu open and unchecks the cooks', () => {
    const a = actions();
    const items = mealMenu(meal({ noCooking: true, dish: '', reason: 'At Oma' }), people, true, a);
    const no = items.find((i) => i.id === 'no-cooking');
    expect(no).toMatchObject({ checked: true, checkbox: true, keepOpen: true });
    expect((items.find((i) => i.id === 'cook')?.choices?.options ?? []).some((c) => c.on)).toBe(false);
    no?.onClick();
    expect(a.setNoCooking).toHaveBeenCalledWith(false);
  });

  it('runs Who cooks for a person and for anyone', () => {
    const a = actions();
    const cook = mealMenu(meal(), people, true, a).find((i) => i.id === 'cook');
    cook?.choices?.onToggle('m');
    cook?.choices?.onToggle('anyone');
    expect(a.setCook).toHaveBeenNthCalledWith(1, people[1]);
    expect(a.setCook).toHaveBeenNthCalledWith(2, null);
  });
});
