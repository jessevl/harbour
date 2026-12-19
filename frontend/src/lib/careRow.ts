/**
 * @file careRow.ts
 * @description What the calendar's Care row says per child and day: the care's words ("School · After-school", "De Berkhof", "At Oma’s"), the dot before them for who drops off at the start of the day and the dot after for who picks up at its end (the day's first drop-off and last pick-up that include the child; none when the child has none, as after-school care collects from school), and the whole line in a sentence for assistive technology ("Nina: School, After-school. Drop-off Jelle 08:25, pick-up Mila 17:45"). A handoff of several children counts for each. Pure, so the row, the lanes and the tests agree.
 * A day with the morning and the afternoon in different places is two stacked items ("items"): the title is the place or the kind, the line under it says Full day, Morning or Afternoon, and the drop-off dot sits on the first item, the pick-up dot on the last.
 * Used by: features/calendar/useCareBands and ui/CareRow.
 */
import type { CareDay, Handoff } from '@/api/careTypes';
import type { Hue } from '@/api/types';
import { childHalves } from '@/lib/careBands';
import { minutesOf, type CareAxis } from '@/lib/careWeek';
import type { PeopleById } from '@/ui/care/careWords';

/** Who does a handoff: a person, nobody yet ("?"), or a helper who has been asked. */
export interface CareDot {
  /** The person's initial; "?" for nobody. */
  initial: string;
  /** The person's hue; null for nobody. */
  hue: Hue | null;
  asked: boolean;
}

/** One place of the day, drawn as a planned dinner is: its title, and under it which part of the day with the dots of drop-off and pick-up. */
export interface CareRowItem {
  key: string;
  /** The block the item opens. */
  block: string;
  /** The place or the kind: "De Berkhof", "At Oma’s". */
  title: string;
  /** "Full day", "Morning" or "Afternoon". */
  part: string;
  hue: Hue;
  /** Only on the first item of the day. */
  drop: CareDot | null;
  /** Only on the last item of the day. */
  pick: CareDot | null;
}

export interface CareRowLine {
  key: string;
  child: string;
  /** The child's first name, for the row where several children share a day. */
  name: string;
  /** The block the line opens: the child's first of the day. */
  block: string;
  /** The place per half day, "School · After-school". */
  words: string;
  hue: Hue;
  drop: CareDot | null;
  pick: CareDot | null;
  /** The places of the day, one or two, top to bottom. */
  items: CareRowItem[];
  /** The line in full words, for its accessible name and tooltip. */
  full: string;
}

const dotOf = (handoff: Handoff | undefined, people: PeopleById): CareDot | null => {
  if (!handoff) return null;
  const by = handoff.by ? people.get(handoff.by) : undefined;
  // A handoff keeps its person while a helper is asked (the Yes gives it to her), so asked is drawn whoever it names.
  const asked = handoff.state === 'asked';
  if (handoff.by === null || !by) return { initial: '?', hue: null, asked };
  return { initial: by.initial, hue: by.hue, asked };
};

/** "Drop-off Jelle 08:25", "pick-up: nobody yet", "pick-up 17:45: asked, no answer yet". */
function handoffPart(label: string, handoff: Handoff | undefined, people: PeopleById): string {
  if (!handoff) return '';
  if (handoff.state === 'asked') return `${label} ${handoff.time}: asked, no answer yet`;
  const by = handoff.by ? people.get(handoff.by) : undefined;
  if (!by) return `${label}: nobody yet`;
  return `${label} ${by.name} ${handoff.time}`;
}

const PART_WORDS = { day: 'Full day', am: 'Morning', pm: 'Afternoon' } as const;

const isAtOurHome = (kind: string | undefined): boolean => kind === 'home' || kind === 'helper-ours';

/** A child's line for a day, or null when they have no care that day. */
export function careRowLine(day: CareDay, child: string, people: PeopleById, axis: CareAxis, placeNames: ReadonlyMap<string, string>): CareRowLine | null {
  const items = childHalves(day, child, people, axis, placeNames);
  const first = items[0];
  if (!first) return null;
  const mine = day.handoffs.filter((h) => h.children.includes(child)).sort((a, b) => minutesOf(a.time) - minutesOf(b.time));
  // Care at home has no drop-off or pick-up: a day that starts or ends in it has no dot on that side.
  const blocks = day.blocks.filter((b) => b.child === child).sort((a, b) => minutesOf(a.from) - minutesOf(b.from));
  const dropHandoff = isAtOurHome(blocks[0]?.kind) ? undefined : mine.find((h) => h.kind === 'drop');
  const pickHandoff = isAtOurHome(blocks.at(-1)?.kind) ? undefined : [...mine].reverse().find((h) => h.kind === 'pick');
  const name = people.get(child)?.name ?? '';
  const words = items.map((i) => i.words).join(' · ');
  const parts = [handoffPart('Drop-off', dropHandoff, people), handoffPart('pick-up', pickHandoff, people)].filter((p) => p !== '');
  const full = `${name}: ${items.map((i) => i.words).join(', ')}.${parts.length > 0 ? ` ${parts.join(', ')}` : ''}`;
  const drop = dotOf(dropHandoff, people);
  const pick = dotOf(pickHandoff, people);
  return {
    key: `care-row-${day.date}-${child}`,
    child,
    name: name.trim().split(/\s+/)[0] ?? name,
    block: first.block,
    words,
    hue: first.hue,
    drop,
    pick,
    items: items.map((item, i) => ({ key: item.key, block: item.block, title: item.words, part: PART_WORDS[item.part], hue: item.hue, drop: i === 0 ? drop : null, pick: i === items.length - 1 ? pick : null })),
    full,
  };
}
