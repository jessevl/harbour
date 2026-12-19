/**
 * @file careTypes.ts
 * @description The shapes of docs/api/care.md that the care week, the day panel and the plan read: blocks, handoffs, the helpers row, the week and the day, the plan with its usual week, places and the away stretches (helpers' and adults'). Times are wall-clock `HH:MM` in the household's zone, dates `YYYY-MM-DD`. The kinds of care are the generated ids (src/generated/careKinds.ts).
 * Used by: careApi, the care store, the care selectors and the care features.
 */
import type { CareKindId } from '@/generated/careKinds';

export type Half = 'am' | 'pm';

export interface CareChild {
  id: string;
  name: string;
  /** The school group ("group 5"); empty or missing for the youngest. */
  group?: string;
}

/** One child at one kind of care for a stretch of one day. */
export interface CareBlock {
  /** `<date>/<child>/<HHMM>`, stable while the start is. */
  key: string;
  child: string;
  kind: CareKindId;
  place?: string;
  people: string[];
  from: string;
  to: string;
  halves: Half[];
  /** A name that wins over the kind's ("Sports day"). */
  label: string;
  /** Where, when it is not the place ("Sports park West"). */
  where: string;
  /** The UID of the event the block was made for, if any. */
  event: string | null;
  rule: string | null;
  override: string | null;
  reason: string | null;
  state: string | null;
}

export type HandoffState = 'open' | 'asked' | 'set' | 'done';

/** Legs at the same time, of the same kind and by the same person, shown as one. */
export interface Handoff {
  legs: string[];
  time: string;
  kind: 'drop' | 'pick';
  /** The person doing it; null is "Who?". */
  by: string | null;
  children: string[];
  /** Place ids, or a kind of care ("helper-theirs") where there is no place. */
  at: string[];
  where: string;
  event: string | null;
  state: HandoffState;
  doneAt: string | null;
  doneBy: string | null;
}

export interface HelperEntry {
  kind: CareKindId;
  from: string;
  children: string[];
}

/** One group of helpers on one day: free, away, or busy with an entry per kind. */
export interface HelpersDay {
  helpers: string[];
  state: 'free' | 'away' | 'busy';
  entries: HelperEntry[];
}

export interface CareDay {
  date: string;
  blocks: CareBlock[];
  handoffs: Handoff[];
  helpers: HelpersDay[];
}

export interface CareStatus {
  children: number;
  careDays: number;
  openHandoffs: { date: string; time: string }[];
}

/** A date with the adults who are away on it (their away days; helpers are in the day's helpers row). */
export interface AwayDay {
  date: string;
  people: string[];
}

export interface CareWeek {
  from: string;
  to: string;
  version: string;
  children: CareChild[];
  days: CareDay[];
  /** Every day of the seven with adults away; absent in a week a device kept from before away days were for adults. */
  away?: AwayDay[];
  status: CareStatus;
}

/** What the day panel adds to a block. */
export interface BlockPanel {
  drop: { time: string; by: string | null } | null;
  pick: { time: string; by: string | null } | null;
  group?: string;
  leader?: string;
}

export interface CareDayAnswer extends CareDay {
  panel: Record<string, BlockPanel>;
}

/** A morning and an afternoon, or one piece for a full day. A half with no care is left out (`{}` is a day with none). */
export type UsualCell = { am?: CareKindId; pm?: CareKindId } | { full: CareKindId };

export interface PlaceHours {
  weekdays: number[];
  group?: string;
  from: string;
  to: string;
}

export interface ClosedDays {
  from: string;
  to: string;
  label: string;
}

export interface PlaceClosed {
  calendar: string;
  termCalendar: boolean;
  like: string;
  days: ClosedDays[];
}

export interface ExtraDays {
  from: string;
  to: string;
  price: string;
}

export interface CarePlace {
  id: string;
  name: string;
  kind: CareKindId;
  card: string;
  children: string[];
  hours: PlaceHours[];
  closed: PlaceClosed;
  site: string;
  collectsFrom: string;
  group: string;
  leader: string;
  pickupNote: string;
  mail: string;
  invoicesTo: string;
  extraDays: ExtraDays | null;
  nextClosed: ClosedDays | null;
}

/** The fields a person edits on a place. */
export interface PlaceFields {
  name: string;
  kind: CareKindId;
  children: string[];
  hours: PlaceHours[];
  closed: PlaceClosed;
  site: string;
  collectsFrom: string;
  group: string;
  leader: string;
  pickupNote: string;
  mail: string;
  invoicesTo: string;
  extraDays: ExtraDays | null;
}

export interface HelperDay {
  helpers: string[];
  weekday: number;
  kind: CareKindId;
  from: string;
  to: string;
  children: string[];
}

export interface AwayStretch {
  helpers: string[];
  from: string;
  to: string;
}

/** A stretch of away days on the plan's Away card: anyone's, with its id for Remove. */
export interface AwayRow {
  id: string;
  people: string[];
  from: string;
  to: string;
}

export interface PlanPlace {
  place: string;
  children: string[];
  nextClosed: ClosedDays | null;
}

export interface CarePlan {
  /** Per child, five cells (Monday to Friday), for week A and week B; with every-week rules both are the same. */
  usual: { A: Record<string, UsualCell[]>; B: Record<string, UsualCell[]> };
  weeks: 'every' | 'ab';
  careDaysPerWeek: number;
  helperDays: HelperDay[];
  nextAway: AwayStretch | null;
  /** Every stretch of away days from the date on, whoever is away; absent in a plan a device kept from before. */
  away?: AwayRow[];
  places: PlanPlace[];
  /** The rules in force on the date asked, for Add care's defaults. */
  rules?: PlanRule[];
  /** Saved drafts: in the plan, left out of everything else. */
  drafts?: PlanRule[];
}

export interface PlanRule extends RuleDraft {
  id: string;
  series: string;
  follows: boolean;
  draft: boolean;
}

export interface CareClash {
  date: string;
  rule: string;
  with: string;
}

export interface CareSettings {
  day: { start: string; midday: string; end: string; weekdays: number[] };
  children: string[];
  termCalendar: string;
}

/** A fact is `kind` and the values of that kind (care.md, "Sick days"). */
export interface Fact {
  kind: string;
  [key: string]: unknown;
}

export interface CareAsk {
  id: string;
  from: string;
  to: string[];
  kind: 'sick' | 'rule' | 'handoff';
  date: string;
  children: string[];
  text: string;
  state: 'asked' | 'yes' | 'no' | 'withdrawn';
}

/** A prepared mail: the draft in Compose, or a mailto: link when there is no mail account to draft in. */
export interface PreparedMail {
  draft?: string;
  mailto?: string;
}

export interface SickOption {
  kind: 'helper' | 'adult';
  helpers?: string[];
  person?: string;
  selected: boolean;
  facts: Fact[];
}

export interface SickSheetData {
  blocks: CareBlock[];
  options: SickOption[];
  moves: Handoff[];
  mail: { template: string; to: string[]; subject: string; place: string } | null;
}

export interface SickChoice {
  child: string;
  date: string;
  stays: { kind: 'helper'; helpers: string[] } | { kind: 'adult'; person: string };
  tellPlace: boolean;
  move: boolean;
}

export interface SickResult extends PreparedMail {
  drafts: PreparedMail[];
}

/** A rule as Add care sends it: one child, one weekday, one block. */
export interface RuleDraft {
  child: string;
  weekday: number;
  kind: CareKindId;
  place?: string;
  people?: string[];
  halves: Half[];
  from: string;
  to: string;
  weeks: 'every' | 'A' | 'B';
  start: string;
  end: string | null;
  termOnly: boolean;
  /** `minutes` is how long the handoff takes (5 to 120); missing means 15. */
  drop: { time: string; by: string | null; minutes?: number } | null;
  pick: { time: string; by: string | null; minutes?: number } | null;
}

export interface PreviewAnswer {
  week: string;
  blocks: { date: string; kind: CareKindId; from: string; to: string; new: boolean }[];
  taken: { weekday: number; am: CareKindId | null; pm: CareKindId | null }[];
  halvesPerWeek: number;
  minutesPerWeek: number;
  clashes: { date: string; with: string }[];
  asks: { to: string[]; kind: string; weekdays: number[]; handoff: string; time: string; from: string }[];
}

