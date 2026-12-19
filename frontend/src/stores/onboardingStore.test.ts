/**
 * @file onboardingStore.test.ts
 * @description The onboarding rules outside the flow: "Finish setting up" is offered to an adult whose onboarding is saved and not done (never to someone with nothing saved, a kid or a helper); a sign-in opens onboarding only while it is in progress; and what the device loaded or saved wins over the auth record it holds, while that record answers for anything not loaded yet.
 */
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { OnboardingProgress } from '@/api/onboardingApi';
import { offersFinishing, opensAtSignIn, progressFor, useOnboardingStore } from './onboardingStore';

const api = vi.hoisted(() => ({ load: vi.fn(), save: vi.fn(() => Promise.resolve()) }));
vi.mock('@/api/onboardingApi', () => ({ loadOnboarding: api.load, saveOnboarding: api.save, heldOnboarding: () => null }));

const at = (status: OnboardingProgress['status'], step = 'email'): OnboardingProgress => ({ step, status, choices: {} });

beforeEach(() => {
  vi.clearAllMocks();
  useOnboardingStore.setState({ known: {} });
});

describe('offersFinishing', () => {
  it('offers it to an adult who put it off or has not finished', () => {
    expect(offersFinishing(at('later'), 'adult')).toBe(true);
    expect(offersFinishing(at('in-progress', 'welcome'), 'adult')).toBe(true);
  });

  it('does not offer it once done, with nothing saved, or to kids and helpers', () => {
    expect(offersFinishing(at('done', 'done'), 'adult')).toBe(false);
    expect(offersFinishing(null, 'adult')).toBe(false);
    expect(offersFinishing(at('later'), 'kid')).toBe(false);
    expect(offersFinishing(at('later'), 'contact')).toBe(false);
    expect(offersFinishing(at('later'), undefined)).toBe(false);
  });
});

describe('opensAtSignIn', () => {
  it('opens onboarding only while it is in progress', () => {
    expect(opensAtSignIn(at('in-progress', 'welcome'))).toBe(true);
    expect(opensAtSignIn(at('later'))).toBe(false);
    expect(opensAtSignIn(at('done', 'done'))).toBe(false);
    expect(opensAtSignIn(null)).toBe(false);
  });
});

describe('progressFor', () => {
  it('prefers what was loaded or saved here, and falls back to the held auth record', () => {
    const held = vi.fn(() => at('in-progress', 'welcome'));
    expect(progressFor({}, 'p1', held)).toEqual(at('in-progress', 'welcome'));
    expect(progressFor({ p1: at('done', 'done') }, 'p1', held)).toEqual(at('done', 'done'));
    expect(progressFor({ p1: null }, 'p1', held)).toBeNull();
    expect(progressFor({ p2: at('done', 'done') }, 'p1', held)).toEqual(at('in-progress', 'welcome'));
  });

  it('keeps what the flow saves and loads, by person', async () => {
    await useOnboardingStore.getState().save('p1', at('later'));
    expect(api.save).toHaveBeenCalledWith(at('later'));
    expect(useOnboardingStore.getState().known.p1).toEqual(at('later'));
    api.load.mockResolvedValue(at('done', 'done'));
    await useOnboardingStore.getState().load('p1');
    expect(useOnboardingStore.getState().known.p1).toEqual(at('done', 'done'));
  });
});
