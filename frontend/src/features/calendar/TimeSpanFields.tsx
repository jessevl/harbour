/**
 * @file TimeSpanFields.tsx
 * @description From and To of a new event's hours on Frameer's time fields, where the end may be on the next day: a To earlier than From ends the next day, and a slot dragged to the bottom of a day ends at 00:00 the next day; either way "next day" stands beside To. Moving From keeps the length, past midnight too. To's list holds the whole day, so an end after midnight can be picked as well as typed. Values are minutes after midnight of the start day (spanTimes).
 * Used by: the drag popover and the phone's new-event sheet.
 */
import { TimeField } from '@frameer/components/ui/date';
import { clockOf } from '@/lib/calendarDates';
import { endAt, endsNextDay, fromMoved, minutesOfClock, type MinuteSpan } from './spanTimes';

interface Props {
  value: MinuteSpan;
  onChange: (span: MinuteSpan) => void;
  hideLabels?: boolean;
  className?: string;
}

export function TimeSpanFields({ value, onChange, hideLabels = false, className = '' }: Props) {
  const nextDay = endsNextDay(value);
  return (
    <div className={`flex flex-wrap items-end gap-2 ${className}`}>
      <TimeField className="w-[7.5rem] max-md:w-[8.5rem]" label="From" hideLabel={hideLabels} value={clockOf(value.from)} onChange={(next) => next && onChange(fromMoved(value, minutesOfClock(next)))} />
      <span aria-hidden="true" className="flex h-9 items-center text-[var(--ink-3)] max-md:h-11">
        –
      </span>
      <TimeField className="w-[7.5rem] max-md:w-[8.5rem]" label="To" hideLabel={hideLabels} value={clockOf(value.to)} onChange={(next) => next && onChange({ from: value.from, to: endAt(value.from, minutesOfClock(next)) })} />
      {nextDay ? (
        <span data-testid="next-day" className="flex h-9 items-center text-[12.5px] text-[var(--ink-2)] max-md:h-11">
          next day
        </span>
      ) : null}
    </div>
  );
}
