/**
 * @file eventKind.ts
 * @description The three kinds of things on the calendar, each drawn one way: *yours*, real events with owners (solid in the person's colour, gray with dots for several); *open*, an event that still needs a person (gray with "Who?"); *context*, what to plan around that nobody here acts on: another person's work meetings, anything the viewer may only see as busy, and the blocks of the care plan. Context is drawn as a background band or a gray block and is never opened, dragged or resized as an event. Pure, so every view and the panel agree.
 * Used by: the calendar's looks (features/calendar/looks.ts) and through them every calendar view.
 */
import type { CalCollection, Instance } from '@/api/davTypes';

export type EventKind = 'yours' | 'open' | 'context';

/** The kind of an instance for the signed-in person `me`. An unknown calendar (a window that came before the list) is judged by the instance alone. */
export function eventKind(instance: Pick<Instance, 'open' | 'level'>, collection: Pick<CalCollection, 'work' | 'owner' | 'computed'> | undefined, me: string | null): EventKind {
  // The care plan's computed calendar: its blocks say where a child is; a hand-off nobody does yet still needs a person.
  if (collection?.computed === 'care') return instance.open === true ? 'open' : 'context';
  if (instance.open === true) return 'open';
  if (collection?.work === true && collection.owner !== '' && collection.owner !== me) return 'context';
  // Busy (with or without the coarse place) says only that someone is taken: there is nothing to open.
  if (instance.level === 'busy' || instance.level === 'busy-place') return 'context';
  return 'yours';
}
