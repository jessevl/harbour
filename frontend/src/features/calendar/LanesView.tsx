/**
 * @file LanesView.tsx
 * @description Lanes: the week with one row per person and one for everyone, so who is where reads across a row (lib/lanes: adults and kids, contacts who hold care in a week they have something, nobody switched off in the People toggles). Each cell lists that person's events of the day as small chips with the time, in the event's colour (a person's, or gray for an event for several, which carries a dot per person and appears in each of their lanes); a household item (the Family calendar's, for nobody) sits in the Everyone lane. An event that needs the car has the car icon (the clash mark when another needs it then). An open event is gray with "Who?"; context (another person's work meetings, busy time, and the helpers who are away through `bandsFor`) sits at the top of the cell as bands, which are not events to open; a child's cell starts with their care line (dots and words) that opens the care day. A chip of an event this person may change is dragged to another day's cell, in any lane (Lanes lays out days, so only the day changes: the time and who it is for stay), and Alt with left or right moves it a day (useDayDrag).
 * Used by: the calendar page.
 */
import { useId } from 'react';
import { useContextMenu, type ContextMenuItem } from '@frameer/components';
import type { CalCollection, CalObject, Instance } from '@/api/davTypes';
import type { Person } from '@/api/types';
import { byDay, DEFAULT_TOGGLES, partOnDay, type Toggles } from '@/lib/calendarFilter';
import { laneRows } from '@/lib/lanes';
import { clock, dayOfMonth, weekdayShort } from '@/lib/calendarDates';
import { dotPeople } from '@/lib/eventPeople';
import { hueVar } from '@/lib/hue';
import { CarMark } from '@/ui/CarMark';
import { CareLine, type CareLineItem } from '@/ui/CareRow';
import type { ChipEdit } from '@/ui/chipEdit';
import { ContextBand, type BandItem } from '@/ui/ContextBand';
import { PersonAvatar } from '@/ui/PersonAvatar';
import { PersonDots } from '@/ui/PersonDots';
import { contextBand, lookOf, WHO, type Look, type Looks } from './looks';
import { ScopePopover } from './ScopePopover';
import { useDayDrag } from './useDayDrag';

interface Props {
  days: readonly string[];
  instances: readonly Instance[];
  people: readonly Person[];
  /** The calendars, to tell a household item (Everyone) from an event for people. */
  collections: readonly CalCollection[];
  /** The People toggles: a person switched off has no lane, and Everyone off hides its lane. */
  toggles?: Pick<Toggles, 'hiddenPeople' | 'everyone'>;
  today: string;
  onOpen: (key: string) => void;
  /** The right-click menu of an event (useEventMenus). */
  menuFor?: (instance: Instance) => ContextMenuItem[];
  /** How each instance is drawn (kind and car clash); every instance is yours without it. */
  looks?: Looks;
  /** More context bands for a lane on a day (the helpers who are away in the Everyone lane). */
  bandsFor?: (lane: string, day: string) => readonly BandItem[];
  /** A child's care line on a day, with who drops off and picks up. */
  careFor?: (lane: string, day: string) => CareLineItem | null;
  /** The objects of the instances and the household's zone: what moving a chip to another day needs to write. */
  objects?: readonly CalObject[];
  tz?: string;
}

const NO_OBJECTS: readonly CalObject[] = [];

/** The time a chip starts with on `day`: the start, "until" the end on the last day of several, nothing for a whole day. */
function chipTime(instance: Instance, day: string): string {
  const part = partOnDay(instance, day);
  return part === 'one' || part === 'first' ? clock(instance.start) : part === 'last' ? `until ${clock(instance.end)}` : '';
}

function Chip({ instance, day, people, look, onOpen, menu, edit }: { instance: Instance; day: string; people: readonly Person[]; look: Look; onOpen: (key: string) => void; menu?: (() => ContextMenuItem[]) | undefined; edit?: ChipEdit | undefined }) {
  const hint = useId();
  const context = useContextMenu(() => menu?.() ?? [], { label: `Actions for ${instance.summary}` });
  const open = look.kind === 'open';
  const hue = open ? 'gray' : instance.hue;
  const dots = open ? [] : dotPeople(instance, people);
  return (
    <>
      <button
        type="button"
        onClick={() => onOpen(instance.key)}
        data-key={instance.key}
        {...context.triggerProps}
        {...(edit ? { ...edit.props, 'aria-describedby': hint } : {})}
        onKeyDown={(event) => {
          edit?.props.onKeyDown?.(event);
          if (!event.defaultPrevented) context.triggerProps.onKeyDown(event);
        }}
        data-kind={look.kind}
        className={`flex w-full min-w-0 flex-col gap-0.5 rounded-lg px-2 py-1 text-left text-xs outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral)] ${edit?.dimmed ? 'opacity-40' : ''} ${context.isOpen ? 'ring-2 ring-[var(--coral-line)]' : ''}`}
        style={{ background: hueVar(hue, 'fill'), color: hueVar(hue, 'ink') }}
      >
        <span className="flex min-w-0 items-center gap-1">
          <span className="min-w-0 truncate">
            {chipTime(instance, day) ? <span className="mr-1 tabular-nums opacity-80">{chipTime(instance, day)}</span> : null}
            {instance.summary}
          </span>
          {instance.car ? <CarMark size={13} clash={look.clash} /> : null}
        </span>
        {open ? <span className="font-semibold">{WHO}</span> : null}
        {/* A lane cell is narrow: the dots take a line of their own so the title keeps its room. */}
        {dots.length > 0 ? (
          <span className="flex">
            <PersonDots people={dots} size={14} ring={hueVar(hue, 'fill')} srText />
          </span>
        ) : null}
      </button>
      {edit ? (
        <span id={hint} className="sr-only">
          {edit.hint}
        </span>
      ) : null}
      {context.menu}
    </>
  );
}

/** A child's care at the top of their lane cell: the same title and line as the Care row. */
function careLine(careFor: Props['careFor'], lane: string, day: string) {
  const line = careFor?.(lane, day);
  return line ? <CareLine line={line} /> : null;
}

export function LanesView({ days, instances: listed, people, collections, toggles = DEFAULT_TOGGLES, today, onOpen, menuFor, looks, bandsFor, careFor, objects = NO_OBJECTS, tz = 'UTC' }: Props) {
  // A chip is dragged to another day's cell, in any lane (Lanes lays out days, not hours; who it is for stays), or moved with Alt and left or right.
  const dayDrag = useDayDrag({ instances: listed, objects, collections, tz, axis: 'day' });
  const { lanes, items } = laneRows(people, dayDrag.shown(listed), collections, toggles);
  const columns = `120px repeat(${days.length}, minmax(0, 1fr))`;

  return (
    <div className="px-[22px] pb-6 pt-3.5" role="table" aria-label="Lanes">
      <div role="row" className="grid" style={{ gridTemplateColumns: columns }}>
        <span role="columnheader" />
        {days.map((day) => (
          <div key={day} role="columnheader" className={`flex items-baseline gap-[7px] px-2 pb-2.5 ${day === today ? 'text-[var(--coral-ink)]' : ''}`}>
            <span className="text-[11px] font-semibold uppercase tracking-[0.08em]" style={day === today ? undefined : { color: 'var(--ink-2)' }}>
              {weekdayShort(day)}
            </span>
            <span className={`text-[20px] tabular-nums ${day === today ? 'font-bold' : 'font-[650]'}`}>{dayOfMonth(day)}</span>
          </div>
        ))}
      </div>
      {lanes.map((lane) => {
        const grouped = byDay(items.get(lane.id) ?? [], days);
        return (
          <div key={lane.id} role="row" data-lane={lane.id} className="grid border-t border-[var(--line)]" style={{ gridTemplateColumns: columns }}>
            <div role="rowheader" className="flex items-start gap-2 px-1 pt-2.5 text-[13px] font-medium">
              {lane.person ? <PersonAvatar initial={lane.person.initial} hue={lane.person.hue} size={20} /> : null}
              <span className="truncate">{lane.label}</span>
            </div>
            {days.map((day) => (
              <div key={day} role="cell" data-day={day} {...dayDrag.cellProps(day)} className={`flex min-h-[52px] min-w-0 flex-col gap-1 border-l border-[var(--line)] p-1.5 ${dayDrag.over === day ? 'bg-[var(--coral-soft)] shadow-[inset_0_0_0_2px_var(--coral)]' : ''}`}>
                {careLine(careFor, lane.id, day)}
                {[...(bandsFor?.(lane.id, day) ?? []), ...(grouped.get(day) ?? []).filter((instance) => lookOf(looks, instance.key).kind === 'context').map(contextBand)].map((band) => (
                  <ContextBand key={band.key} band={band} />
                ))}
                {(grouped.get(day) ?? [])
                  .filter((instance) => lookOf(looks, instance.key).kind !== 'context')
                  .map((instance) => (
                    <Chip key={instance.key} instance={instance} day={day} people={people} look={lookOf(looks, instance.key)} onOpen={onOpen} menu={menuFor ? () => menuFor(instance) : undefined} edit={dayDrag.chipOf(instance, day)} />
                  ))}
              </div>
            ))}
          </div>
        );
      })}
      {dayDrag.ask ? <ScopePopover blockKey={dayDrag.ask} onChoose={dayDrag.choose} onCancel={dayDrag.cancel} /> : null}
    </div>
  );
}
