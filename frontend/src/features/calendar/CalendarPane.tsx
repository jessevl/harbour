/**
 * @file CalendarPane.tsx
 * @description What the calendar puts in the section pane: the mini month (Frameer's CalendarGrid, stretched to the pane's width so the pane never scrolls sideways, its weeks from the household's first day: the shown week as a tinted band with its ISO week number under it (from Sunday, its Monday's week), today ringed, a day opens that week), People (a toggle for each person, each with a right-click menu: Show only this, Hide, Colour, Default reminder (your own calendar) and Settings, one for Everyone (an adult's right-click: the Family calendar's Default reminder), the household's items that are for nobody in particular, one for Work calendars, which starts off and says "private", and one for Public holidays (the country's holidays as quiet chips, on at first), then Calendars (CalendarList: a switch for each calendar, collapsed at first), then "Add a calendar from a link" for adults (SubscribeDialog) and "Import a calendar file" for adults and kids (ImportCalendarDialog)), and Recently deleted (adults and kids, who have calendars to change). There is no Care toggle: the care plan's bands follow the children.
 * Used by: the section pane for Calendar (docked, floating and in the phone's drawer), as a lazy chunk.
 */
import { useState } from 'react';
import { useLocation, useNavigate } from '@tanstack/react-router';
import { AppLink } from '@frameer/shell/AppLink';
import { toastError, useContextMenu } from '@frameer/components';
import { CalendarGrid } from '@frameer/components/ui/date';
import { LineIcon } from '@frameer/icons/LineIcon';
import { addDays, monthStart, nowIn, weekStart } from '@/lib/calendarDates';
import { useCalendarStore } from '@/stores/calendarStore';
import { useHouseholdStore } from '@/stores/householdStore';
import { useMePerson } from '@/stores/mePerson';
import { patchPerson, type Hue } from '@/api';
import { patchCollectionAlarm } from '@/api/calendarApi';
import type { CalCollection } from '@/api/davTypes';
import type { Person } from '@/api/types';
import { rowWeek } from '@/lib/isoWeek';
import { requestErrorMessage } from '@/stores/authStore';
import { calendarMenu, familyMenu, type DefaultReminders } from './calendarMenu';
import { PersonAvatar } from '@/ui/PersonAvatar';
import { ImportCalendarDialog } from '@/ui/ImportCalendarDialog';
import { SubscribeDialog } from '@/ui/SubscribeDialog';
import { CalendarList } from './CalendarList';

const NO_PEOPLE: readonly Person[] = [];
const DELETED_PATH = '/calendar/deleted';
const KICKER = 'px-2 pb-1 pt-3.5 text-[11px] font-semibold uppercase tracking-[0.08em] text-[var(--ink-2)]';
const ROW = 'flex h-8 min-w-0 cursor-pointer items-center gap-2.5 rounded-[var(--radius-tree)] px-2 text-sm text-[var(--ink)] hover:bg-[var(--hover)] focus-within:ring-2 focus-within:ring-[var(--coral-line)]';

function MiniMonth() {
  const anchor = useCalendarStore((s) => s.anchor);
  const tz = useCalendarStore((s) => s.tz);
  const first = useCalendarStore((s) => s.firstDay);
  const goTo = useCalendarStore((s) => s.goTo);
  const [shown, setShown] = useState<{ anchor: string; month: string } | null>(null);
  // The month follows the day the calendar is on, until the person pages through months.
  const month = shown && shown.anchor === anchor ? shown.month : monthStart(anchor || nowIn(tz).date);
  const today = nowIn(tz).date;
  const week = anchor ? weekStart(anchor, first) : '';

  return (
    <div className="min-w-0 px-0.5 pb-0.5 pt-1 [&>div]:w-full!" aria-label="Mini month" role="group">
      <CalendarGrid
        value={anchor || null}
        onChange={goTo}
        today={today}
        month={month}
        weekStartsOn={first}
        onMonthChange={(next) => setShown({ anchor, month: next })}
        range={week ? { from: week, to: addDays(week, 6) } : undefined}
      />
      {week ? <p className="px-2 pt-1 text-[11.5px] tabular-nums text-[var(--ink-2)]">Week {rowWeek(week)}</p> : null}
    </div>
  );
}

/** The default reminder of a calendar and how to change it; the answer replaces the calendar in the store, so the panels offer the new default at once. */
function useDefaultReminders(collection: CalCollection | undefined): DefaultReminders | undefined {
  if (!collection) return undefined;
  return {
    timed: collection.alarmTimed ?? '',
    day: collection.alarmDay ?? '',
    set: (kind, trigger) => {
      patchCollectionAlarm(collection, kind === 'timed' ? { alarmTimed: trigger } : { alarmDay: trigger })
        .then((next) => useCalendarStore.setState((s) => ({ collections: s.collections.map((c) => (c.id === next.id ? next : c)) }), false))
        .catch((error: unknown) => toastError(requestErrorMessage(error, 'Could not save the default reminder')));
    },
  };
}

function PersonRow({ person, all, box }: { person: Person; all: readonly string[]; box: string }) {
  const navigate = useNavigate();
  const me = useMePerson();
  const hidden = useCalendarStore((s) => s.toggles.hiddenPeople.includes(person.id));
  const refresh = useHouseholdStore((s) => s.refresh);
  const { togglePerson, showOnlyPerson } = useCalendarStore.getState();
  const mine = me?.id === person.id;
  const reminders = useDefaultReminders(useCalendarStore((s) => (mine ? s.collections.find((c) => c.owner === person.id && c.slug === 'personal') : undefined)));
  const menu = useContextMenu(
    () =>
      calendarMenu(person, !hidden, mine || me?.admin === true, {
        showOnly: () => showOnlyPerson(person.id, all),
        toggleShown: () => togglePerson(person.id),
        setHue: (hue: Hue) => {
          patchPerson(person.id, { hue })
            .then(() => refresh())
            .catch((error: unknown) => toastError(requestErrorMessage(error, 'Could not change the colour')));
        },
        settings: () => void navigate({ to: '/settings/$section', params: { section: mine ? 'account' : 'people' } }),
      }, reminders),
    { label: `Actions for ${person.name}'s calendar` },
  );
  return (
    <li {...menu.triggerProps}>
      <label className={ROW}>
        <input type="checkbox" className={box} checked={!hidden} onChange={() => togglePerson(person.id)} />
        <PersonAvatar initial={person.initial} hue={person.hue} size={20} />
        <span className="min-w-0 flex-1 truncate">{person.name}</span>
      </label>
      {menu.menu}
    </li>
  );
}

/** Everyone: the family's items. An adult's right-click opens the family calendar's Default reminder. */
function EveryoneRow({ box, checked, onChange }: { box: string; checked: boolean; onChange: () => void }) {
  const me = useMePerson();
  const reminders = useDefaultReminders(useCalendarStore((s) => (me?.role === 'adult' ? s.collections.find((c) => c.family && c.slug === 'family') : undefined)));
  const menu = useContextMenu(() => (reminders ? familyMenu(reminders) : []), { label: 'Actions for the family calendar', disabled: !reminders });
  return (
    <li {...menu.triggerProps}>
      <label className={ROW}>
        <input type="checkbox" className={box} checked={checked} onChange={onChange} />
        <span aria-hidden="true" className="inline-flex h-5 w-5 flex-shrink-0 items-center justify-center rounded-full bg-[var(--hue-gray-fill)] text-[var(--hue-gray-ink)] shadow-[inset_0_0_0_1.5px_var(--hue-gray-stroke)]">
          <LineIcon name="family" size={12} inherit />
        </span>
        <span className="min-w-0 flex-1 truncate">Everyone</span>
      </label>
      {menu.menu}
    </li>
  );
}

function Toggles() {
  const people = useHouseholdStore((s) => s.household?.people ?? NO_PEOPLE);
  const toggles = useCalendarStore((s) => s.toggles);
  const toggleEveryone = useCalendarStore((s) => s.toggleEveryone);
  const toggleWork = useCalendarStore((s) => s.toggleWork);
  const toggleHolidays = useCalendarStore((s) => s.toggleHolidays);
  const toggleHandoffs = useCalendarStore((s) => s.toggleHandoffs);
  const shown = people.filter((person) => person.role === 'adult' || person.role === 'kid');
  const BOX = 'h-4 w-4 flex-shrink-0 accent-[var(--coral)]';
  return (
    <section aria-label="People">
      <h3 className={KICKER}>People</h3>
      <ul className="flex flex-col gap-0.5">
        {shown.map((person) => (
          <PersonRow key={person.id} person={person} all={shown.map((p) => p.id)} box={BOX} />
        ))}
        <EveryoneRow box={BOX} checked={toggles.everyone} onChange={toggleEveryone} />
        <li>
          <label className={`${ROW} text-[var(--ink-2)]`} title="Work calendars are private: only you see them">
            <input type="checkbox" className={BOX} checked={toggles.work} onChange={toggleWork} />
            {/* The lock says it is private, so the name keeps the whole row. */}
            <LineIcon name="lock" size={18} className="flex-shrink-0" />
            <span className="min-w-0 flex-1 truncate">Work calendars</span>
            <span className="sr-only">private</span>
          </label>
        </li>
        <li>
          <label className={`${ROW} text-[var(--ink-2)]`}>
            <input type="checkbox" className={BOX} checked={toggles.holidays !== false} onChange={toggleHolidays} />
            <LineIcon name="flag" size={18} className="flex-shrink-0" />
            <span className="min-w-0 flex-1 truncate">Public holidays</span>
          </label>
        </li>
        <li>
          <label className={`${ROW} text-[var(--ink-2)]`}>
            <input type="checkbox" className={BOX} checked={toggles.handoffs !== false} onChange={toggleHandoffs} />
            <LineIcon name="handoff" size={18} className="flex-shrink-0" />
            <span className="min-w-0 flex-1 truncate">Show care handoffs</span>
          </label>
        </li>
      </ul>
    </section>
  );
}

const ADD_ROW = 'flex h-8 w-full items-center gap-2.5 rounded-[var(--radius-tree)] px-2 text-sm text-[var(--ink-2)] outline-none hover:bg-[var(--hover)] hover:text-[var(--ink)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]';

function AddCalendars() {
  const me = useMePerson();
  const [open, setOpen] = useState<'link' | 'file' | null>(null);
  // A file goes into the person's own calendar (or Family for an adult).
  if (me?.role !== 'adult' && me?.role !== 'kid') return null;
  return (
    <div className="flex flex-col gap-0.5 px-2 pt-3">
      {me.role === 'adult' ? (
        <button type="button" className={ADD_ROW} onClick={() => setOpen('link')}>
          <LineIcon name="copylink" size={18} className="flex-shrink-0" />
          <span className="min-w-0 truncate">Add a calendar from a link</span>
        </button>
      ) : null}
      <button type="button" className={ADD_ROW} onClick={() => setOpen('file')}>
        <LineIcon name="upload" size={18} className="flex-shrink-0" />
        <span className="min-w-0 truncate">Import a calendar file</span>
      </button>
      {open === 'link' ? <SubscribeDialog onClose={() => setOpen(null)} /> : null}
      {open === 'file' ? <ImportCalendarDialog onClose={() => setOpen(null)} /> : null}
    </div>
  );
}

/** Recently deleted, for everyone who has a calendar of their own to change. */
function RecentlyDeletedLink() {
  const me = useMePerson();
  const { pathname } = useLocation();
  if (me?.role !== 'adult' && me?.role !== 'kid') return null;
  const current = pathname === DELETED_PATH;
  return (
    <div className="px-2">
      <AppLink
        href={DELETED_PATH}
        aria-current={current ? 'page' : undefined}
        className={`flex h-8 w-full items-center gap-2.5 rounded-[var(--radius-tree)] px-2 text-sm outline-none hover:bg-[var(--hover)] hover:text-[var(--ink)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] ${current ? 'bg-[var(--active)] text-[var(--ink)]' : 'text-[var(--ink-2)]'}`}
      >
        <LineIcon name="trash" size={18} className="flex-shrink-0" />
        <span className="min-w-0 truncate">Recently deleted</span>
      </AppLink>
    </div>
  );
}

export function CalendarPane() {
  return (
    <div className="flex flex-col gap-0.5" data-testid="calendar-pane">
      <MiniMonth />
      <Toggles />
      <CalendarList />
      <AddCalendars />
      <RecentlyDeletedLink />
    </div>
  );
}
