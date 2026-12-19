/**
 * @file WhenRows.tsx
 * @description The day and time rows of the event panels, on Frameer's property grid. The Day field spans both value columns, so it is as wide as From and To together, which sit on the row below. A timed event's time row has "Remove time", which makes it all-day; an all-day event shows a dashed "Add time" chip, which gives the next half hour and an hour. A To earlier than From ends the next day (To's list holds the whole day), and moving From keeps the length, past midnight too (spanTimes). An event that ends on another day shows a day and a time for each end, and an all-day event over several days shows its first and last day. The value is in the panel's own terms (`endDay` is the day the event ends on, the last day for an all-day one); the callers turn it into their draft.
 * Used by: the event panel and the new event panel.
 */
import { AddChip } from '@frameer/components/ui/PanelSection';
import { PropertyRow } from '@frameer/components/ui/PropertyRow';
import { DateField, DateRangeFields, DateTimeField, TimeField } from '@frameer/components/ui/date';
import { clockEndSet, clockStartSet } from './spanTimes';

export interface WhenValue {
  day: string;
  /** The day the event ends on; for an all-day event, its last day. */
  endDay: string;
  /** `HH:MM`; empty for an all-day event. */
  start: string;
  end: string;
}

interface Props {
  value: WhenValue;
  today: string;
  onChange: (patch: Partial<WhenValue>) => void;
  onRemoveTime: () => void;
  onAddTime: () => void;
}

const REMOVE = 'h-8 flex-shrink-0 rounded-full px-2.5 text-[13px] text-[var(--ink-2)] outline-none hover:bg-[var(--hover)] hover:text-[var(--ink)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] max-md:h-11';

export function WhenRows({ value, today, onChange, onRemoveTime, onAddTime }: Props) {
  const allDay = value.start === '';
  const remove = (
    <button type="button" onClick={onRemoveTime} className={REMOVE}>
      Remove time
    </button>
  );
  if (allDay) {
    return (
      <>
        {value.endDay > value.day ? (
          <PropertyRow line="today" tone="grey" label="Days" testId="prop-day">
            <DateRangeFields from={value.day} to={value.endDay} today={today} labels={{ from: 'From', to: 'To' }} onChange={(range) => range.from && onChange({ day: range.from, endDay: range.to && range.to >= range.from ? range.to : range.from })} className="w-full" />
          </PropertyRow>
        ) : (
          <PropertyRow line="today" tone="grey" label="Day" testId="prop-day">
            <DateField label="Day" hideLabel today={today} quick value={value.day} onChange={(day) => day && onChange({ day, endDay: day })} className="w-full" />
          </PropertyRow>
        )}
        <AddChip label="Add time" onClick={onAddTime} className="col-span-3" />
      </>
    );
  }
  if (value.endDay > value.day) {
    // Ends on another day (after midnight): the time range stops at 23:59, so each end is a day and a time; "Remove time" sits on its own line under them (beside the field it cut "Fri 11 Dec" off).
    return (
      <>
        <PropertyRow line="today" tone="grey" label="Starts" testId="prop-day">
          <DateTimeField label="Starts" hideLabel today={today} value={{ date: value.day, time: value.start }} onChange={(v) => v && onChange({ day: v.date, start: v.time })} className="w-full" />
        </PropertyRow>
        <PropertyRow tone="grey" label="Ends" testId="prop-time">
          <DateTimeField label="Ends" hideLabel today={today} min={{ date: value.day, time: value.start }} value={{ date: value.endDay, time: value.end }} onChange={(v) => v && onChange({ endDay: v.date, end: v.time })} className="min-w-0 flex-1" />
        </PropertyRow>
        <div className="col-span-3 -mt-0.5 flex justify-end">{remove}</div>
      </>
    );
  }
  return (
    <>
      <PropertyRow line="today" tone="grey" label="Day" testId="prop-day">
        <DateField label="Day" hideLabel today={today} quick value={value.day} onChange={(day) => day && onChange({ day, endDay: day })} className="w-full" />
      </PropertyRow>
      <PropertyRow
        tone="grey"
        label="Time"
        testId="prop-time"
        second={<TimeField label="To" hideLabel value={value.end} onChange={(to) => to && onChange(clockEndSet(value, to))} className="w-full" />}
      >
        <TimeField label="From" hideLabel value={value.start} onChange={(from) => from && onChange(clockStartSet(value, from))} className="w-full" />
      </PropertyRow>
      <div className="col-span-3 -mt-0.5 flex justify-end">{remove}</div>
    </>
  );
}
