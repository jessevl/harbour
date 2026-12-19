/**
 * @file RepeatField.tsx
 * @description The value of the Repeat row of the event panels: how often (does not repeat, every day, week, month or year), every how many, the weekdays of a weekly repeat, a monthly repeat on the day of the month or on the nth weekday, and how it ends (never, on a day, after a number of times). It reads and writes the RRULE value through `rruleEdit`, so an untouched rule is never rewritten; a rule the field cannot show (set by another calendar app) is shown in words and left alone. The server keeps the other parts of the event as they were.
 * Used by: the event panel and the new event panel.
 */
import { Select } from '@frameer/components';
import { DateField } from '@frameer/components/ui/date';
import { addDays } from '@/lib/calendarDates';
import { describeRepeat } from '@/lib/repeatWords';
import { WEEKDAY_CODES, WEEKDAY_NAMES, buildRule, freshRule, isLastWeekday, nthOf, parseRule, weekdayOf, type RepeatFreq, type RepeatRule } from '@/lib/rruleEdit';
import { FIELD } from '@/ui/fields';

interface Props {
  /** The RRULE value, empty for an event that does not repeat. */
  value: string;
  onChange: (rrule: string) => void;
  /** The day the series starts on, or the occurrence shown: the weekday and the nth weekday come from it. */
  day: string;
  allDay: boolean;
  /** The zone the event keeps its times in. */
  tzid: string;
  today: string;
}

const FREQ_OPTIONS = [
  { value: '', label: 'Does not repeat' },
  { value: 'DAILY', label: 'Every day' },
  { value: 'WEEKLY', label: 'Every week' },
  { value: 'MONTHLY', label: 'Every month' },
  { value: 'YEARLY', label: 'Every year' },
];
const UNITS: Record<RepeatFreq, string> = { DAILY: 'day', WEEKLY: 'week', MONTHLY: 'month', YEARLY: 'year' };
const ORDINALS: Record<number, string> = { 1: 'first', 2: 'second', 3: 'third', 4: 'fourth', 5: 'fifth', [-1]: 'last' };

const NUMBER = `${FIELD} w-16 text-center`;
const PILL = 'h-8 w-8 rounded-full text-[12.5px] font-medium outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] max-md:h-11 max-md:w-11';

export function RepeatField({ value, onChange, day, allDay, tzid, today }: Props) {
  const parsed = parseRule(value, tzid);
  if (parsed.kind === 'other') {
    return (
      <span data-testid="repeat-field" title="Set by another calendar app; Harbour keeps it as it is">
        {describeRepeat(value)}
      </span>
    );
  }
  const rule = parsed.kind === 'rule' ? parsed.rule : null;
  const emit = (next: RepeatRule | null) => onChange(buildRule(next, { day, allDay, tzid }));
  const change = (patch: Partial<RepeatRule>) => rule && emit({ ...rule, ...patch });

  const monthlyOptions = [
    { value: 'day', label: `On day ${Number(day.slice(8, 10))}` },
    ...(nthOf(day) <= 4 ? [{ value: String(nthOf(day)), label: `On the ${ORDINALS[nthOf(day)]} ${WEEKDAY_NAMES[weekdayOf(day)]}` }] : []),
    ...(isLastWeekday(day) ? [{ value: '-1', label: `On the last ${WEEKDAY_NAMES[weekdayOf(day)]}` }] : []),
  ];
  const monthlyValue = rule?.monthly.kind === 'weekday' ? String(rule.monthly.n) : 'day';

  return (
    <div data-testid="repeat-field" className="flex min-w-0 flex-col gap-2">
      <Select
        aria-label="Repeat"
        value={rule?.freq ?? ''}
        onChange={(freq) => emit(freq === '' ? null : freshRule(freq as RepeatFreq, day))}
        options={FREQ_OPTIONS}
      />
      {rule ? (
        <>
          <label className="flex items-center gap-2 text-sm text-[var(--ink-2)]">
            Every
            <input
              type="number"
              min={1}
              max={99}
              inputMode="numeric"
              value={rule.interval}
              aria-label="Repeat every"
              onChange={(event) => change({ interval: Math.min(99, Math.max(1, Math.floor(Number(event.target.value)) || 1)) })}
              className={NUMBER}
            />
            {UNITS[rule.freq]}
            {rule.interval === 1 ? '' : 's'}
          </label>
          {rule.freq === 'WEEKLY' ? (
            <div role="group" aria-label="Repeat on" className="flex flex-wrap gap-1">
              {WEEKDAY_CODES.map((code) => {
                const on = (rule.weekdays.length > 0 ? rule.weekdays : [weekdayOf(day)]).includes(code);
                return (
                  <button
                    key={code}
                    type="button"
                    aria-pressed={on}
                    aria-label={WEEKDAY_NAMES[code]}
                    onClick={() => {
                      const now = rule.weekdays.length > 0 ? rule.weekdays : [weekdayOf(day)];
                      const next = on ? now.filter((d) => d !== code) : [...now, code];
                      if (next.length > 0) change({ weekdays: WEEKDAY_CODES.filter((d) => next.includes(d)) });
                    }}
                    className={`${PILL} ${on ? 'bg-[var(--active)] text-[var(--ink)]' : 'border border-[var(--line-2)] text-[var(--ink-2)] hover:bg-[var(--hover)]'}`}
                  >
                    {(WEEKDAY_NAMES[code] ?? code).slice(0, 1)}
                  </button>
                );
              })}
            </div>
          ) : null}
          {rule.freq === 'MONTHLY' ? (
            <Select
              aria-label="Repeat monthly on"
              value={monthlyOptions.some((o) => o.value === monthlyValue) ? monthlyValue : 'day'}
              onChange={(by) => change({ monthly: by === 'day' ? { kind: 'day' } : { kind: 'weekday', n: Number(by) } })}
              options={monthlyOptions}
            />
          ) : null}
          <Select
            aria-label="Repeat ends"
            value={rule.end.kind}
            onChange={(kind) => change({ end: kind === 'until' ? { kind: 'until', day: addDays(day, 90) } : kind === 'count' ? { kind: 'count', count: 10 } : { kind: 'never' } })}
            options={[
              { value: 'never', label: 'Never ends' },
              { value: 'until', label: 'Ends on a day' },
              { value: 'count', label: 'Ends after a number of times' },
            ]}
          />
          {rule.end.kind === 'until' ? (
            <DateField label="Last day" today={today} min={day} value={rule.end.day} onChange={(last) => last && change({ end: { kind: 'until', day: last } })} className="w-full" />
          ) : null}
          {rule.end.kind === 'count' ? (
            <label className="flex items-center gap-2 text-sm text-[var(--ink-2)]">
              <input
                type="number"
                min={1}
                max={999}
                inputMode="numeric"
                value={rule.end.count}
                aria-label="Repeat times"
                onChange={(event) => change({ end: { kind: 'count', count: Math.min(999, Math.max(1, Math.floor(Number(event.target.value)) || 1)) } })}
                className={NUMBER}
              />
              times
            </label>
          ) : null}
        </>
      ) : null}
    </div>
  );
}
