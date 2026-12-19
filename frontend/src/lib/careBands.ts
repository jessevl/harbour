/**
 * @file careBands.ts
 * @description The care week's half days for the calendar's Care row and lanes: per child and day the care of the morning and of the afternoon in words (a block's label, else the place's name, else the kind's: "De Rozenhoek", "After-school", "At Oma’s"), one item when both halves are the same care; and the line for helpers and adults who are away ("Oma and Opa away", "Jelle away"), which stays in the all-day row. Never timed: the drop-off and pick-up events show at their own times. Pure, so the views and the tests agree.
 * Used by: lib/careRow and features/calendar/useCareBands.
 */
import type { CareBlock, CareDay, Half } from '@/api/careTypes';
import type { Hue } from '@/api/types';
import { CARE_KIND_BY_ID } from '@/generated/careKinds';
import { blockWords, minutesOf, type CareAxis } from '@/lib/careWeek';
import { joinNames, shortName, type PeopleById } from '@/ui/care/careWords';

export interface CareItemSpec {
  key: string;
  child: string;
  /** The block the item opens: the first of its half. */
  block: string;
  /** The care's words ("De Rozenhoek", "After-school"). */
  words: string;
  hue: Hue;
  /** Which part of the day it covers: the whole day, the morning or the afternoon. */
  part: 'day' | 'am' | 'pm';
}

const nameOf = (people: PeopleById, id: string): string => shortName(people.get(id)?.name ?? '');

/** The halves a block covers: its own, else the ones its times fall in. */
function halvesOf(block: CareBlock, axis: CareAxis): Half[] {
  if (block.halves.length > 0) return block.halves;
  const out: Half[] = [];
  if (minutesOf(block.from) < axis.midday) out.push('am');
  if (minutesOf(block.to) > axis.midday) out.push('pm');
  return out;
}

/** A child's care on a day as half-day items: one per half, or one when both halves are the same care. */
export function childHalves(day: CareDay, child: string, people: PeopleById, axis: CareAxis, placeNames: ReadonlyMap<string, string> = new Map()): CareItemSpec[] {
  const blocks = day.blocks.filter((b) => b.child === child).sort((a, b) => minutesOf(a.from) - minutesOf(b.from));
  const wordsOf = (b: CareBlock): string => b.label || (b.place ? placeNames.get(b.place) : undefined) || blockWords(b, people);
  const halves = (['am', 'pm'] as const).map((half) => {
    const inHalf = blocks.filter((b) => halvesOf(b, axis).includes(half));
    return { half, blocks: inHalf, words: [...new Set(inHalf.map(wordsOf))].join(', ') };
  });
  const item = (part: { blocks: CareBlock[]; words: string }, key: CareItemSpec['part']): CareItemSpec[] => {
    const first = part.blocks[0];
    return first ? [{ key: `care-${day.date}-${child}-${key}`, child, block: first.key, words: part.words, hue: CARE_KIND_BY_ID[first.kind].hue, part: key }] : [];
  };
  const [am, pm] = halves;
  if (am && pm && am.blocks.length > 0 && am.words === pm.words) return item(am, 'day');
  return halves.flatMap((part) => item(part, part.half));
}

/** "Oma and Opa away", one per group of helpers away that day (none on a day without care), then "Jelle away" for the adults away that day (`adults`, from the week's away days). */
export function awayLines(day: CareDay | undefined, people: PeopleById, adults: readonly string[] = []): string[] {
  const helpers = (day?.helpers ?? []).filter((h) => h.state === 'away' && h.helpers.length > 0).map((h) => `${joinNames(h.helpers.map((id) => nameOf(people, id)))} away`);
  const named = adults.map((id) => nameOf(people, id)).filter((n) => n !== '');
  return named.length > 0 ? [...helpers, `${joinNames(named)} away`] : helpers;
}
