/**
 * @file MealEditor.tsx
 * @description The dinner editor for one day, opened from "Plan dinner" or a planned cell. A dish with who cooks (or picks), "Anyone" for leftovers (with or without a dish), or "No cooking" with a reason ("At Oma's"): Anyone and No cooking are one choice or the other, never both, and No cooking has no dish (the field goes away and a dish typed before is not saved). Clear dinner deletes it with an Undo toast (clearDinner). Saves through the queue, so it shows at once and works offline; adults only (the server's record rules say the same). Under the dish field it suggests dishes the household made before (a tap fills the field). Harbour keeps no shopping list; groceries are planned elsewhere.
 * `MealForm` is the body and footer, with two hosts: `MealEditor` puts it in the side panel on desktop (the panel widens, heading "Dinner, Thu 12 Nov") and in a dialog (a sheet) on a phone; the calendar page puts it in its own panel through `PanelContent`.
 * Used by: the calendar page, the phone's day list, Meals and Today (the dinner row and the question card).
 */
import { useState } from 'react';
import { AdaptiveDialog } from '@frameer/components';
import { useIsMobile } from '@frameer/shell/useShellMode';
import Toggle from '@frameer/components/ui/Toggle';
import type { Meal } from '@/api/davTypes';
import type { Person } from '@/api/types';
import { longDayLabel } from '@/lib/calendarDates';
import { queueMeal } from '@/sync/dav/operations';
import { clearDinner } from './clearDinner';
import { PanelContent } from '@frameer/shell/parts';
import { PersonToggles } from '@/ui/PersonChip';
import { useDishSuggestions } from './useDishSuggestions';

interface Props {
  date: string;
  meal: Meal | undefined;
  people: readonly Person[];
  onClose: () => void;
}

const FIELD = 'h-10 w-full rounded-[10px] border border-[var(--line-2)] bg-[var(--paper)] px-3 text-sm text-[var(--ink)] outline-none placeholder:text-[var(--ink-2)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]';

export function MealForm({ date, meal, people, onClose }: Props) {
  const [dish, setDish] = useState(meal?.dish ?? '');
  const [cook, setCook] = useState(meal?.cook ?? '');
  const [verb, setVerb] = useState<Meal['verb']>(meal?.verb ?? 'cooks');
  const [anyone, setAnyone] = useState(meal?.anyone ?? false);
  const [noCooking, setNoCooking] = useState(meal?.noCooking ?? false);
  const [reason, setReason] = useState(meal?.reason ?? '');
  const valid = dish.trim() !== '' || anyone || noCooking;
  // Anyone and No cooking exclude each other: turning one on turns the other off.
  const chooseAnyone = (on: boolean) => {
    setAnyone(on);
    if (on) setNoCooking(false);
  };
  const chooseNoCooking = (on: boolean) => {
    setNoCooking(on);
    if (on) setAnyone(false);
  };
  const typed = dish.trim().toLowerCase();
  // A dish that is already the whole text needs no suggesting.
  const suggestions = useDishSuggestions(dish, !anyone && !noCooking).filter((s) => s.dish.toLowerCase() !== typed);

  const save = async () => {
    if (!valid) return;
    await queueMeal({ date, dish: noCooking ? '' : dish.trim(), cook: anyone || noCooking ? '' : cook, verb, anyone, noCooking, reason: noCooking ? reason.trim() : '' }, meal);
    onClose();
  };

  return (
    <form
      className="flex flex-col gap-3.5"
      onSubmit={(event) => {
        event.preventDefault();
        void save();
      }}
    >
      {noCooking ? null : (
        <label className="flex flex-col gap-1.5 text-[13px] text-[var(--ink-2)]">
          Dish
          <input autoFocus value={dish} onChange={(event) => setDish(event.target.value)} placeholder="Pasta pesto" maxLength={200} className={FIELD} />
        </label>
      )}
      {suggestions.length > 0 ? (
        <ul aria-label="Suggested dishes" className="-mt-1.5 flex flex-wrap gap-1.5">
          {suggestions.map((s) => (
            <li key={s.dish}>
              <button type="button" onClick={() => setDish(s.dish)} className="h-8 rounded-full border border-[var(--line-2)] px-3 text-[13px] text-[var(--ink)] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]">
                {s.dish}
              </button>
            </li>
          ))}
        </ul>
      ) : null}
      {noCooking || anyone ? null : (
        <div className="flex items-center gap-3 text-[13px] text-[var(--ink-2)]">
          <span>Who</span>
          <PersonToggles people={people.filter((p) => p.role === 'adult' || p.role === 'kid')} selected={cook ? [cook] : []} onToggle={(id) => setCook(cook === id ? '' : id)} label="Who cooks" />
          <button type="button" onClick={() => setVerb(verb === 'cooks' ? 'picks' : 'cooks')} className="rounded-full border border-[var(--line-2)] px-3 py-1 text-[13px] text-[var(--ink)] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]" aria-label={`They ${verb}, change`}>
            {verb}
          </button>
        </div>
      )}
      <div className="flex items-center gap-3 text-[13.5px] text-[var(--ink)]">
        <Toggle checked={anyone} onChange={chooseAnyone} label="Anyone" />
        <span>Anyone (leftovers, no one in particular)</span>
      </div>
      <div className="flex items-center gap-3 text-[13.5px] text-[var(--ink)]">
        <Toggle checked={noCooking} onChange={chooseNoCooking} label="No cooking" />
        <span>No cooking tonight</span>
      </div>
      {noCooking ? (
        <label className="flex flex-col gap-1.5 text-[13px] text-[var(--ink-2)]">
          Why
          <input value={reason} onChange={(event) => setReason(event.target.value)} placeholder="At Oma’s" maxLength={100} className={FIELD} />
        </label>
      ) : null}
      <div className="flex items-center gap-2 pt-1">
        {meal && meal.id ? (
          <button
            type="button"
            onClick={() => {
              void clearDinner(meal).then(onClose);
            }}
            className="h-9 rounded-full px-3 text-[13px] text-[var(--ink-2)] outline-none hover:bg-[var(--hover)] hover:text-[var(--ink)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]"
          >
            Clear dinner
          </button>
        ) : null}
        <span className="flex-1" />
        <button type="button" onClick={onClose} className="h-9 rounded-full px-3 text-[13px] text-[var(--ink)] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]">
          Cancel
        </button>
        <button type="submit" disabled={!valid} className="h-9 rounded-full bg-[var(--coral-strong)] px-4 text-[13px] font-semibold text-white outline-none hover:opacity-90 focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] disabled:opacity-50">
          Save dinner
        </button>
      </div>
    </form>
);
}

/** The editor in its host: the side panel on desktop (wide, with the form's footer at the bottom), a sheet on a phone. */
export function MealEditor(props: Props) {
  const isMobile = useIsMobile();
  const title = `Dinner, ${longDayLabel(props.date)}`;
  if (isMobile) {
    return (
      <AdaptiveDialog onClose={props.onClose} title={title} size="sm">
        <MealForm {...props} />
      </AdaptiveDialog>
    );
  }
  return (
    <PanelContent title={title} onClose={props.onClose} wide>
      <div className="px-5 py-4">
        <MealForm {...props} />
      </div>
    </PanelContent>
  );
}
