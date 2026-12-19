/**
 * @file FamilyBand.tsx
 * @description The Family band pinned under the hours of Day and Week: the Care rows and the Dinner row folded into one disclosure so the hours keep the room. The label column holds the toggle (a chevron and "Family", `aria-expanded`). Collapsed, the band is one slim line per day: the dots of the children who have care that day (a school glyph before them), the dinner's dish cut short with a plate before it, and, when the Show care handoffs switch is off, how many drop-offs and pick-ups still need a person. Expanded, it shows the Care row of each child and the Dinner row as before. The choice is kept per device (calendarPrefsStore); it starts collapsed.
 * Used by: the time grid (Day and Week).
 */
import type { ReactNode } from 'react';
import { LineIcon } from '@frameer/icons/LineIcon';
import type { Meal } from '@/api/davTypes';
import type { Person } from '@/api/types';
import { useCalendarPrefs } from '@/stores/calendarPrefsStore';
import { CareRow, type CareLineItem } from './CareRow';
import { DinnerCell } from './DinnerCell';
import { PersonAvatar } from './PersonAvatar';

interface Props {
  days: readonly string[];
  columns: string;
  people: readonly Person[];
  meals: readonly Meal[];
  canEditMeals: boolean;
  onMeal: (date: string, meal: Meal | undefined) => void;
  careLines?: ReadonlyMap<string, readonly CareLineItem[]> | undefined;
  careKids?: readonly string[] | undefined;
  /** Open drop-offs and pick-ups per day that the switch keeps off the grid. */
  openHandoffs?: ReadonlyMap<string, number> | undefined;
}

const mealText = (meal: Meal | undefined): string => {
  if (!meal) return '';
  if (meal.noCooking) return meal.reason || 'No cooking';
  return meal.dish || (meal.anyone ? 'Anyone' : '');
};

function Summary({ day, people, meal, lines, open }: { day: string; people: readonly Person[]; meal: Meal | undefined; lines: readonly CareLineItem[]; open: number }): ReactNode {
  const dish = mealText(meal);
  const kids = lines.map((line) => people.find((p) => p.id === line.child)).filter((p): p is Person => p !== undefined);
  const words = [kids.length > 0 ? `Care for ${kids.map((k) => k.name).join(', ')}` : '', dish ? `Dinner ${dish}` : '', open > 0 ? `${open} handoff${open === 1 ? '' : 's'} without a person` : ''].filter(Boolean).join('. ');
  return (
    <div key={day} className="flex min-h-7 min-w-0 items-center gap-2 border-l border-[var(--line)] px-2 text-[12px] text-[var(--ink-2)]" data-testid="family-summary" title={words}>
      {kids.length > 0 ? (
        <span aria-hidden="true" className="flex flex-shrink-0 items-center gap-0.5">
          <LineIcon name="school" size={14} className="flex-shrink-0" />
          {kids.map((kid) => (
            <PersonAvatar key={kid.id} initial={kid.initial} hue={kid.hue} size={14} />
          ))}
        </span>
      ) : null}
      {dish ? (
        <span aria-hidden="true" className="flex min-w-0 items-center gap-1">
          <LineIcon name="meal" size={14} className="flex-shrink-0" />
          {/* Wraps at words, two lines at most, instead of "Pasta …"; the cell's title says it whole. */}
          <span className="line-clamp-2 min-w-0 py-0.5 leading-tight text-[var(--ink)]">{dish}</span>
        </span>
      ) : null}
      {open > 0 ? (
        <span aria-hidden="true" className="ml-auto flex flex-shrink-0 items-center gap-0.5 font-semibold text-[var(--ink)]">
          <LineIcon name="handoff" size={14} />
          {open}
        </span>
      ) : null}
      {words ? <span className="sr-only">{words}</span> : null}
    </div>
  );
}

export function FamilyBand({ days, columns, people, meals, canEditMeals, onMeal, careLines, careKids, openHandoffs }: Props) {
  const open = useCalendarPrefs((s) => s.familyOpen);
  const setOpen = useCalendarPrefs((s) => s.setFamilyOpen);
  const toggle = (
    <button
      type="button"
      aria-expanded={open}
      aria-label="Family: care and dinner"
      title={open ? 'Fold care and dinner away' : 'Show care and dinner'}
      onClick={() => setOpen(!open)}
      className="flex h-7 items-center gap-1 rounded-md pl-0.5 text-left text-[11.5px] font-medium text-[var(--ink-2)] outline-none hover:bg-[var(--hover)] hover:text-[var(--ink)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]"
    >
      <LineIcon name={open ? 'chevrondown' : 'chevronright'} size={14} className="flex-shrink-0" />
      <span>Family</span>
    </button>
  );
  if (!open) {
    return (
      <div role="group" aria-label="Family" data-days-row="" className="grid border-t border-[var(--line)]" style={{ gridTemplateColumns: columns }}>
        {toggle}
        {days.map((day) => (
          <Summary key={day} day={day} people={people} meal={meals.find((m) => m.date === day)} lines={careLines?.get(day) ?? []} open={openHandoffs?.get(day) ?? 0} />
        ))}
      </div>
    );
  }
  return (
    <>
      <div role="group" aria-label="Family" data-days-row="" className="grid border-t border-[var(--line)]" style={{ gridTemplateColumns: columns }}>
        {toggle}
      </div>
      {careLines ? <CareRow days={days} kids={careKids ?? []} lines={careLines} columns={columns} /> : null}
      <div role="group" aria-label="Dinner" data-days-row="" className="grid border-t border-[var(--line)]" style={{ gridTemplateColumns: columns }}>
        <span className="pt-2.5 text-[11.5px] text-[var(--ink-2)]">Dinner</span>
        {days.map((day) => (
          <div key={day} className="min-w-0 border-l border-[var(--line)] p-2">
            <DinnerCell date={day} meal={meals.find((m) => m.date === day)} people={people} canEdit={canEditMeals} onEdit={onMeal} meals={meals} />
          </div>
        ))}
      </div>
    </>
  );
}
