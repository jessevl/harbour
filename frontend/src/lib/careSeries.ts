/**
 * @file careSeries.ts
 * @description The care in the plan as series: rules made together share a `series` and are listed, edited and removed as one ("Nina · De Berkhof · Mon to Thu, full days · from 1 Sep"). Pure functions for the list and its words, for the choices an Edit starts from, for the day a change or a stop starts by default, and for the requests a changed series turns into. The API changes a rule per weekday, so a weekday taken out becomes a delete from the date, a weekday added a new rule from the date, and the others a change from the date (the old rule ends the day before, so past days never change).
 * Used by: the plan's care list, Add care (editing) and Remove care.
 */
import type { CarePlace, PlanRule, RuleDraft } from '@/api/careTypes';
import { addDays } from '@/lib/calendarDates';
import { HANDOFF_MINUTES, type AddCareChoices, type HandoffChoice } from '@/lib/addCare';
import { closedRange, weekdayWords } from '@/lib/carePlaces';

export interface CareSeries {
  series: string;
  child: string;
  draft: boolean;
  rules: PlanRule[];
}

/** The plan's rules (drafts included) grouped by series, in the order the server sends them. */
export function groupSeries(rules: readonly PlanRule[], drafts: readonly PlanRule[]): CareSeries[] {
  const result: CareSeries[] = [];
  for (const rule of [...rules, ...drafts]) {
    const key = rule.series || rule.id;
    let found = result.find((s) => s.series === key && s.draft === rule.draft);
    if (!found) {
      found = { series: key, child: rule.child, draft: rule.draft, rules: [] };
      result.push(found);
    }
    found.rules.push(rule);
  }
  return result;
}

const halvesWords = (rules: readonly PlanRule[]): string => {
  const sets = new Set(rules.map((r) => r.halves.join('+')));
  if (sets.size !== 1) return 'some half days';
  const only = rules[0]?.halves.join('+');
  return only === 'am' ? 'mornings' : only === 'pm' ? 'afternoons' : 'full days';
};

/** "Mon to Thu, full days · from 1 Sep" (with "until …", "week A" and "draft" where they apply). */
export function seriesWhen(series: CareSeries): string {
  const first = series.rules[0];
  const parts = [`${weekdayWords(series.rules.map((r) => r.weekday))}, ${halvesWords(series.rules)}`];
  if (first) parts.push(`from ${closedRange({ from: first.start, to: first.start })}`);
  const ends = series.rules.map((r) => r.end).filter((e): e is string => !!e);
  const last = ends.sort().at(-1);
  if (last && ends.length === series.rules.length) parts.push(`until ${closedRange({ from: last, to: last })}`);
  if (first && first.weeks !== 'every') parts.push(`week ${first.weeks}`);
  if (series.draft) parts.push('draft');
  return parts.join(' · ');
}

/** Where the care is: the place's name, or the people. */
export function seriesWhere(series: CareSeries, places: readonly CarePlace[], names: ReadonlyMap<string, string>, kindLabel: string): string {
  const first = series.rules[0];
  if (first?.place) return places.find((p) => p.id === first.place)?.name ?? kindLabel;
  const people = (first?.people ?? []).map((id) => names.get(id) ?? '').filter((n) => n !== '');
  return people.length > 0 ? people.join(' and ') : kindLabel;
}

/** A series that has not started, or a draft: it is changed and removed whole, not from a date. */
export function isWhole(series: CareSeries, today: string): boolean {
  return series.draft || series.rules.every((r) => r.start > today);
}

const weekdayOf = (date: string): number => ((new Date(`${date}T12:00:00Z`).getUTCDay() + 6) % 7) + 1;

/** The next day after today that the series runs on (or its first day when that is later). */
export function nextRunDay(series: CareSeries, today: string): string {
  const days = new Set(series.rules.map((r) => r.weekday));
  const first = series.rules.map((r) => r.start).sort()[0] ?? '';
  let day = addDays(today, 1);
  for (let i = 0; i < 7 && !days.has(weekdayOf(day)); i++) day = addDays(day, 1);
  return first > day ? first : day;
}

/** The choices Add care starts from when it edits a series. */
export function choicesFromSeries(series: CareSeries, changeFrom: string): { choices: AddCareChoices; changes: Record<number, Partial<HandoffChoice>> } {
  const first = series.rules[0];
  const changes: Record<number, Partial<HandoffChoice>> = {};
  const keep: NonNullable<AddCareChoices['keep']> = {};
  for (const r of series.rules) {
    changes[r.weekday] = {
      ...(r.drop ? { dropBy: r.drop.by, dropTime: r.drop.time, dropMinutes: r.drop.minutes ?? HANDOFF_MINUTES } : {}),
      ...(r.pick ? { pickBy: r.pick.by, pickTime: r.pick.time, pickMinutes: r.pick.minutes ?? HANDOFF_MINUTES } : {}),
    };
    keep[r.weekday] = { halves: r.halves, place: r.place ?? '', from: r.from, to: r.to };
  }
  const choices: AddCareChoices = {
    child: series.child,
    kind: first?.kind ?? 'day',
    place: first?.place ?? '',
    people: first?.people ?? [],
    picks: series.rules.flatMap((r) => r.halves.map((half) => ({ weekday: r.weekday, half }))).sort((a, b) => a.weekday - b.weekday || (a.half === 'am' ? -1 : 1)),
    weeks: first?.weeks ?? 'every',
    start: changeFrom,
    end: first?.end ?? '',
    termOnly: first?.termOnly ?? true,
    handoffs: {},
    keep,
  };
  return { choices, changes };
}

export interface SeriesChange {
  /** Rules whose weekday was taken out: ended the day before `from`, or deleted. */
  remove: string[];
  /** Rules that stay: changed from the date (or in place for a whole series). */
  patch: { id: string; body: Record<string, unknown> }[];
  /** Weekdays added: new rules starting at the date. */
  create: RuleDraft[];
}

/** The requests that turn the old series into the drafted rules, from `from` on (empty for a whole series: in place). */
export function seriesChange(series: CareSeries, drafted: readonly RuleDraft[], from: string): SeriesChange {
  const change: SeriesChange = { remove: [], patch: [], create: [] };
  for (const old of series.rules) if (!drafted.some((d) => d.weekday === old.weekday)) change.remove.push(old.id);
  for (const d of drafted) {
    const old = series.rules.find((r) => r.weekday === d.weekday);
    if (!old) {
      change.create.push(d);
      continue;
    }
    // `from` in a body is the block's start time when it looks like one; the date is `fromDate`.
    const body: Record<string, unknown> = { kind: d.kind, place: d.place ?? '', people: d.people ?? [], halves: d.halves, from: d.from, to: d.to, weeks: d.weeks, end: d.end, termOnly: d.termOnly, drop: d.drop, pick: d.pick };
    if (from) body.fromDate = from;
    else body.start = d.start;
    change.patch.push({ id: old.id, body });
  }
  return change;
}
