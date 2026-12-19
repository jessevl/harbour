/**
 * @file mePerson.ts
 * @description The signed-in person as the household knows them (name, initial, hue, role, admin), or, until the household has loaded, as the auth record describes them with a neutral hue. Pure `meAsPerson` and a hook around it.
 * Used by: the rail's avatar, the account menu, the Settings pages and list, and the people screens.
 */
import type { Household, Person } from '@/api';
import { useAuthStore, type Me } from './authStore';
import { selectPerson, useHouseholdStore } from './householdStore';

/** The household's entry for `me`, or a stand-in built from the auth record (gray, an adult without admin rights) while the household is not there yet. */
export function meAsPerson(me: Me | null, household: Household | null): Person | null {
  if (!me) return null;
  return (
    selectPerson(household, me.id) ?? {
      id: me.id,
      name: me.name,
      initial: me.initial,
      hue: 'gray',
      role: 'adult',
      admin: false,
      email: me.email,
      hasSignIn: true,
      birthDate: '',
      schoolGroup: '',
    }
  );
}

export function useMePerson(): Person | null {
  const me = useAuthStore((s) => s.me);
  const household = useHouseholdStore((s) => s.household);
  return meAsPerson(me, household);
}

/** Who decides which Settings pages show: the signed-in person once the household is in, null before (lib/settingsSections). */
export function useSettingsViewer(): { role: string; admin: boolean } | null {
  const me = useAuthStore((s) => s.me);
  const household = useHouseholdStore((s) => s.household);
  const person = household && me ? selectPerson(household, me.id) : null;
  return person ? { role: person.role, admin: person.admin } : null;
}
