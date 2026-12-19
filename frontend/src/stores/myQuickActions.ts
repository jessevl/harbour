/**
 * @file myQuickActions.ts
 * @description The signed-in person's quick actions on a mail row, kept on the person so every device they sign in on has the same row: read from their own entry of the household (the defaults of lib/quickActions while they have none, or before the household has loaded), and changed at once on this screen while `PATCH /api/household/people/{id}` saves them. A save the server refuses puts the previous choice back and says so; of several quick saves only the last answer is taken, so an older one never undoes a newer pick.
 * Used by: the thread row (RowTray) and Settings › Mail list (QuickActionsSettings).
 */
import { toastError } from '@frameer/components';
import { patchPerson, type Household, type QuickActionChoice } from '@/api';
import { DEFAULT_QUICK_ACTIONS } from '@/lib/quickActions';
import { useAuthStore } from './authStore';
import { useHouseholdStore } from './householdStore';

/** The household with `id`'s quick actions set (undefined: back to the defaults). */
export function withQuickActions(household: Household, id: string, choice: QuickActionChoice | undefined): Household {
  return {
    ...household,
    people: household.people.map((person) => {
      if (person.id !== id) return person;
      if (choice) return { ...person, quickActions: choice };
      const rest = { ...person };
      delete rest.quickActions;
      return rest;
    }),
  };
}

/** The person's own choice in the household, or undefined when they have none. */
export function selectQuickActions(household: Household | null, me: string | null | undefined): QuickActionChoice | undefined {
  return me ? household?.people.find((person) => person.id === me)?.quickActions : undefined;
}

/** The signed-in person's quick actions, the defaults while they have chosen none. */
export function useQuickActions(): Readonly<QuickActionChoice> {
  const me = useAuthStore((s) => s.me?.id);
  return useHouseholdStore((s) => selectQuickActions(s.household, me)) ?? DEFAULT_QUICK_ACTIONS;
}

let saving = 0;

/** Shows `choice` at once and saves it on the person; null goes back to the defaults. */
export async function saveQuickActions(choice: QuickActionChoice | null): Promise<void> {
  const me = useAuthStore.getState().me?.id;
  const store = useHouseholdStore.getState();
  const household = store.household;
  if (!me || !household) return;
  const before = selectQuickActions(household, me);
  const turn = ++saving;
  store.setHousehold(withQuickActions(household, me, choice ?? undefined));
  try {
    const person = await patchPerson(me, { quickActions: choice });
    const now = useHouseholdStore.getState().household;
    if (turn === saving && now) useHouseholdStore.getState().setHousehold(withQuickActions(now, me, person.quickActions));
  } catch {
    const now = useHouseholdStore.getState().household;
    if (turn !== saving || !now) return;
    useHouseholdStore.getState().setHousehold(withQuickActions(now, me, before));
    toastError('Your quick actions could not be saved. Try again.');
  }
}
