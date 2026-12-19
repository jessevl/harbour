/**
 * @file PhoneNewEvent.tsx
 * @description New event on a phone: a bottom sheet in place of the typed line, with the title (16 px, so iOS does not zoom), the day and times from Frameer's pickers (an end before the start is on the next day, TimeSpanFields), All day, For (the household's avatars) and the calendar (Family or Your calendar). Save builds the same event fields the desktop draft does and goes through `createEvent`, so the write, the queue and the server's parse are the same. The desktop keeps the typed line.
 * Used by: the phone's Calendar tab.
 */
import { CALENDAR_LABEL } from '@/lib/calendarDefault';
import { useEffect, useMemo, useRef, useState } from 'react';
import { AdaptiveDialog } from '@frameer/components';
import { DateField } from '@frameer/components/ui/date';
import Switch from '@frameer/components/ui/Toggle';
import { LineIcon } from '@frameer/icons/LineIcon';
import type { EventFields } from '@/api/davTypes';
import type { Person } from '@/api/types';
import { addDays, clockOf, dayLabel, wallAt } from '@/lib/calendarDates';
import { forChoices, NEEDS_THE_CAR } from '@/lib/eventPeople';
import { parseEntry } from '@/lib/when';
import { useAuthStore } from '@/stores/authStore';
import { useContactsStore } from '@/stores/contactsStore';
import { PersonToggles } from '@/ui/PersonChip';
import { ZoneField } from '@/ui/ZoneField';
import { calendarChoice } from '@/lib/calendarDefault';
import { whenContext } from './entry';
import { absorb, type Heard, NOTHING, understoodAnything } from './phoneLine';
import { newZoneWords, zoneName } from './eventEdit';
import { NewGuests } from './NewGuests';
import { attendeesOf, type Guest } from '@/lib/guests';
import { MoreSection } from './MoreSection';
import { RepeatField } from './RepeatField';
import type { MinuteSpan } from './spanTimes';
import { TimeSpanFields } from './TimeSpanFields';
import { TravelField } from './TravelField';

interface Props {
  /** The day the sheet opens on (the chosen day of the strip). */
  day: string;
  today: string;
  tz: string;
  people: readonly Person[];
  onSave: (event: EventFields, calendar: 'family' | 'personal') => Promise<void>;
  onClose: () => void;
}

const LABEL = 'text-[12.5px] font-semibold uppercase tracking-[0.08em] text-[var(--ink-2)]';
const SEG = 'h-11 flex-1 rounded-full text-[15px] font-medium outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]';
const CHIP = 'inline-flex h-7 items-center gap-1 rounded-full bg-[var(--paper-3)] px-2.5 text-[13px] font-medium text-[var(--ink)]';

/** The guests typed in the line and those added in the field, once each. */
function mergeGuests<T extends { email: string }>(typed: readonly T[] | undefined, added: readonly T[]): T[] {
  const seen = new Set<string>();
  return [...(typed ?? []), ...added].filter((g) => !seen.has(g.email.toLowerCase()) && seen.add(g.email.toLowerCase()));
}

/** What a person changed by hand after typing; a hand change wins over the words. */
interface Manual {
  day?: string;
  allDay?: boolean;
  range?: MinuteSpan;
  forIds?: string[];
  calendar?: 'family' | 'personal';
}

export function PhoneNewEvent({ day: first, today, tz, people, onSave, onClose }: Props) {
  const [title, setTitle] = useState('');
  const [manual, setManual] = useState<Manual>({});
  const [zoneChoice, setZone] = useState<string | null>(null);
  const [travel, setTravel] = useState(0);
  const [rrule, setRrule] = useState('');
  const [car, setCar] = useState(false);
  const [busy, setBusy] = useState(false);
  const [added, setAdded] = useState<Guest[]>([]);
  // The dialog moves the focus as it opens; the title takes it back, so one line is typed at once.
  const titleField = useRef<HTMLInputElement>(null);
  useEffect(() => {
    const timer = setTimeout(() => titleField.current?.focus(), 80);
    return () => clearTimeout(timer);
  }, []);
  const me = useAuthStore((s) => s.me?.id ?? '');
  const cards = useContactsStore((s) => s.cards);
  const contacts = useMemo(() => cards.filter((c) => c.kind === 'individual' && (c.emails?.length ?? 0) > 0).map((c) => ({ name: c.name.full, email: c.emails?.[0]?.value ?? '' })), [cards]);
  // One typed line, as on the desktop: "Dentist Tim Tue 15:30" is a title, Tim, Tuesday and 15:30.
  const ctx = useMemo(() => whenContext(people, me, tz, [], contacts), [people, me, tz, contacts]);
  const parse = useMemo(() => parseEntry(title, ctx), [title, ctx]);
  // What the line has said: words that were understood leave the title and wait here as chips (phoneLine.ts).
  const [heard, setHeard] = useState<Heard>(NOTHING);
  const read = useMemo(() => absorb(heard, parse, tz), [heard, parse, tz]);
  const zone = zoneChoice ?? read.zone ?? tz;
  const day = manual.day ?? read.day ?? first;
  const allDay = manual.allDay ?? read.allDay ?? false;
  const range: MinuteSpan = manual.range ?? read.range ?? { from: 9 * 60, to: 10 * 60 };
  const forIds = manual.forIds ?? read.forIds ?? [];
  // The one default (calendarDefault.ts): the calendar the line or the switch names, else the last used, else my own.
  const calendar = calendarChoice(manual.calendar ?? read.calendar);
  const ready = (parse.title || title).trim() !== '';

  // Words are taken out of the title when they are complete (a space after them, a pause, a paste or leaving the field), never mid-word.
  const idle = useRef<ReturnType<typeof setTimeout> | null>(null);
  const settle = (line: string) => {
    const p = parseEntry(line, ctx);
    if (!understoodAnything(p)) return;
    setHeard((h) => absorb(h, p, tz));
    setTitle(`${p.title} `);
  };
  const typeTitle = (next: string) => {
    if (idle.current) clearTimeout(idle.current);
    setTitle(next);
    if (next.length - title.length > 1 || /\s$/.test(next)) settle(next);
    else idle.current = setTimeout(() => settle(next), 600);
  };
  useEffect(() => () => {
    if (idle.current) clearTimeout(idle.current);
  }, []);

  // The times are typed on the clock of the chosen zone.
  const inZone = (wall: string) => ({ dateTime: wall, tzid: zone });
  const save = async () => {
    if (!ready || busy) return;
    setBusy(true);
    const guests = read.guests.map((g) => ({ email: g.email, ...(g.name ? { name: g.name } : {}), partstat: 'needs-action', role: 'req-participant' }));
    const event: EventFields = {
      ...(read.words.location ? { location: read.words.location } : {}),
      ...(read.words.place ? { place: read.words.place } : {}),
      ...(guests.length > 0 || added.length > 0 ? { attendees: mergeGuests(guests, attendeesOf(added)) } : {}),
      summary: (parse.title || title).trim(),
      ...(allDay ? { start: { date: day }, end: { date: addDays(day, 1) } } : { start: inZone(wallAt(day, range.from)), end: inZone(wallAt(day, range.to)) }),
      ...(!allDay && travel > 0 ? { travel } : {}),
      ...(forIds.length > 0 ? { for: forIds } : {}),
      ...((rrule || read.words.rrule) ? { rrule: rrule || (read.words.rrule ?? '') } : {}),
      ...(car ? { car: true } : {}),
    };
    try {
      await onSave(event, calendar);
    } finally {
      setBusy(false);
    }
  };

  const understood = [
    ...forIds.map((id) => ({ key: `for-${id}`, icon: 'family' as const, text: people.find((p) => p.id === id)?.name ?? '' })),
    ...(read.when ? [{ key: 'day', icon: 'calendar' as const, text: dayLabel(day) }] : []),
    ...(read.when && !allDay ? [{ key: 'time', icon: 'hours' as const, text: read.hasEnd ? `${clockOf(range.from)} to ${clockOf(range.to)}` : clockOf(range.from) }] : []),
    ...(zone !== tz && read.when ? [{ key: 'zone', icon: 'globe' as const, text: zoneName(zone) }] : []),
    ...(read.place ? [{ key: 'place', icon: 'places' as const, text: read.place }] : []),
    ...read.guests.map((g) => ({ key: `guest-${g.email}`, icon: 'people' as const, text: g.name || g.email })),
  ].filter((chip) => chip.text !== '');

  return (
    <AdaptiveDialog onClose={onClose} title="New event" size="sm">
      <form
        className="flex flex-col gap-4"
        onSubmit={(event) => {
          event.preventDefault();
          void save();
        }}
      >
        <input ref={titleField} autoFocus value={title} onChange={(event) => typeTitle(event.target.value)} onBlur={() => settle(title)} aria-label="Title" placeholder="Dentist Tim Tue 15:30" autoComplete="off" className="h-11 border-b border-[var(--line-2)] bg-transparent text-base font-semibold text-[var(--ink)] outline-none placeholder:text-[var(--ink-2)]" />
        {understood.length > 0 ? (
          <ul aria-label="What was understood" className="-mt-2 flex flex-wrap gap-1.5">
            {understood.map((chip) => (
              <li key={chip.key} className={CHIP}>
                <LineIcon name={chip.icon} size={14} inherit />
                {chip.text}
              </li>
            ))}
          </ul>
        ) : null}
        <DateField label="Day" today={today} quick value={day} onChange={(next) => next && setManual((m) => ({ ...m, day: next }))} />
        <div className="flex min-h-11 items-center gap-3 text-[15px] text-[var(--ink)]">
          <span className="flex-1" aria-hidden="true">
            All day
          </span>
          <Switch checked={allDay} onChange={(on) => setManual((m) => ({ ...m, allDay: on }))} label="All day" />
        </div>
        {allDay ? null : <TimeSpanFields value={range} onChange={(next) => setManual((m) => ({ ...m, range: next }))} />}
        <div className="flex flex-col gap-1.5">
          <span className={LABEL}>Guests</span>
          <NewGuests value={added} onChange={setAdded} />
        </div>
        <div className="flex flex-col gap-2">
          <span className={LABEL}>For</span>
          <PersonToggles people={forChoices(people, forIds)} selected={forIds} onToggle={(id) => setManual((m) => ({ ...m, forIds: forIds.includes(id) ? forIds.filter((i) => i !== id) : [...forIds, id] }))} />
        </div>
        <div className="flex flex-col gap-1.5">
          <div role="group" aria-label="Calendar" className="flex gap-1 rounded-full bg-[var(--paper-3)] p-[3px]">
            {(['family', 'personal'] as const).map((which) => (
              <button key={which} type="button" aria-pressed={calendar === which} onClick={() => setManual((m) => ({ ...m, calendar: which }))} className={`${SEG} ${calendar === which ? 'bg-[var(--paper)] text-[var(--ink)] shadow-[var(--shadow-pill)]' : 'text-[var(--ink-2)]'}`}>
                {CALENDAR_LABEL[which]}
              </button>
            ))}
          </div>
          <span data-testid="calendar-words" className="px-1 text-[12.5px] text-[var(--ink-2)]">
            {calendar === 'family' ? 'Family calendar — everyone at home sees it' : 'Only my calendar'}
          </span>
        </div>
        <MoreSection summary="">
          <div className="flex flex-col gap-4">
            {allDay ? null : (
              <>
                <div className="flex flex-col gap-1.5" data-testid="zone-row">
                  <span className={LABEL}>Time zone</span>
                  <ZoneField label="Time zone" value={zone} onPick={(picked) => setZone(picked === '' ? tz : picked)} className="h-11 text-base!" />
                  <span className="text-[12.5px] text-[var(--ink-2)]">{newZoneWords(day, clockOf(range.from), tz, zone) ?? `Same as the household, ${zoneName(tz)}`}</span>
                </div>
                <div className="flex flex-col gap-1.5">
                  <span className={LABEL}>Travel</span>
                  <TravelField value={travel} start={clockOf(range.from)} onChange={setTravel} />
                </div>
              </>
            )}
            <div className="flex flex-col gap-1.5">
              <span className={LABEL}>Repeat</span>
              <RepeatField value={rrule || (read.words.rrule ?? '')} onChange={setRrule} day={day} allDay={allDay} tzid={tz} today={today} />
            </div>
            <label className="flex min-h-11 items-center gap-3 text-[15px] text-[var(--ink)]">
              <input type="checkbox" checked={car} onChange={(event) => setCar(event.target.checked)} className="h-5 w-5 accent-[var(--coral-strong)]" />
              {NEEDS_THE_CAR}
            </label>
          </div>
        </MoreSection>
        {/* Stuck to the foot of the sheet: as the chips and rows grow the sheet scrolls, and Add stays inside the screen, above the home indicator and the keyboard. */}
        <div data-testid="add-bar" className="sticky bottom-0 z-10 -mx-1 bg-[var(--paper-2)] px-1 pb-[max(10px,env(safe-area-inset-bottom))] pt-2 shadow-[0_-8px_8px_-8px_var(--line)]">
          <button type="submit" disabled={!ready || busy} className="h-12 w-full rounded-full bg-[var(--coral-strong)] text-base font-semibold text-white outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] disabled:opacity-50">
            Add
          </button>
        </div>
      </form>
    </AdaptiveDialog>
  );
}
