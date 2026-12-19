/**
 * @file eventOrigin.ts
 * @description The one origin line of an event: where it came from, always in the same place in its panel. The care plan names its children ("From Nina's care plan"); a mail gives the server's line ("From a mail from De Berkhof") with its thread only for someone who reads that mail; everything else takes the line the server gives its calendar for this viewer ("Your calendar", "Family calendar", "Mila's calendar · read-only", "Outlook (work) · read-only").
 * Used by: the event panel.
 */
import type { CalCollection, Instance } from '@/api/davTypes';
import type { Person } from '@/api/types';

export interface Origin {
  line: string;
  /** The mail thread to link to, or null when there is none or the viewer does not read it. */
  thread: string | null;
}

/** "Nina's", "Thomas'". */
function possessive(name: string): string {
  return name.endsWith('s') ? `${name}’` : `${name}’s`;
}

/** "From Nina's care plan", "From Nina and Tim's care plan", or "From the care plan" when the children are unknown here. */
export function carePlanLine(children: readonly string[], people: readonly Person[]): string {
  const names = children.flatMap((id) => people.find((person) => person.id === id)?.name ?? []);
  if (names.length === 0) return 'From the care plan';
  const joined = names.length === 1 ? (names[0] ?? '') : `${names.slice(0, -1).join(', ')} and ${names[names.length - 1] ?? ''}`;
  return `From ${possessive(joined)} care plan`;
}

export function originOf(instance: Pick<Instance, 'source' | 'plan'>, collection: Pick<CalCollection, 'origin' | 'name'> | undefined, people: readonly Person[]): Origin {
  if (instance.plan) return { line: carePlanLine(instance.plan.children, people), thread: null };
  if (instance.source) return { line: instance.source.label, thread: instance.source.thread || null };
  return { line: collection?.origin || collection?.name || 'A calendar', thread: null };
}
