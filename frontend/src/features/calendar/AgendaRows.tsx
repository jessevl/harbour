/**
 * @file AgendaRows.tsx
 * @description The rows the Agenda is made of (the seed's list): a day (its date in a column, today in coral ink, then its events one per line with time (an event over several days says "from 18:00" on its first, "until 16:00" on its last and "All day" between), a dot in the event's colour, the title, the car mark, a dot per person for an event for two or more and the place), its public holidays (with their note), its birthdays, its planned dinner and the care lines of the children shown; and the folded "Nothing on" row of a run of empty days. An open event says "Who?" and context is a quiet row that does not open. An event is a button that opens it, with the same right-click menu as the grid.
 * Used by: AgendaView.
 */
import { useContextMenu, type ContextMenuItem } from '@frameer/components';
import type { Birthday, Instance, Meal } from '@/api/davTypes';
import { holidayWords } from '@/lib/holidays';
import type { Person } from '@/api/types';
import { dayLabel, dayOfMonth, weekdayShort } from '@/lib/calendarDates';
import { timeOnDay } from '@/lib/calendarFilter';
import { dotPeople } from '@/lib/eventPeople';
import { hueVar } from '@/lib/hue';
import { videoLink } from '@/lib/videoLink';
import type { AgendaDay, AgendaQuiet } from '@/lib/agenda';
import { CarMark } from '@/ui/CarMark';
import { CareLine, type CareLineItem } from '@/ui/CareRow';
import { DinnerCell } from '@/ui/DinnerCell';
import { PersonDots } from '@/ui/PersonDots';
import { JoinIcon } from '@/ui/VideoJoin';
import { lookOf, WHO, type Looks } from './looks';

const FOCUS = 'outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-[var(--coral-line)]';

export interface AgendaContext {
  people: readonly Person[];
  looks: Looks;
  onOpen: (instance: Instance) => void;
  menuFor?: ((instance: Instance) => ContextMenuItem[]) | undefined;
}

function EventLine({ instance, date, ctx }: { instance: Instance; date: string; ctx: AgendaContext }) {
  const look = lookOf(ctx.looks, instance.key);
  const context = useContextMenu(() => (look.kind === 'context' ? [] : (ctx.menuFor?.(instance) ?? [])), { label: `Actions for ${instance.summary}` });
  if (look.kind === 'context') {
    return (
      <li data-kind="context" className="flex items-start gap-3 rounded-lg bg-[var(--paper-3)] px-3 py-2">
        <span className="w-[104px] flex-shrink-0 font-mono text-[12.5px] text-[var(--ink)]">{timeOnDay(instance, date)}</span>
        <span className="min-w-0 flex-1 truncate text-[13.5px] text-[var(--ink)]">{instance.summary}</span>
      </li>
    );
  }
  const video = videoLink({ conference: instance.video });
  return (
    <li className="flex min-w-0 items-start">
      <button
        type="button"
        data-testid="agenda-event"
        onClick={() => ctx.onOpen(instance)}
        {...context.triggerProps}
        className={`flex min-w-0 flex-1 items-start gap-3 rounded-lg px-3 py-2 text-left hover:bg-[var(--hover)] ${FOCUS} ${context.isOpen ? 'ring-2 ring-inset ring-[var(--coral-line)]' : ''}`}
      >
        <span className="w-[104px] flex-shrink-0 pt-px font-mono text-[12.5px] text-[var(--ink-2)]">{timeOnDay(instance, date)}</span>
        <span aria-hidden="true" className="mt-[7px] h-2 w-2 flex-shrink-0 rounded-full" style={{ background: hueVar(instance.hue, 'stroke') }} />
        <span className="min-w-0 flex-1">
          <span className="flex min-w-0 items-center gap-1.5">
            <span className="min-w-0 truncate text-[14px] font-semibold text-[var(--ink)]" style={{ flexShrink: 1, minWidth: '4ch' }}>
              {instance.summary}
            </span>
            {look.kind === 'open' ? <span className="flex-shrink-0 text-[13px] font-semibold text-[var(--ink-2)]">{WHO}</span> : null}
            {instance.car ? <CarMark size={15} clash={look.clash} className={look.clash ? '' : 'text-[var(--ink-2)]'} /> : null}
            <PersonDots people={dotPeople(instance, ctx.people)} size={18} ring="var(--paper)" srText />
          </span>
          {instance.location ? <span className="mt-0.5 block truncate text-[12.5px] text-[var(--ink-2)]">{instance.location}</span> : null}
        </span>
      </button>
      {video ? <JoinIcon link={video} size={16} className="mr-1 mt-1.5 h-8 w-8 text-[var(--ink-2)] hover:bg-[var(--hover)] hover:text-[var(--ink)]" /> : null}
      {context.menu}
    </li>
  );
}

interface DayProps {
  day: AgendaDay<CareLineItem>;
  ctx: AgendaContext;
  today: string;
  canEditMeals?: boolean;
  onMeal?: ((date: string, meal: Meal | undefined) => void) | undefined;
  meals?: readonly Meal[];
}

/** One day: the date, then what is on it. */
export function AgendaDayRow({ day, ctx, today, canEditMeals = false, onMeal, meals }: DayProps) {
  const isToday = day.date === today;
  return (
    <section aria-label={dayLabel(day.date)} data-testid="agenda-day" data-date={day.date} className="grid grid-cols-[72px_minmax(0,1fr)] gap-x-2 border-t border-[var(--line)] px-3 py-3">
      <h3 className="flex flex-col items-start pl-3 text-[11px] font-semibold uppercase leading-tight tracking-[0.08em] text-[var(--ink-2)]">
        <span>{weekdayShort(day.date)}</span>
        <span aria-label={dayLabel(day.date)} className={`text-[20px] font-bold normal-case tabular-nums tracking-normal ${isToday ? 'text-[var(--coral-ink)]' : 'text-[var(--ink)]'}`}>
          {dayOfMonth(day.date)}
        </span>
      </h3>
      <ul className="flex min-w-0 flex-col gap-0.5">
        {day.events.map((instance) => (
          <EventLine key={instance.key} instance={instance} date={day.date} ctx={ctx} />
        ))}
        {day.holidays.map((h) => (
          <li key={`${h.date}-${h.name}`} className="px-3 py-1.5 text-[13.5px] text-[var(--ink)]">
            {holidayWords(h)}
          </li>
        ))}
        {day.birthdays.map((b: Birthday) => (
          <li key={b.card} className="px-3 py-1.5 text-[13.5px] text-[var(--ink)]">
            {b.shortName}’s birthday{b.turns !== null ? `, ${b.turns}` : ''}
          </li>
        ))}
        {day.care.map((line) => (
          <li key={line.key} className="px-3 pt-1">
            <span className="mb-0.5 block text-[11.5px] text-[var(--ink-2)]">{line.name}</span>
            <div className="-mx-0.5"><CareLine line={line} /></div>
          </li>
        ))}
        {day.meal && onMeal ? (
          <li className="px-3 pt-1">
            <span className="mb-0.5 block text-[11.5px] text-[var(--ink-2)]">Dinner</span>
            <DinnerCell date={day.date} meal={day.meal} people={ctx.people} canEdit={canEditMeals} onEdit={onMeal} {...(meals ? { meals } : {})} />
          </li>
        ) : null}
      </ul>
    </section>
  );
}

/** A run of days with nothing on, as one quiet line. */
export function AgendaQuietRow({ run }: { run: AgendaQuiet }) {
  const words = run.days === 1 ? dayLabel(run.from) : `${dayLabel(run.from)} to ${dayLabel(run.to)}`;
  return (
    <div data-testid="agenda-quiet" className="border-t border-[var(--line)] px-6 py-2.5 text-[13px] text-[var(--ink-2)]">
      Nothing on · {words}
    </div>
  );
}
