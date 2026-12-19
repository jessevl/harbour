/**
 * @file onboardingStore.ts
 * @description What this device knows of the signed-in person's onboarding: the progress in their auth record (as the sign-in or the start's refresh brought it) until the flow loads or saves a newer one, which is kept here by person. The pure rules on top say when Settings and the command palette offer "Finish setting up" (an adult whose onboarding is saved and not done) and when a sign-in opens onboarding (an onboarding in progress, such as the one the server offers a new admin or an invited adult).
 * Used by: the onboarding flow, Settings › Account, the command palette and the sign-in form.
 */
import { create } from 'zustand';
import { devtools } from 'zustand/middleware';
import type { Role } from '@/api';
import { heldOnboarding, loadOnboarding, saveOnboarding, type OnboardingProgress } from '@/api/onboardingApi';

interface OnboardingState {
  /** Progress loaded or saved on this device, by person id. */
  known: Record<string, OnboardingProgress | null>;
  /** Reads the person's progress from the server (a fresh auth record) and keeps it. */
  load: (personId: string) => Promise<OnboardingProgress | null>;
  /** Keeps the progress at once and saves it; a failed save rejects and keeps it here all the same (the next step saves again). */
  save: (personId: string, progress: OnboardingProgress) => Promise<void>;
}

export const useOnboardingStore = create<OnboardingState>()(
  devtools(
    (set) => ({
      known: {},
      load: async (personId) => {
        const progress = await loadOnboarding();
        set((s) => ({ known: { ...s.known, [personId]: progress } }), false, 'load');
        return progress;
      },
      save: async (personId, progress) => {
        set((s) => ({ known: { ...s.known, [personId]: progress } }), false, 'save');
        await saveOnboarding(progress);
      },
    }),
    { name: 'OnboardingStore' },
  ),
);

/** The person's progress as this device knows it: loaded or saved here, else as their auth record holds it. */
export function progressFor(known: Record<string, OnboardingProgress | null>, personId: string, held: (id: string) => OnboardingProgress | null = heldOnboarding): OnboardingProgress | null {
  return personId in known ? (known[personId] ?? null) : held(personId);
}

/** Whether to offer "Finish setting up": an adult who has started or was offered onboarding (saved) and has not finished it. Nobody with nothing saved is nagged (the people of a household that existed before onboarding did). */
export function offersFinishing(progress: OnboardingProgress | null, role: Role | undefined): boolean {
  return role === 'adult' && progress !== null && progress.status !== 'done';
}

/** Whether a sign-in opens onboarding: it is in progress (offered by the server, or left mid-way without "I'll do this later"). */
export function opensAtSignIn(progress: OnboardingProgress | null): boolean {
  return progress?.status === 'in-progress';
}

/** The signed-in person's progress, following what the flow loads and saves. */
export function useOnboardingProgress(personId: string): OnboardingProgress | null {
  const known = useOnboardingStore((s) => s.known);
  return personId ? progressFor(known, personId) : null;
}
