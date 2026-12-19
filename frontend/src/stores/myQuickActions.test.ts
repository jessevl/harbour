/**
 * @file myQuickActions.test.ts
 * @description The signed-in person's quick actions: the defaults until they choose (and before the household loads), their own choice from their entry, a save that shows at once and keeps the server's answer, a refused save that puts the previous choice back and says so, and quick saves where only the last answer counts.
 * @vitest-environment jsdom
 */
import { act, renderHook } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { Household, QuickActionChoice } from '@/api';
import { DEFAULT_QUICK_ACTIONS } from '@/lib/quickActions';
import { useAuthStore } from './authStore';
import { useHouseholdStore } from './householdStore';
import { saveQuickActions, selectQuickActions, useQuickActions, withQuickActions } from './myQuickActions';

const api = vi.hoisted(() => ({ patchPerson: vi.fn() }));
const toast = vi.hoisted(() => ({ toastError: vi.fn() }));
vi.mock('@/api', async (original) => ({ ...(await original<object>()), patchPerson: api.patchPerson }));
vi.mock('@frameer/components', () => toast);
vi.mock('@/sync/answerCache', () => ({ putAnswer: vi.fn(() => Promise.resolve()), getAnswer: vi.fn(() => Promise.resolve(null)), clearAnswers: vi.fn(() => Promise.resolve()) }));

const person = (id: string, quickActions?: QuickActionChoice) => ({ id, name: id, initial: id[0] ?? '?', hue: 'blue' as const, role: 'adult' as const, admin: false, email: '', hasSignIn: true, birthDate: '', schoolGroup: '', ...(quickActions ? { quickActions } : {}) });
const household = (mine?: QuickActionChoice): Household => ({ id: 'h', name: 'Home', timeZone: 'Europe/Amsterdam', people: [person('me', mine), person('mila')] });
const starOnly: QuickActionChoice = { hover: ['star'], swipeRight: null, swipeLeft: 'delete' };
const mine = () => selectQuickActions(useHouseholdStore.getState().household, 'me');

beforeEach(() => {
  vi.clearAllMocks();
  useAuthStore.setState({ me: { id: 'me', email: 'me@example.org', name: 'Me', initial: 'M' } });
  useHouseholdStore.setState({ household: household() });
});

describe('reading', () => {
  it('gives the defaults until the person chooses, and before the household loads', () => {
    expect(renderHook(() => useQuickActions()).result.current).toBe(DEFAULT_QUICK_ACTIONS);
    useHouseholdStore.setState({ household: null });
    expect(renderHook(() => useQuickActions()).result.current).toBe(DEFAULT_QUICK_ACTIONS);
  });
  it('gives the person’s own choice, never another’s', () => {
    useHouseholdStore.setState({ household: { ...household(starOnly), people: [person('me', starOnly), person('mila', { hover: [], swipeRight: null, swipeLeft: null })] } });
    expect(renderHook(() => useQuickActions()).result.current).toEqual(starOnly);
  });
  it('sets and clears one person’s choice', () => {
    const set = withQuickActions(household(), 'me', starOnly);
    expect(selectQuickActions(set, 'me')).toEqual(starOnly);
    expect(selectQuickActions(set, 'mila')).toBeUndefined();
    expect('quickActions' in (withQuickActions(set, 'me', undefined).people[0] ?? {})).toBe(false);
  });
});

describe('saving', () => {
  it('shows the choice at once and keeps the server’s answer', async () => {
    let answer: (value: unknown) => void = () => undefined;
    api.patchPerson.mockReturnValue(new Promise((resolve) => (answer = resolve)));
    const saved = saveQuickActions(starOnly);
    expect(mine()).toEqual(starOnly);
    expect(api.patchPerson).toHaveBeenCalledWith('me', { quickActions: starOnly });
    await act(async () => {
      answer(person('me', starOnly));
      await saved;
    });
    expect(mine()).toEqual(starOnly);
  });
  it('goes back to the defaults with null', async () => {
    useHouseholdStore.setState({ household: household(starOnly) });
    api.patchPerson.mockResolvedValue(person('me'));
    await saveQuickActions(null);
    expect(api.patchPerson).toHaveBeenCalledWith('me', { quickActions: null });
    expect(mine()).toBeUndefined();
  });
  it('puts the previous choice back when the server refuses, and says so', async () => {
    useHouseholdStore.setState({ household: household(starOnly) });
    api.patchPerson.mockRejectedValue(new Error('400'));
    await saveQuickActions({ hover: ['spam'], swipeRight: null, swipeLeft: null });
    expect(mine()).toEqual(starOnly);
    expect(toast.toastError).toHaveBeenCalledOnce();
  });
  it('takes only the last of several quick saves', async () => {
    const answers: Array<(value: unknown) => void> = [];
    api.patchPerson.mockImplementation(() => new Promise((resolve) => answers.push(resolve)));
    const last: QuickActionChoice = { hover: ['archive'], swipeRight: null, swipeLeft: null };
    const first = saveQuickActions(starOnly);
    const second = saveQuickActions(last);
    answers[1]?.(person('me', last));
    await second;
    answers[0]?.(person('me', starOnly));
    await first;
    expect(mine()).toEqual(last);
  });
  it('does nothing signed out', async () => {
    useAuthStore.setState({ me: null });
    await saveQuickActions(starOnly);
    expect(api.patchPerson).not.toHaveBeenCalled();
  });
});
