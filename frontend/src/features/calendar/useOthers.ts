/**
 * @file useOthers.ts
 * @description The ids of the household's people who are not the signed-in person, whom the Mine and Work views switch off.
 * Used by: the view switch in the bar and the `v` shortcut.
 */
import type { Person } from '@/api/types';
import { useHouseholdStore } from '@/stores/householdStore';
import { useMePerson } from '@/stores/mePerson';

const NO_PEOPLE: Person[] = [];

/** The people who are not me, whom Mine and Work switch off. */
export function useOthers(): string[] {
  const people = useHouseholdStore((s) => s.household?.people ?? NO_PEOPLE);
  const me = useMePerson();
  return people.filter((p) => (p.role === 'adult' || p.role === 'kid') && p.id !== me?.id).map((p) => p.id);
}
