/**
 * @file CalendarList.tsx
 * @description The pane's Calendars section, under People: each calendar the person can see (their own, the Family calendar, other people's shared ones, work and connected calendars, feeds, birthdays) with a switch, an icon for its kind and a short name, and for a calendar the person may publish a Share as a link button and menu item (ShareLinkDialog). It starts collapsed to one line ("Calendars", with how many are on) so the pane stays calm, and stays as the person left it on this device. A calendar that is off hides its events in every view; it combines with the People switches (an event shows when its calendar is on and its people rule lets it through). A work calendar also needs the private Work calendars switch above. Colour is never here: it stays per person.
 * Used by: CalendarPane.
 */
import { calendarName } from '@/lib/calendarDefault';
import { useMemo, useState } from 'react';
import { useContextMenu } from '@frameer/components';
import { LineIcon } from '@frameer/icons/LineIcon';
import { calendarRows, calendarShown, canShareAsLink, type CalendarRow } from '@/lib/calendarList';
import { useAuthStore } from '@/stores/authStore';
import { useCalendarPrefs } from '@/stores/calendarPrefsStore';
import { useCalendarStore } from '@/stores/calendarStore';
import { useMePerson } from '@/stores/mePerson';
import { ShareLinkDialog } from './ShareLinkDialog';

const KICKER = 'flex h-8 w-full items-center gap-1.5 rounded-[var(--radius-tree)] px-2 pt-0 text-[11px] font-semibold uppercase tracking-[0.08em] text-[var(--ink-2)] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]';
const ROW = 'flex min-h-8 min-w-0 py-0.5 cursor-pointer items-center gap-2.5 rounded-[var(--radius-tree)] px-2 text-sm text-[var(--ink)] hover:bg-[var(--hover)] focus-within:ring-2 focus-within:ring-[var(--coral-line)]';

function CalendarListRow({ row, shown, hidden, workOn }: { row: CalendarRow; shown: boolean; hidden: readonly string[]; workOn: boolean }) {
  const toggleCalendar = useCalendarStore((s) => s.toggleCalendar);
  const toggleWork = useCalendarStore((s) => s.toggleWork);
  const me = useAuthStore((s) => s.me?.id ?? null);
  const person = useMePerson();
  const [sharing, setSharing] = useState(false);
  const shareable = canShareAsLink(row, me, person?.role);
  // The person's own calendar goes by one name everywhere (calendarName), whatever its stored name.
  const full = row.kind === 'yours' ? calendarName(row.collection) : row.collection.name;
  const toggle = () => {
    // A work calendar that is off because Work calendars is off comes on by turning that switch on.
    if (row.kind === 'work' && !workOn) {
      toggleWork();
      if (hidden.includes(row.collection.id)) toggleCalendar(row.collection.id);
    } else toggleCalendar(row.collection.id);
  };
  const menu = useContextMenu(
    () => [
      { id: 'toggle', label: shown ? 'Hide this calendar' : 'Show this calendar', line: 'hide', onClick: () => toggle() },
      ...(shareable ? [{ id: 'share', label: 'Share as a link', line: 'copylink' as const, onClick: () => setSharing(true) }] : []),
    ],
    { label: `Actions for ${full}` },
  );
  return (
    <li {...menu.triggerProps} className="group/row flex items-center">
      <label className={`${ROW} flex-1`} title={full}>
        <input type="checkbox" className="h-4 w-4 flex-shrink-0 accent-[var(--coral)]" checked={shown} aria-label={`${full} (${row.word.toLowerCase()})`} onChange={toggle} />
        <LineIcon name={row.icon} size={18} className="flex-shrink-0 text-[var(--ink-2)]" />
        {/* Wraps at words (two lines at most) rather than cutting a name in the middle of one; the whole name is the row's tooltip. */}
        <span className="line-clamp-2 min-w-0 flex-1 leading-tight">{row.name}</span>
        <span className="flex-shrink-0 text-[12.5px] text-[var(--ink-2)]">{row.word}</span>
      </label>
      {shareable ? (
        <button
          type="button"
          aria-label={`Share ${full} as a link`}
          title="Share as a link"
          onClick={() => setSharing(true)}
          className="ml-0.5 inline-flex h-8 w-8 flex-shrink-0 items-center justify-center rounded-full text-[var(--ink-2)] outline-none hover:bg-[var(--hover)] hover:text-[var(--ink)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] max-md:h-11 max-md:w-11"
        >
          <LineIcon name="copylink" size={16} />
        </button>
      ) : null}
      {menu.menu}
      {sharing ? <ShareLinkDialog collection={row.collection} onClose={() => setSharing(false)} /> : null}
    </li>
  );
}

export function CalendarList() {
  const collections = useCalendarStore((s) => s.collections);
  const toggles = useCalendarStore((s) => s.toggles);
  const open = useCalendarPrefs((s) => s.calendarsOpen);
  const setOpen = useCalendarPrefs((s) => s.setCalendarsOpen);
  const me = useAuthStore((s) => s.me?.id ?? null);
  const rows = useMemo(() => calendarRows(collections, me), [collections, me]);
  const hidden = toggles.hiddenCalendars ?? [];
  if (rows.length === 0) return null;
  const on = rows.filter((row) => calendarShown(row, hidden, toggles.work)).length;
  return (
    <section aria-label="Calendars" className="pt-2">
      <button type="button" className={KICKER} aria-expanded={open} aria-controls="calendar-list" onClick={() => setOpen(!open)}>
        <LineIcon name={open ? 'chevrondown' : 'chevronright'} size={14} className="flex-shrink-0" />
        <span>Calendars</span>
        <span className="ml-auto font-normal normal-case tracking-normal tabular-nums">{on} of {rows.length}</span>
      </button>
      {open ? (
        <ul id="calendar-list" className="flex flex-col gap-0.5">
          {rows.map((row) => (
            <CalendarListRow key={row.collection.id} row={row} shown={calendarShown(row, hidden, toggles.work)} hidden={hidden} workOn={toggles.work} />
          ))}
        </ul>
      ) : null}
    </section>
  );
}
