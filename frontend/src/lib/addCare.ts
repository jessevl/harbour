/**
 * @file addCare.ts
 * @description What Add care turns its choices into: the rules to preview and save. One rule per chosen weekday (a morning and an afternoon of the same day are one block), with the times from the place's hours or, where there are none, from the care day (start to midday, midday to end); the handoffs per weekday with their defaults (the drop-off by whoever already does it that weekday in the plan, else the person adding; the pick-up by the helper whose block follows); and the debounce of the live preview.
 * Used by: Add care and its preview.
 */
import type { CareKindId } from '@/generated/careKinds';
import type { CarePlace, CarePlan, CareSettings, Half, RuleDraft } from '@/api/careTypes';
import { minutesOf } from '@/lib/careWeek';
import { pickedWeekdays, type Pick } from '@/lib/halfDays';

/** The preview waits this long after the last change before it asks the server. */
export const PREVIEW_DEBOUNCE_MS = 200;

/** How long a handoff takes unless the person says otherwise. */
export const HANDOFF_MINUTES = 15;
export const HANDOFF_MINUTES_MIN = 5;
export const HANDOFF_MINUTES_MAX = 120;

/** A length typed into a field, kept in the range the server accepts. */
export function clampMinutes(value: number): number {
  if (!Number.isFinite(value)) return HANDOFF_MINUTES;
  return Math.min(HANDOFF_MINUTES_MAX, Math.max(HANDOFF_MINUTES_MIN, Math.round(value)));
}

export interface HandoffChoice {
  dropBy: string | null;
  dropTime: string;
  dropMinutes: number;
  pickBy: string | null;
  pickTime: string;
  pickMinutes: number;
}

export interface AddCareChoices {
  child: string;
  kind: CareKindId;
  place: string;
  /** Helpers for a helper kind, the adult for home. */
  people: string[];
  picks: Pick[];
  weeks: 'every' | 'A' | 'B';
  start: string;
  end: string;
  termOnly: boolean;
  handoffs: Record<number, HandoffChoice>;
  /** Editing only: a weekday's block keeps its own times while its halves and place stay as they were. */
  keep?: Record<number, { halves: Half[]; place: string; from: string; to: string }>;
}

const clock = (minutes: number): string => `${String(Math.floor(minutes / 60)).padStart(2, '0')}:${String(minutes % 60).padStart(2, '0')}`;

/** "08:30" minus five minutes: the usual margin before a block for the drop-off. */
export function minusMinutes(time: string, by: number): string {
  return clock(Math.max(0, minutesOf(time) - by));
}

/** The times of the block on `weekday`: the place's hours for it, else the care day's halves. */
export function blockTimes(weekday: number, halves: readonly Half[], place: CarePlace | undefined, day: CareSettings['day']): { from: string; to: string } {
  const hours = place?.hours.find((h) => h.weekdays.includes(weekday) && !h.group) ?? place?.hours.find((h) => h.weekdays.includes(weekday));
  const both = halves.length === 2;
  const morning = halves[0] === 'am';
  if (hours) {
    if (both) return { from: hours.from, to: hours.to };
    if (morning && minutesOf(hours.from) < minutesOf(day.midday)) return { from: hours.from, to: minutesOf(hours.to) < minutesOf(day.midday) ? hours.to : day.midday };
    if (!morning && minutesOf(hours.to) > minutesOf(day.midday)) return { from: minutesOf(hours.from) > minutesOf(day.midday) ? hours.from : day.midday, to: hours.to };
  }
  if (both) return { from: day.start, to: day.end };
  return morning ? { from: day.start, to: day.midday } : { from: day.midday, to: day.end };
}

/** The halves of a weekday among the picks, in day order. */
function halvesOf(picks: readonly Pick[], weekday: number): Half[] {
  return (['am', 'pm'] as const).filter((half) => picks.some((p) => p.weekday === weekday && p.half === half));
}

/** The handoffs a weekday starts with: whoever does the child's drop-off that weekday today, and the helper whose block follows. */
export function defaultHandoff(plan: CarePlan | null, child: string, weekday: number, times: { from: string; to: string }, me: string): HandoffChoice {
  const rules = (plan?.rules ?? []).filter((r) => r.child === child && r.weekday === weekday && !r.draft);
  const dropBy = rules.find((r) => r.drop?.by)?.drop?.by ?? me;
  const following = rules.find((r) => r.kind.startsWith('helper') && r.people && r.people.length > 0 && minutesOf(r.from) >= minutesOf(times.to) - 30);
  return { dropBy, dropTime: minusMinutes(times.from, 5), dropMinutes: HANDOFF_MINUTES, pickBy: following?.people?.[0] ?? null, pickTime: times.to, pickMinutes: HANDOFF_MINUTES };
}

/** The handoffs of each chosen weekday: the defaults from the plan, with what the person changed on top. */
export function handoffsFor(picks: readonly Pick[], place: CarePlace | undefined, day: CareSettings['day'], plan: CarePlan | null, child: string, me: string, changes: Record<number, Partial<HandoffChoice>>): Record<number, HandoffChoice> {
  const result: Record<number, HandoffChoice> = {};
  for (const weekday of pickedWeekdays(picks)) {
    const times = blockTimes(weekday, halvesOf(picks, weekday), place, day);
    result[weekday] = { ...defaultHandoff(plan, child, weekday, times, me), ...changes[weekday] };
  }
  return result;
}

/** The rules the choices make: one per chosen weekday. */
/** Care in our own home (a parent at home, a helper who comes to us) has no drop-off or pick-up. */
export const atOurHome = (kind: string): boolean => kind === 'home' || kind === 'helper-ours';

export function rulesFromChoices(choices: AddCareChoices, places: readonly CarePlace[], day: CareSettings['day']): RuleDraft[] {
  const place = places.find((p) => p.id === choices.place);
  return pickedWeekdays(choices.picks).map((weekday) => {
    const halves = halvesOf(choices.picks, weekday);
    const kept = choices.keep?.[weekday];
    const { from, to } = kept && kept.place === choices.place && kept.halves.join() === halves.join() ? kept : blockTimes(weekday, halves, place, day);
    const handoff = choices.handoffs[weekday];
    const rule: RuleDraft = {
      child: choices.child,
      weekday,
      kind: choices.kind,
      ...(choices.place && choices.kind !== 'home' && !choices.kind.startsWith('helper') ? { place: choices.place } : {}),
      ...(choices.people.length > 0 && (choices.kind === 'home' || choices.kind.startsWith('helper')) ? { people: choices.people } : {}),
      halves,
      from,
      to,
      weeks: choices.weeks,
      start: choices.start,
      end: choices.end || null,
      termOnly: choices.termOnly,
      drop: handoff && !atOurHome(choices.kind) ? { time: handoff.dropTime || minusMinutes(from, 5), by: handoff.dropBy, minutes: clampMinutes(handoff.dropMinutes) } : null,
      pick: handoff && !atOurHome(choices.kind) ? { time: handoff.pickTime || to, by: handoff.pickBy, minutes: clampMinutes(handoff.pickMinutes) } : null,
    };
    return rule;
  });
}

/** Whether the choices are enough to preview: a child, some halves, and a place or people where the kind needs one. */
export function readyToPreview(choices: AddCareChoices): boolean {
  if (choices.picks.length === 0 || choices.child === '' || choices.start === '') return false;
  if (choices.kind === 'home' || choices.kind.startsWith('helper')) return choices.people.length > 0;
  return choices.place !== '';
}

/** Runs `run` once, `wait` ms after the last call; each call cancels the one before. */
export function debounced<A extends unknown[]>(run: (...args: A) => void, wait = PREVIEW_DEBOUNCE_MS): { call: (...args: A) => void; cancel: () => void } {
  let timer: ReturnType<typeof setTimeout> | null = null;
  const cancel = () => {
    if (timer) clearTimeout(timer);
    timer = null;
  };
  return {
    call: (...args) => {
      cancel();
      timer = setTimeout(() => {
        timer = null;
        run(...args);
      }, wait);
    },
    cancel,
  };
}
