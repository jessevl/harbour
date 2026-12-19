/**
 * @file AgendaView.tsx
 * @description The Agenda (desktop only): the next 28 days as a list of the days that have something on, each with its events, birthdays, dinner and the care lines of the children shown, and a run of empty days folded into one "Nothing on" line. At the end, "Show 28 more days" adds a page (up to 56 days, the most the server answers at once), then "Jump ahead" moves the list on. The People toggles apply as in every view. Its rows are built by lib/agenda.
 * Used by: the calendar page.
 */
import { useMemo } from 'react';
import type { ContextMenuItem } from '@frameer/components';
import type { Instance, Meal } from '@/api/davTypes';
import { addDays } from '@/lib/calendarDates';
import { buildAgenda } from '@/lib/agenda';
import { AGENDA_MAX_DAYS, useCalendarStore } from '@/stores/calendarStore';
import type { CareLineItem } from '@/ui/CareRow';
import { AgendaDayRow, AgendaQuietRow, type AgendaContext } from './AgendaRows';
import type { CalendarData } from './useCalendarData';

interface Props {
  data: CalendarData;
  care: ReadonlyMap<string, readonly CareLineItem[]>;
  onOpen: (key: string) => void;
  menuFor: (instance: Instance) => ContextMenuItem[];
  onMeal: (date: string, meal: Meal | undefined) => void;
}

const MORE = 'mx-6 my-4 h-9 rounded-full border border-[var(--line-2)] px-4 text-[13px] font-medium text-[var(--ink)] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]';

export function AgendaView({ data, care, onOpen, menuFor, onMeal }: Props) {
  const agendaDays = useCalendarStore((s) => s.agendaDays);
  const ctx: AgendaContext = useMemo(() => ({ people: data.people, looks: data.looks, onOpen: (instance) => onOpen(instance.key), menuFor }), [data.people, data.looks, onOpen, menuFor]);
  const rows = useMemo(
    () => buildAgenda({ from: data.from, to: data.to, instances: data.instances, holidays: data.holidays, birthdays: data.birthdays, meals: data.meals, care }),
    [data.from, data.to, data.instances, data.holidays, data.birthdays, data.meals, care],
  );
  return (
    <div data-testid="agenda" role="region" aria-label="Agenda" className="pb-6">
      {rows.map((row) =>
        row.kind === 'day' ? (
          <AgendaDayRow key={row.date} day={row} ctx={ctx} today={data.today.date} canEditMeals={data.canEditMeals} onMeal={onMeal} meals={data.meals} />
        ) : (
          <AgendaQuietRow key={row.from} run={row} />
        ),
      )}
      {agendaDays < AGENDA_MAX_DAYS ? (
        <button type="button" className={MORE} onClick={() => useCalendarStore.getState().moreAgenda()}>
          Show 28 more days
        </button>
      ) : (
        <button type="button" className={MORE} onClick={() => useCalendarStore.getState().goTo(addDays(data.from, agendaDays))}>
          Jump ahead {agendaDays} days
        </button>
      )}
    </div>
  );
}
