/**
 * @file NewEventPanel.tsx
 * @description The full panel for a new event, reached from "More options" in the drag popover or Tab in the typed line: the title large, the day and times (WhenRows: no All day switch; a To earlier than From, or a slot that reached the bottom of the day, ends on the next day and shows a day and a time for each end; "Remove time" makes it all-day and "Add time" brings a time back), who it is for, whether it needs the car, the repeat, the place, the calendar (Family or the person's own). Under Needs the car, free and busy shows the time of the people it is for (yourself on your own calendar) around it, and, with Needs the car, who else needs the car then. "Create event" (Enter in a field or Cmd/Ctrl+Enter) queues the event and closes the panel; Cancel and Escape drop it.
 * Used by: the calendar page (through PanelContent).
 */
import { CALENDAR_LABEL } from '@/lib/calendarDefault';
import { useRef } from 'react';
import { PropertyGrid, PropertyRow } from '@frameer/components/ui/PropertyRow';
import type { EventFields } from '@/api/davTypes';
import type { Person } from '@/api/types';
import { addDays, clockOf, nowIn, wallAt } from '@/lib/calendarDates';
import { forChoices, NEEDS_THE_CAR } from '@/lib/eventPeople';
import { useAuthStore } from '@/stores/authStore';
import { useCalendarStore } from '@/stores/calendarStore';
import { defaultWords } from '@/lib/reminderEdit';
import type { EventDraft } from '@/stores/calendarStore';
import { FIELD } from '@/ui/fields';
import { ZoneField } from '@/ui/ZoneField';
import { PersonToggles } from '@/ui/PersonChip';
import { carUsesOn } from '@/lib/freeBusy';
import { nextHalfHour, newZoneWords, zoneName } from './eventEdit';
import { TravelField } from './TravelField';
import { MoreSection } from './MoreSection';
import { VideoCallRow } from './VideoCallRow';
import { pastedCall } from '@/lib/videoLink';
import { NewGuests } from './NewGuests';
import { attendeesOf } from '@/lib/guests';
import { FindTime } from './FindTime';
import { FreeBusy } from './FreeBusy';
import { PanelFooter } from './PanelFooter';
import { ReminderField } from './ReminderField';
import { RepeatField } from './RepeatField';
import { draftTimesChanged, draftWhen } from './spanTimes';
import { usePlanningDay } from './usePlanningDay';
import { usePanelKeys } from './usePanelKeys';
import { WhenRows } from './WhenRows';
import { TitleField } from '@/ui/TitleField';

interface Props {
  draft: EventDraft;
  people: readonly Person[];
  tz: string;
  onChange: (draft: EventDraft) => void;
  onCreate: (event: EventFields, calendar: 'family' | 'personal') => void;
  onClose: () => void;
}

export function NewEventPanel({ draft, people, tz, onChange, onCreate, onClose }: Props) {
  const set = (patch: Partial<EventDraft>) => onChange({ ...draft, ...patch });
  const allDay = draft.from === null;
  const root = useRef<HTMLFormElement>(null);
  const me = useAuthStore((s) => s.me?.id ?? '');
  const planning = usePlanningDay(draft.day);
  const today = nowIn(tz).date;
  const calendars = useCalendarStore((s) => s.collections);
  const target = calendars.find((c) => (draft.calendar === 'family' ? c.family && c.slug === 'family' : c.owner === me && c.slug === 'personal'));

  // An all-day event over several days (from the all-day row) keeps its last day; the end is the day after, as iCalendar has it.
  const lastDay = allDay && draft.endDay && draft.endDay > draft.day ? draft.endDay : undefined;
  // A timed draft's end is minutes after midnight of its day, past 1440 when it ends the next day; free and busy look at the first day.
  const from = draft.from ?? 0;
  const to = draft.to ?? from + 60;
  const toToday = Math.min(to, 1440);

  // The times are typed on the clock of the chosen zone: 09:00 with New York is 09:00 TZID=America/New_York (15:00 here).
  const zone = draft.zone && draft.zone !== tz ? draft.zone : tz;
  const create = () => {
    if (draft.title.trim() === '') return;
    const event: EventFields = {
      summary: draft.title.trim(),
      start: allDay ? { date: draft.day } : { dateTime: `${draft.day}T${clockOf(from)}:00`, tzid: zone },
      ...(allDay ? (lastDay ? { end: { date: addDays(lastDay, 1) } } : {}) : { end: { dateTime: wallAt(draft.day, to), tzid: zone } }),
      ...(!allDay && draft.travel ? { travel: draft.travel } : {}),
      ...(draft.for.length > 0 ? { for: draft.for } : {}),
      ...(draft.location.trim() ? { location: draft.location.trim() } : {}),
      ...(draft.rrule ? { rrule: draft.rrule } : {}),
      ...(draft.car ? { car: true } : {}),
      ...(draft.conference ? { conference: draft.conference } : {}),
      ...(draft.source ? { source: draft.source } : {}),
      ...(draft.notes ? { description: draft.notes } : {}),
      ...(draft.reminders ? { reminders: draft.reminders } : {}),
      ...((draft.guests?.length ?? 0) > 0 ? { attendees: attendeesOf(draft.guests) } : {}),
    };
    onCreate(event, draft.calendar);
  };
  usePanelKeys(root, { onEscape: onClose, onSubmit: create });

  return (
    <form
      ref={root}
      aria-label="New event, all details"
      className="flex flex-1 flex-col"
      onSubmit={(event) => {
        event.preventDefault();
        create();
      }}
    >
      <div className="flex flex-col gap-5 px-5 pb-6 pt-4 max-sm:px-3">
        <TitleField autoFocus value={draft.title} onChange={(title) => set({ title })} placeholder="Title" />
        <PropertyGrid>
          <WhenRows
            value={draftWhen(draft, lastDay)}
            today={today}
            onChange={(change) => {
              if (allDay) set({ day: change.day ?? draft.day, endDay: change.endDay && change.endDay > (change.day ?? draft.day) ? change.endDay : undefined });
              else set(draftTimesChanged(draft, change));
            }}
            onRemoveTime={() => set({ from: null, to: null })}
            onAddTime={() => {
              const from = nextHalfHour(nowIn(tz).minutes);
              set({ from, to: from + 60, endDay: undefined });
            }}
          />
        </PropertyGrid>

        <PropertyGrid>
          <VideoCallRow link={pastedCall(draft.conference ?? '')} added={draft.conference ?? ''} writable onChange={(conference) => set({ conference })} />
        </PropertyGrid>

        <PropertyGrid>
          <PropertyRow line="people" tone="grey" label="Guests" className="items-start">
            <NewGuests value={draft.guests ?? []} onChange={(guests) => set({ guests })} />
          </PropertyRow>
          <PropertyRow line="places" tone="grey" label="Place">
            <input value={draft.location} onChange={(event) => set({ location: event.target.value })} aria-label="Place" placeholder="Add a place" className={`${FIELD} w-full`} />
          </PropertyRow>
          <PropertyRow line="bell" tone="grey" label="Reminders" className="items-start">
            <ReminderField
              value={draft.reminders ?? []}
              onChange={(reminders) => set({ reminders })}
              allDay={allDay}
              preferred={(allDay ? target?.alarmDay : target?.alarmTimed) ?? ''}
              {...(draft.reminders === undefined ? { inherit: defaultWords(target, allDay) } : {})}
            />
          </PropertyRow>
          <PropertyRow tone="grey" label="Calendar">
            <div role="group" aria-label="Calendar" className="inline-flex rounded-xl bg-[var(--paper-3)] p-[3px]">
              {(['family', 'personal'] as const).map((value) => (
                <button key={value} type="button" aria-pressed={draft.calendar === value} onClick={() => set({ calendar: value })} className={`h-[30px] rounded-[9px] px-3 text-[13px] font-medium outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] ${draft.calendar === value ? 'bg-[var(--paper)] text-[var(--ink)] shadow-[var(--shadow-pill)]' : 'text-[var(--ink-2)]'}`}>
                  {CALENDAR_LABEL[value]}
                </button>
              ))}
            </div>
            <span data-testid="calendar-words" className="mt-1 block text-[12.5px] text-[var(--ink-2)]">
              {draft.calendar === 'family' ? 'Family calendar: everyone at home sees it' : 'Your own calendar: only you see it'}
            </span>
          </PropertyRow>
          {draft.calendar === 'family' || draft.for.length > 0 || draft.car === true ? (
            <>
              <PropertyRow tone="grey" label="For">
                <PersonToggles people={forChoices(people, draft.for)} selected={draft.for} onToggle={(id) => set({ for: draft.for.includes(id) ? draft.for.filter((p) => p !== id) : [...draft.for, id] })} />
              </PropertyRow>
              <PropertyRow tone="grey" label="Car">
                <label className="flex items-center gap-2">
                  <input type="checkbox" checked={draft.car === true} onChange={(event) => set({ car: event.target.checked })} className="h-4 w-4 accent-[var(--coral-strong)]" />
                  {NEEDS_THE_CAR}
                </label>
              </PropertyRow>
            </>
          ) : null}
        </PropertyGrid>

        <MoreSection openWhen={draft.car === true} summary={[draft.rrule ? 'Repeats' : '', (draft.travel ?? 0) > 0 ? 'Travel' : '', zone !== tz ? zoneName(zone) : ''].filter((part) => part !== '').join(' · ')}>
          <PropertyGrid>
            {allDay ? null : (
              <PropertyRow line="globe" tone="grey" label="Time zone" className="items-start">
                <div className="flex min-w-0 flex-col gap-1" data-testid="zone-row">
                  <ZoneField label="Time zone" value={zone} onPick={(picked) => set({ zone: picked === '' || picked === tz ? undefined : picked })} />
                  <span className="text-[12.5px] text-[var(--ink-2)]">{newZoneWords(draft.day, clockOf(from), tz, zone) ?? `Same as the household, ${zoneName(tz)}`}</span>
                </div>
              </PropertyRow>
            )}
            {allDay ? null : (
              <PropertyRow line="car" tone="grey" label="Travel">
                <TravelField value={draft.travel ?? 0} start={clockOf(from)} onChange={(travel) => set({ travel })} />
              </PropertyRow>
            )}
            <PropertyRow line="upcoming" tone="grey" label="Repeat" className="items-start">
              <RepeatField value={draft.rrule} onChange={(rrule) => set({ rrule })} day={draft.day} allDay={allDay} tzid={tz} today={today} />
            </PropertyRow>
          </PropertyGrid>
          {allDay ? null : (
            <>
              <FreeBusy
                day={draft.day}
                from={from}
                to={toToday}
                who={draft.for.length > 0 ? draft.for : draft.calendar === 'personal' && me ? [me] : []}
                people={people}
                instances={planning.instances}
                collections={planning.collections}
                carUses={draft.car === true ? carUsesOn(planning.instances, draft.day, from, toToday) : null}
              />
              <FindTime day={draft.day} who={draft.for.length > 0 ? draft.for : me ? [me] : []} people={people} tz={tz} minutes={to - from} onPick={(day, from, to) => set({ day, from, to })} />
            </>
          )}
        </MoreSection>

      </div>
      <PanelFooter canCreate={draft.title.trim() !== ''} onCreate={create} onCancel={onClose} />
    </form>
  );
}
