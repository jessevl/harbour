/**
 * @file PlaceHoursFields.tsx
 * @description The two repeating parts of the place editor: the opening hours (a row of weekday buttons with from and to times and, for a school, an optional group) and the closed days entered by hand (a from, a to and a label). Rows are added and removed here; the editor owns the lists.
 * Used by: the place editor.
 */
import { DateRangeFields, TimeRangeFields } from '@frameer/components/ui/date';
import type { ClosedDays, PlaceHours } from '@/api/careTypes';
import { useToday } from '@/lib/useToday';
import { FIELD, OUTLINE, QUIET } from '@/ui/care/careClasses';

const WEEKDAY_NAMES = ['Mon', 'Tue', 'Wed', 'Thu', 'Fri'] as const;

export function HoursFields({ hours, onChange }: { hours: PlaceHours[]; onChange: (hours: PlaceHours[]) => void }) {
  const set = (index: number, patch: Partial<PlaceHours>) => onChange(hours.map((row, i) => (i === index ? { ...row, ...patch } : row)));
  return (
    <fieldset className="flex flex-col gap-2">
      <legend className="mb-1 text-[13px] text-[var(--ink-2)]">Opening hours</legend>
      {hours.map((row, index) => (
        <div key={index} role="group" aria-label={`Hours, row ${index + 1}`} className="flex flex-wrap items-center gap-2">
          <span className="inline-flex gap-1">
            {WEEKDAY_NAMES.map((name, i) => {
              const day = i + 1;
              const on = row.weekdays.includes(day);
              return (
                <button key={name} type="button" aria-pressed={on} onClick={() => set(index, { weekdays: on ? row.weekdays.filter((d) => d !== day) : [...row.weekdays, day].sort() })} className={`h-8 min-w-9 rounded-full px-2 text-xs font-medium outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] ${on ? 'bg-[var(--coral-soft)] text-[var(--coral-ink)] shadow-[inset_0_0_0_1px_var(--coral-line)]' : 'border border-[var(--line-2)] text-[var(--ink-2)]'}`}>
                  {name}
                </button>
              );
            })}
          </span>
          <TimeRangeFields from={row.from || null} to={row.to || null} hideLabels onChange={(range) => set(index, { from: range.from ?? row.from, to: range.to ?? row.to })} />
          <input aria-label="Group (optional)" placeholder="Group" value={row.group ?? ''} onChange={(event) => set(index, event.target.value ? { group: event.target.value } : { group: undefined })} className={`${FIELD} w-24 px-2`} />
          <button type="button" aria-label={`Remove hours, row ${index + 1}`} onClick={() => onChange(hours.filter((_, i) => i !== index))} className={QUIET}>
            Remove
          </button>
        </div>
      ))}
      <button type="button" onClick={() => onChange([...hours, { weekdays: [1, 2, 3, 4, 5], from: '08:30', to: '15:00' }])} className={`${OUTLINE} self-start`}>
        Add hours
      </button>
    </fieldset>
  );
}

export function ClosedDaysFields({ days, onChange }: { days: ClosedDays[]; onChange: (days: ClosedDays[]) => void }) {
  const today = useToday();
  const set = (index: number, patch: Partial<ClosedDays>) => onChange(days.map((row, i) => (i === index ? { ...row, ...patch } : row)));
  return (
    <fieldset className="flex flex-col gap-2">
      <legend className="mb-1 text-[13px] text-[var(--ink-2)]">Closed days entered by hand</legend>
      {days.map((row, index) => (
        <div key={index} role="group" aria-label={`Closed days, row ${index + 1}`} className="flex flex-wrap items-center gap-2">
          <DateRangeFields from={row.from || null} to={row.to || null} today={today} hideLabels labels={{ from: 'Closed from', to: 'Closed to' }} onChange={(range) => set(index, { from: range.from ?? '', to: range.to ?? '' })} />
          <input aria-label="Label" placeholder="Christmas" value={row.label} onChange={(event) => set(index, { label: event.target.value })} className={`${FIELD} w-36 px-2`} />
          <button type="button" aria-label={`Remove closed days, row ${index + 1}`} onClick={() => onChange(days.filter((_, i) => i !== index))} className={QUIET}>
            Remove
          </button>
        </div>
      ))}
      <button type="button" onClick={() => onChange([...days, { from: '', to: '', label: '' }])} className={`${OUTLINE} self-start`}>
        Add closed days
      </button>
    </fieldset>
  );
}
