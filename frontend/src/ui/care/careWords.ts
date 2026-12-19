/**
 * @file careWords.ts
 * @description The words of care: the kinds' labels with `{helper}`, `{helpers}` filled from the helpers' names ("Oma at ours", "At Oma and Opa’s"), names joined the household's way ("Nina, Tim and Pip"), a handoff in a sentence ("Jelle drops off Nina and Tim", "Nobody picks up Tim yet"), and the helpers' short names. A helper's short name is the first word of their name ("Oma Rie" is "Oma"), as the helper page greets by the last.
 * Used by: the care week and its day panel, the plan and the care blocks.
 */
import { CARE_KIND_BY_ID, type CareKindId } from '@/generated/careKinds';
import type { Handoff } from '@/api/careTypes';
import type { Person } from '@/api/types';

/** "Oma" for "Oma Rie". */
export function shortName(name: string): string {
  return name.trim().split(/\s+/)[0] ?? name;
}

/** "Nina", "Nina and Tim", "Nina, Tim and Pip". */
export function joinNames(names: readonly string[]): string {
  if (names.length <= 1) return names[0] ?? '';
  return `${names.slice(0, -1).join(', ')} and ${names[names.length - 1]}`;
}

export type PeopleById = ReadonlyMap<string, Person>;

export function peopleById(people: readonly Person[]): PeopleById {
  return new Map(people.map((p) => [p.id, p]));
}

/** The names a kind's label may use: `helper` is the first helper, `helpers` all of them ("Oma and Opa"). */
export interface KindNames {
  helper: string;
  helpers: string;
}

export function kindNames(people: PeopleById, ids: readonly string[]): KindNames {
  const names = ids.map((id) => shortName(people.get(id)?.name ?? '')).filter((n) => n !== '');
  return { helper: names[0] ?? 'Family', helpers: joinNames(names) || 'Family' };
}

/** A kind's label ("Oma and Opa at ours") or its short form ("Oma at ours"). */
export function kindWords(kind: CareKindId, names: KindNames, form: 'label' | 'short' = 'short'): string {
  return CARE_KIND_BY_ID[kind][form].replace('{helpers}', names.helpers).replace('{helper}', names.helper).replace('{person}', names.helper);
}

/** "Jelle drops off Nina and Tim", "Nobody picks up Tim yet"; a done one says who has them. */
export function handoffWords(handoff: Handoff, people: PeopleById): string {
  const kids = joinNames(handoff.children.map((id) => people.get(id)?.name ?? ''));
  const who = handoff.by ? (people.get(handoff.by)?.name ?? 'Someone') : null;
  if (handoff.state === 'done' && who) return `${who} has ${kids}`;
  const verb = handoff.kind === 'drop' ? 'drops off' : 'picks up';
  return who ? `${who} ${verb} ${kids}` : `Nobody ${verb} ${kids} yet`;
}
