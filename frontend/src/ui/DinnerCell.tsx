/**
 * @file DinnerCell.tsx
 * @description One day's cell of the dinner row: the dish with who cooks or picks ("J cooks", "N picks"), "Anyone" for leftovers, the reason with "No cooking" for a night out, or a dashed "Plan dinner" button when nothing is planned. A planned dinner opens its editor; adults only edit, so a kid sees the text without a button.
 * A planned dinner has a right-click menu for adults (mealMenu: change, who cooks, no cooking, move to another day, clear; clearing has an Undo toast, clearDinner). Moving opens in the page's side panel where the page provides it (mealMoveContext), else in a dialog.
 * Used by: the week and day views, Meals and the phone's day list.
 */
import { useState } from 'react';
import { ChromeIcon, useContextMenu } from '@frameer/components';
import type { Meal } from '@/api/davTypes';
import type { Person } from '@/api/types';
import { dayLabel } from '@/lib/calendarDates';
import { dinnerDrop, dinnerHint } from '@/lib/dnd/dropRules';
import { dragSourceProps, useDropTarget } from '@/lib/dnd/useDnd';
import { queueMeal } from '@/sync/dav/operations';
import { clearDinner } from './clearDinner';
import { mealMenu } from './mealMenu';
import { useMealMove } from './mealMoveContext';
import { MoveMealForm } from './MoveMealForm';
import { PersonAvatar } from './PersonAvatar';

interface Props {
  date: string;
  meal: Meal | undefined;
  people: readonly Person[];
  /** Adults can plan and change dinners; others only read. */
  canEdit: boolean;
  onEdit: (date: string, meal: Meal | undefined) => void;
  /** The dinners of the shown days: "Move to another day…" refuses a day that has one. */
  meals?: readonly Meal[];
}

/** The dish, or what stands in its place for "anyone" and "no cooking". */
function mealTitle(meal: Meal): string {
  if (meal.noCooking) return meal.reason || 'No cooking';
  if (meal.dish) return meal.dish;
  return meal.anyone ? 'Anyone' : '';
}

function MealLine({ meal, people }: { meal: Meal; people: readonly Person[] }) {
  const cook = people.find((person) => person.id === meal.cook);
  return (
    <span className="flex items-center gap-[5px] text-[11.5px] text-[var(--ink-2)]">
      {cook ? <PersonAvatar initial={cook.initial} hue={cook.hue} size={16} /> : null}
      {meal.noCooking ? 'No cooking' : meal.anyone && meal.dish ? 'Anyone' : meal.anyone ? '' : meal.verb}
    </span>
  );
}

export function DinnerCell(props: Props) {
  const { date, meal, canEdit } = props;
  // Adults drag a dinner onto another day: two dinners swap, an empty day takes it.
  const drop = useDropTarget({
    id: `dinner:${date}`,
    verdict: (payload) => (canEdit && payload.kind === 'dinner' ? dinnerHint(payload.meal, planned(meal) ? meal : undefined, date, dayLabel(date)) : null),
    onDrop: (payload) => {
      if (payload.kind !== 'dinner') return;
      const onto = planned(meal) ? meal : undefined;
      for (const write of dinnerDrop(payload.meal, onto, date)) void queueMeal(write.input, write.id === payload.meal.id ? payload.meal : onto);
    },
  });
  return (
    <div {...(canEdit ? drop : {})} className="min-w-0 rounded-lg">
      <Cell {...props} />
    </div>
  );
}

/** A dinner with something to say: a dish, "anyone" or "no cooking". */
const planned = (meal: Meal | undefined): meal is Meal => meal !== undefined && (meal.dish !== '' || meal.anyone || meal.noCooking);

function Cell({ date, meal, people, canEdit, onEdit, meals = [] }: Props) {
  const [moving, setMoving] = useState(false);
  const openMove = useMealMove();
  const context = useContextMenu(
    () => {
      const keep = (change: Partial<Meal>) => meal && void queueMeal({ date, dish: meal.dish, cook: meal.cook, verb: meal.verb, anyone: meal.anyone, noCooking: meal.noCooking, reason: meal.reason, ...change }, meal);
      return mealMenu(meal, people, canEdit, {
        change: () => onEdit(date, meal),
        setCook: (person) => keep(person ? { cook: person.id, anyone: false, noCooking: false, reason: '' } : { cook: '', anyone: true, noCooking: false, reason: '' }),
        // A dinner with no dish that stops being "no cooking" has nothing left to say, so it is cleared.
        setNoCooking: (on) => (on || meal?.dish ? keep(on ? { noCooking: true, cook: '', anyone: false } : { noCooking: false, reason: '' }) : meal && void clearDinner(meal)),
        moveDay: () => (meal && openMove ? openMove(meal) : setMoving(true)),
        clear: () => meal && void clearDinner(meal),
      });
    },
    { label: `Actions for dinner on ${date}` },
  );
  if (!planned(meal)) {
    return canEdit ? (
      <button
        type="button"
        onClick={() => onEdit(date, meal)}
        className="inline-flex h-[26px] max-md:h-11 max-md:px-4 items-center gap-1.5 rounded-full border-[1.5px] border-dashed border-[var(--line-2)] px-[9px] text-xs font-medium text-[var(--ink-2)] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]"
      >
        <ChromeIcon name="plus" size={13} />
        Plan dinner
      </button>
    ) : (
      <span className="text-xs text-[var(--ink-2)]">Not planned</span>
    );
  }
  const body = (
    <>
      <span className="block truncate text-[12.5px] font-medium text-[var(--ink)]">{mealTitle(meal)}</span>
      <MealLine meal={meal} people={people} />
    </>
  );
  return canEdit ? (
    <>
      <button
        type="button"
        onClick={() => onEdit(date, meal)}
        {...context.triggerProps}
        {...dragSourceProps({ kind: 'dinner', meal })}
        className={`flex w-full min-w-0 flex-col items-start gap-1 rounded-lg text-left outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] ${context.isOpen ? 'ring-2 ring-[var(--coral-line)]' : ''}`}
      >
        <span aria-hidden="true" className="contents">
          {body}
        </span>
        <span className="sr-only">{`Dinner ${mealTitle(meal)}, change`}</span>
      </button>
      {context.menu}
      {moving ? <MoveMealForm meal={meal} taken={new Set(meals.filter((m) => m.id !== meal.id).map((m) => m.date))} onClose={() => setMoving(false)} /> : null}
    </>
  ) : (
    <div className="flex min-w-0 flex-col gap-1">{body}</div>
  );
}
