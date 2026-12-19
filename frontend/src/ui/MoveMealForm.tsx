/**
 * @file MoveMealForm.tsx
 * @description "Move to another day…" of a dinner: pick a day and the dinner goes there. One dinner a day, so a day that has one already is refused in words instead of overwriting it. Writes through the sync queue, so it shows at once and works offline. It is a form, not a confirmation: on Meals it is a sub-view of the side panel (`?edit=move`), on a phone a sheet, and in the calendar a dialog (the calendar's panel shows the event).
 * Used by: DinnerCell and Meals.
 */
import { useState } from 'react';
import { DateField } from '@frameer/components';
import type { Meal } from '@/api/davTypes';
import { longDayLabel, nowIn } from '@/lib/calendarDates';
import { useHouseholdStore } from '@/stores/householdStore';
import { queueMeal } from '@/sync/dav/operations';
import { CareFormFrame, type FormHost } from '@/ui/care/CareFormFrame';
import { PRIMARY, QUIET } from '@/ui/care/careClasses';

interface Props {
  meal: Meal;
  /** The days that have a dinner already. */
  taken: ReadonlySet<string>;
  onClose: () => void;
  /** Called after the dinner was moved, before `onClose`; Meals uses it to leave the editor of the old day too. */
  onMoved?: () => void;
  host?: FormHost;
}

export function MoveMealForm({ meal, taken, onClose, onMoved, host }: Props) {
  const tz = useHouseholdStore((s) => s.household?.timeZone ?? 'Europe/Amsterdam');
  const [day, setDay] = useState(meal.date);
  const refused = day !== meal.date && taken.has(day);
  const fields = { dish: meal.dish, cook: meal.cook, verb: meal.verb, anyone: meal.anyone, noCooking: meal.noCooking, reason: meal.reason };
  return (
    <CareFormFrame onClose={onClose} title="Move dinner to another day" host={host}>
      <div className="flex flex-col gap-3.5">
        <DateField label="Day" value={day} onChange={(next) => next && setDay(next)} today={nowIn(tz).date} quick />
        {refused ? (
          <p role="alert" className="text-[13px] text-[var(--ink)]">
            {longDayLabel(day)} has a dinner already.
          </p>
        ) : null}
        <div className="flex items-center justify-end gap-2">
          <button type="button" onClick={onClose} className={QUIET}>
            Cancel
          </button>
          <button
            type="button"
            disabled={day === meal.date || refused}
            onClick={() => {
              void queueMeal({ ...fields, date: day }, meal);
              if (onMoved) onMoved();
              else onClose();
            }}
            className={PRIMARY}
          >
            Move
          </button>
        </div>
      </div>
    </CareFormFrame>
  );
}
