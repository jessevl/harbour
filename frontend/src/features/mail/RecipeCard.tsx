/**
 * @file RecipeCard.tsx
 * @description A recipe Compass read out of a mail, on the AI mark: its name and how many ingredients, and for adults "Add to meals", which shows the next seven evenings (what each holds already) and plans the dish on the one picked, cooked by the person, through the meals queue like the calendar's dinner editor (so it shows at once and works offline). Taken, the dinner is the person's: the card says where it went and links to that day on the calendar. Harbour keeps no ingredient lists; the recipe stays in the mail.
 * Used by: the thread pane.
 */
import { useState } from 'react';
import { toastSuccess } from '@frameer/components';
import { AiBlock, AiChip } from '@frameer/components/ui/ai';
import { AppLink } from '@frameer/shell/AppLink';
import { getRange } from '@/api/calendarApi';
import type { Meal } from '@/api/davTypes';
import type { ThreadAi } from '@/api/mailTypes';
import { addDays, dayLabel } from '@/lib/calendarDates';
import { mealDays, type MealDay } from '@/lib/mealDays';
import { useToday } from '@/lib/useToday';
import { useAuthStore } from '@/stores/authStore';
import { useHouseholdStore } from '@/stores/householdStore';
import { queueMeal } from '@/sync/dav/operations';

type Recipe = NonNullable<ThreadAi['recipe']>;

const DAY = 'flex min-w-[72px] flex-col items-start rounded-[10px] border border-[var(--line-2)] bg-[var(--paper)] px-2.5 py-1.5 text-left outline-none hover:bg-[var(--paper-2)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] disabled:cursor-default disabled:opacity-60 disabled:hover:bg-[var(--paper)]';

function Days({ days, onPick }: { days: readonly MealDay[]; onPick: (day: MealDay) => void }) {
  return (
    <div role="group" aria-label="Which evening" className="mt-2 flex flex-wrap gap-1.5" data-testid="recipe-days">
      {days.map((d) => (
        <button key={d.date} type="button" disabled={d.planned !== ''} onClick={() => onPick(d)} className={DAY} aria-label={d.planned ? `${dayLabel(d.date)}: ${d.planned}` : `${dayLabel(d.date)}: free`}>
          <span className="text-[12.5px] font-semibold text-[var(--ink)]">{dayLabel(d.date).replace(/ \w+$/, '')}</span>
          <span className="max-w-[110px] truncate text-[11.5px] text-[var(--ink-2)]">{d.planned || 'Free'}</span>
        </button>
      ))}
    </div>
  );
}

export function RecipeCard({ recipe }: { recipe: Recipe }) {
  const today = useToday();
  const me = useAuthStore((s) => s.me?.id ?? '');
  const adult = useHouseholdStore((s) => s.household?.people.find((p) => p.id === me)?.role === 'adult');
  const tz = useHouseholdStore((s) => s.household?.timeZone);
  const [days, setDays] = useState<MealDay[] | null>(null);
  const [added, setAdded] = useState<string | null>(null);

  const open = async () => {
    if (days) return setDays(null);
    let meals: Meal[] = [];
    try {
      const result = await getRange({ from: today, to: addDays(today, 7), ...(tz ? { tz } : {}) });
      if (result.status === 'ok') meals = result.answer.meals;
    } catch {
      // Offline: every evening is offered; the queue sends the dinner when the server is back.
    }
    setDays(mealDays(today, meals));
  };
  const pick = async (day: MealDay) => {
    await queueMeal({ date: day.date, dish: recipe.title.slice(0, 200), cook: me, verb: 'cooks', anyone: false, noCooking: false, reason: '' });
    setDays(null);
    setAdded(day.date);
    toastSuccess(`${recipe.title} on ${dayLabel(day.date)}`);
  };

  const n = recipe.ingredients.length;
  const footer = added ? (
    <p className="text-[12.5px] text-[var(--ink-2)]" role="status">
      On the menu {dayLabel(added)} ·{' '}
      <AppLink href={`/calendar?date=${added}`} className="font-medium text-[var(--ink)] underline-offset-2 hover:underline">
        Open
      </AppLink>
    </p>
  ) : adult ? (
    <div>
      <AiChip onClick={() => void open()}>Add to meals</AiChip>
      {days ? <Days days={days} onPick={(d) => void pick(d)} /> : null}
    </div>
  ) : null;
  return (
    <AiBlock label="Recipe" model={recipe.model} source="this mail" testId="recipe" footer={footer}>
      <p className="text-[14px] font-semibold text-[var(--ink)]">{recipe.title}</p>
      <p className="text-[12.5px] text-[var(--ink-2)]">
        {recipe.servings > 0 ? `Serves ${recipe.servings} · ` : ''}
        {n === 1 ? '1 ingredient' : `${n} ingredients`}
        {recipe.steps.length > 0 ? ` · ${recipe.steps.length} steps` : ''}
      </p>
    </AiBlock>
  );
}
