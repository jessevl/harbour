/**
 * @file EventPanel.tsx
 * @description The side panel's view of one event: its title, the origin line directly under it (where it came from, always here, with a link to the mail's thread for someone who reads it), the day and times on Frameer's property grid (WhenRows: the Day field over From and To, "Remove time" to make the event all-day and an "Add time" chip to bring a time back; an event that ends after midnight shows an end day and time), who it is for, free and busy for those people around its time while it can be moved, whether it needs the car (and who else needs it then), the place, and reminders (ReminderField: a choice for each, Remove and Add a reminder; for a repeating event they follow the scope like the repeat). It saves by itself (useEventDraft): text 600 ms after the last key, choices at once, a waiting change flushed on leaving a field, Enter, Escape, deselecting and closing; the footer has Delete on the left and the quiet saving state (dot, check, "Saved") on the right. A repeating event shows where its changes go (only this event, this and following, all events) at the top, and its Repeat row is a field (RepeatField) for all events and this and following, words for one event; the place has an Open in maps link and the notes' web addresses are links; an event with a video call (lib/videoLink: in the provider's conference data, the URL, the place or the notes) has a **Join** row above the place, which opens the call in a new tab; Delete follows the same choice and deletes at once with an Undo toast (deleteQuestion, as the menu does); for an event with guests deleted whole it asks first "Tell the 3 people?": yes deletes it and the server sends the cancellation by mail, "Delete without telling" deletes it quietly; the Guests section adds and removes guests and shows their answers. Escape flushes a waiting change, and the next Escape, the close button or a click on empty stage deselect the event. After a 412 the panel says "Changed elsewhere". Kids and others who may not write see the event without fields to change. A drop-off or pick-up of the care plan shows HandoffFields instead of the day, times, people, place and car: its times that day and who does it, with no choice of scope (that occurrence only).
 * Used by: the calendar page (through PanelContent) and the phone's event sheet.
 */
import { useEffect, useRef, useState, type KeyboardEvent } from 'react';
import { AppLink } from '@frameer/shell/AppLink';
import { LineIcon } from '@frameer/icons/LineIcon';
import { PropertyGrid, PropertyRow } from '@frameer/components/ui/PropertyRow';
import type { CalCollection, CalObject, Instance } from '@/api/davTypes';
import type { Person } from '@/api/types';
import { addDays, clock, dayOf, minutesOf, nowIn } from '@/lib/calendarDates';
import { describeRepeat } from '@/lib/repeatWords';
import { originOf, type Origin } from '@/lib/eventOrigin';
import { carUsesOn } from '@/lib/freeBusy';
import { threadPath } from '@/lib/mailSelect';
import { forChoices, NEEDS_THE_CAR } from '@/lib/eventPeople';
import { videoLink } from '@/lib/videoLink';
import { TitleField } from '@/ui/TitleField';
import { useSyncStore } from '@/stores/syncStore';
import { useGuestChangeStore } from '@/stores/guestChangeStore';
import { liveId } from '@/sync/engine/replacedIds';
import { FIELD } from '@/ui/fields';
import { LinkedText } from '@/ui/LinkedText';
import { PersonToggles } from '@/ui/PersonChip';
import { ZoneField } from '@/ui/ZoneField';
import { leaveWords } from '@/lib/travel';
import { TravelField } from './TravelField';
import { CardBody } from './CardBody';
import { MoreSection } from './MoreSection';
import { VideoCallRow } from './VideoCallRow';
import { JoinButton } from '@/ui/VideoJoin';
import { EDIT_SCOPES, editContext, forLine, reminderLabel, whenWords, withTime, withoutTime, withZone, zoneName, zoneRangeWords, zoneWords, type EditFields, type EditScope } from './eventEdit';
import { askDelete, deleteWithUndo } from './deleteQuestion';
import { duplicateEvent } from './duplicate';
import { NoteLinks, PlaceLink } from './EventLinks';
import { FindTime } from './FindTime';
import { CarClashNote, FreeBusy } from './FreeBusy';
import { GuestSection } from './GuestSection';
import { HandoffFields } from './HandoffFields';
import { ReminderField } from './ReminderField';
import { RepeatField } from './RepeatField';
import { usePlanningDay } from './usePlanningDay';
import { SaveFooter } from './SaveStatus';
import { useEventDraft } from './useEventDraft';
import { usePanelKeys } from './usePanelKeys';
import { WhenRows } from './WhenRows';

interface Props {
  instance: Instance;
  object: CalObject | undefined;
  people: readonly Person[];
  /** The calendar the event is in: its owner and colour decide the colour of an event for nobody. */
  collection: CalCollection | undefined;
  tz: string;
  changedElsewhere: boolean;
  /** Deselects the event. */
  onClose: () => void;
  /** In the anchored card (EventCard): the slim form of the panel, whose "More options" grows into the full sheet (`onMore`). */
  card?: { onMore: (scope: EditScope) => void };
  /** The sheet grew out of the card: its More options are open already. */
  grown?: boolean;
  /** Where changes go when the sheet opens (the choice made in the card). */
  startScope?: EditScope;
}

/** "16:45" to minutes after midnight. */
const toMinutes = (value: string) => Number(value.slice(0, 2)) * 60 + Number(value.slice(3, 5));

/** Minutes after midnight as "16:45". */
const hhmm = (minutes: number) => `${String(Math.floor(minutes / 60)).padStart(2, '0')}:${String(minutes % 60).padStart(2, '0')}`;

/** The time fields of a draft, so a change of them leaves a title still being typed alone. */
const timesOf = ({ start, end, endDay }: EditFields) => ({ start, end, endDay });

/** Where the event came from, in the same place for every event. A mail the viewer reads links to its thread. */
function OriginLine({ origin, slim = false }: { origin: Origin; slim?: boolean }) {
  return (
    <p data-testid="origin-line" className={`${slim ? '-mt-1' : '-mt-3.5'} flex min-w-0 items-center gap-1.5 text-[13px] text-[var(--ink-2)]`}>
      <LineIcon name={origin.thread ? 'inbox' : 'calendar'} size={15} inherit />
      {origin.thread ? (
        <AppLink href={threadPath({ kind: 'box', box: 'inbox' }, origin.thread)} className="min-w-0 truncate text-[var(--ink)] underline decoration-[var(--line-2)] underline-offset-2 outline-none hover:decoration-[var(--ink)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]">
          {origin.line}
        </AppLink>
      ) : (
        <span className="min-w-0 truncate">{origin.line}</span>
      )}
    </p>
  );
}

export function EventPanel({ instance, object, people, collection, tz, changedElsewhere, onClose, card, grown = false, startScope }: Props) {
  const writable = !instance.readOnly && !(object?.readOnly ?? false);
  // A drop-off or pick-up of the care plan: its own fields, that day only; kids get it read-only.
  const handoff = writable && instance.plan != null && instance.handoff != null;
  // In the card a person who may change the event sees the everyday fields; notes, reminders, the car and More options are one press away.
  const slim = card !== undefined && writable && !handoff;
  const { draft, problem, status, waiting, askable, scope, setScope, type, choose, flush } = useEventDraft({ instance, object, people, collection, tz, ...(startScope ? { scope: startScope } : {}) });
  const root = useRef<HTMLDivElement>(null);
  // Changes made while the event is open are gathered; the guests are asked about them once, when it closes (guestChangeStore).
  const objectId = liveId(instance.object);
  useEffect(() => {
    const store = useGuestChangeStore.getState();
    store.hold(objectId);
    // After the unmount's own write has been queued (it notes the change a moment later).
    return () => void setTimeout(() => store.release(objectId), 300);
  }, [objectId]);
  const offline = !useSyncStore((s) => s.isOnline);

  const [asking, setAsking] = useState(false);
  const guests = object?.master.attendees?.length ?? 0;
  const wholeEvent = !askable || scope === 'series';
  // The panel asks about guests in place (the menu and the swipe in a dialog); the delete itself is deleteQuestion's, with Undo.
  const removeNow = (silent = false) => {
    void deleteWithUndo(instance, 'series', { silent, told: silent ? 0 : guests });
    onClose();
  };
  // A delete has Undo, so it happens at once; with guests and the whole event, the panel asks first whether to tell them.
  const remove = () => (guests > 0 && wholeEvent ? setAsking(true) : askDelete(instance, askable ? scope : 'series', 0, onClose));

  // Escape writes what is waiting; with nothing waiting it deselects the event.
  usePanelKeys(root, {
    // In the card one Escape writes what waits and closes it (the sheet's second Escape is the card's first: the sheet closes with Frameer's own Escape).
    onEscape: () => {
      if (card) void flush();
      if (card || !waiting) onClose();
      else void flush();
    },
    onSubmit: () => void flush(),
  });
  // Enter in a single-line field writes what is waiting.
  const onKeyDown = (event: KeyboardEvent) => {
    const target = event.target;
    if (event.key !== 'Enter' || event.metaKey || event.ctrlKey || event.shiftKey || !(target instanceof HTMLInputElement) || target.type === 'checkbox') return;
    event.preventDefault();
    flush();
  };

  const today = nowIn(tz).date;
  const repeatWords = object?.master.rrule ? describeRepeat(object.master.rrule) : '';
  // A repeat can be changed for the series and for this and following, not for one occurrence, and not for the care plan's own events.
  const canRepeat = writable && !handoff && instance.plan == null;
  // The weekday and the nth weekday of a rule come from the series' first day when the whole series changes, else from the occurrence.
  const masterStart = object?.master.start;
  const repeatDay = askable && scope === 'series' && masterStart ? ('dateTime' in masterStart ? masterStart.dateTime.slice(0, 10) : masterStart.date) : draft.day;
  const forNames = forLine(instance, people, collection);

  // Free and busy and the car look at the event where the panel has it now: the draft while it can be changed.
  // What the panel shows is the draft: a time just removed makes the event all-day before the write comes back.
  const timed = writable ? draft.start !== '' : !instance.allDay;
  const day = writable ? draft.day : dayOf(instance.start);
  const from = writable && timed ? toMinutes(draft.start) : minutesOf(instance.start);
  const to = writable && timed ? (draft.endDay > draft.day ? 1440 : toMinutes(draft.end)) : dayOf(instance.end) > day ? 1440 : minutesOf(instance.end);
  const planning = usePlanningDay(day);
  const needsCar = writable ? draft.car : instance.car;
  const carUses = needsCar ? carUsesOn(planning.instances, day, from, to, instance.key) : [];
  const forIds = writable ? draft.forIds : instance.for;
  const who = forIds.length > 0 ? forIds : collection?.owner ? [collection.owner] : [];
  // The call's address follows the fields as they are typed; before the object has come, the instance's own.
  // A link just added or removed shows before the server's answer comes.
  const pending = writable && object !== undefined && (draft.conference ?? '') !== (object.master.conference ?? '');
  const video = videoLink({ conference: pending ? draft.conference : object ? object.conference : instance.video, url: object?.master.url, location: writable ? draft.place : instance.location, description: draft.notes });

  // A drop-off, a chore or an errand is for the family: For and the car are asked there, and wherever they are already set.
  const familyFields = collection?.family === true || (writable ? draft.forIds.length > 0 || draft.car : instance.for.length > 0 || instance.car);
  const showAs = writable ? (
    <PropertyRow line="calendar" tone="grey" label="Show as">
      <div role="group" aria-label="Show as" className="inline-flex rounded-xl bg-[var(--paper-3)] p-[3px]">
        {(['opaque', 'transparent'] as const).map((value) => (
          <button key={value} type="button" aria-pressed={(draft.transp ?? instance.transp) === value} onClick={() => choose({ transp: value })} className={`h-[30px] rounded-[9px] px-3 text-[13px] font-medium outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] ${(draft.transp ?? instance.transp) === value ? 'bg-[var(--paper)] text-[var(--ink)] shadow-[var(--shadow-pill)]' : 'text-[var(--ink-2)]'}`}>
            {value === 'opaque' ? 'Busy' : 'Free'}
          </button>
        ))}
      </div>
    </PropertyRow>
  ) : null;

  // An event in another zone than the household's says so where the time is: the range in both clocks, and the Zone row, outside "More".
  const away = timed && (draft.zone ?? tz) !== tz;
  const zoneRow = timed ? (
    <PropertyRow line="globe" tone="grey" label="Time zone" className="items-start">
      <div className="flex min-w-0 flex-col gap-1" data-testid="zone-row">
        {canRepeat && repeatWords === '' ? (
          <ZoneField label="Time zone" value={draft.zone ?? tz} onPick={(zone) => choose(withZone(draft, zone === '' ? tz : zone, tz))} />
        ) : (
          <span>{zoneName(draft.zone ?? tz)}</span>
        )}
        {away ? null : <span className="text-[12.5px] text-[var(--ink-2)]">{zoneWords(draft.day, draft.start, tz, draft.zone ?? tz) ?? `Same as the household, ${zoneName(tz)}`}</span>}
      </div>
    </PropertyRow>
  ) : null;

  // Free and busy is known only for the household's own people: a guest with a household address shows it as the For people do; for anyone else, one quiet line and no invented data.
  const guestList = object?.master.attendees ?? [];
  const isMember = (p: Person, g: { email: string }) => p.email !== '' && g.email.toLowerCase() === p.email.toLowerCase();
  const memberGuests = people.filter((p) => guestList.some((g) => isMember(p, g)));
  const hasOutside = guestList.some((g) => !people.some((p) => isMember(p, g)));
  const guestBusy = timed && to > from && !handoff ? (
    <>
      {memberGuests.length > 0 ? <FreeBusy day={day} from={from} to={to} who={memberGuests.map((p) => p.id)} people={people} instances={planning.instances} collections={planning.collections} exclude={instance.key} /> : null}
      {hasOutside ? <p data-testid="guest-busy-note" className="px-1 text-[12.5px] text-[var(--ink-2)]">Free/busy is known only for people in your household</p> : null}
    </>
  ) : null;

  const askingNode = asking ? (
    <div role="group" aria-label={`Tell the ${guests} ${guests === 1 ? 'person' : 'people'}?`} className="flex min-w-0 flex-col gap-2 px-1 pb-1" data-testid="tell-guests">
      <p className="text-[13px] text-[var(--ink)]">Tell the {guests} {guests === 1 ? 'person' : 'people'} it is cancelled?</p>
      <div className="flex flex-wrap items-center gap-2">
        <button type="button" onClick={() => removeNow()} className="h-9 rounded-full bg-[var(--coral-strong)] px-4 text-[13px] font-semibold text-white outline-none hover:opacity-90 focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]">
          Tell them and delete
        </button>
        <button type="button" onClick={() => removeNow(true)} className="h-9 rounded-full border border-[var(--line-2)] px-4 text-[13px] text-[var(--ink)] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]">
          Delete without telling
        </button>
        <button type="button" onClick={() => setAsking(false)} className="h-9 rounded-full px-3 text-[13px] text-[var(--ink-2)] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]">
          Keep the event
        </button>
      </div>
    </div>
  ) : undefined;
  const deleteLabel = askable ? (EDIT_SCOPES.find((o) => o.value === scope)?.delete ?? 'Delete event') : 'Delete event';

  if (slim && card) {
    const forWords = familyFields ? (people.filter((p) => draft.forIds.includes(p.id)).map((p) => p.name).join(', ') || forNames) : '';
    return (
      <div ref={root} onKeyDown={onKeyDown} className="flex flex-1 flex-col" data-testid="event-panel">
        <CardBody
          draft={draft}
          tz={tz}
          timed={timed}
          guests={object?.master.attendees ?? []}
          type={type}
          flush={() => void flush()}
          status={status}
          offline={offline}
          problem={problem}
          onSave={() => void flush()}
          deleteLabel={deleteLabel}
          onDelete={remove}
          onDuplicate={instance.plan == null ? () => void duplicateEvent(instance) : undefined}
          onMore={() => card.onMore(scope)}
          moreHint={[repeatWords, (draft.travel ?? 0) > 0 ? leaveWords(draft.start, draft.travel) : ''].filter((part) => part !== '').join(' · ') || 'Notes, reminders, repeat, car'}
          asking={askingNode}
          forNames={forWords}
          origin={<OriginLine origin={originOf(instance, collection, people)} slim />}
          top={
            <>
              {writable && askable ? (
                <div role="group" aria-label="Changes apply to" className="flex flex-wrap gap-1 px-2 pb-1">
                  {EDIT_SCOPES.map((option) => (
                    <button key={option.value} type="button" aria-pressed={scope === option.value} onClick={() => setScope(option.value)} className="h-7 rounded-full border border-[var(--line)] px-2.5 text-[12px] text-[var(--ink-2)] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] aria-pressed:border-[var(--coral-line)] aria-pressed:bg-[var(--coral-fill)] aria-pressed:text-[var(--ink)]">
                      {option.label}
                    </button>
                  ))}
                </div>
              ) : null}
              {changedElsewhere ? (
                <div role="status" className="mx-2 rounded-[14px] bg-[var(--hue-orange-fill)] px-3 py-2.5 text-[13px] text-[var(--hue-orange-ink)]">
                  <b className="font-semibold">Changed elsewhere.</b> This is the latest version; your change was not saved.
                </div>
              ) : null}
            </>
          }
          whenEditor={
            <PropertyGrid>
              <WhenRows
                value={{ ...draft, endDay: timed ? draft.endDay : addDays(draft.endDay, -1) }}
                today={today}
                onChange={(change) => choose(timed ? change : { ...change, ...(change.endDay ? { endDay: addDays(change.endDay, 1) } : {}) })}
                onRemoveTime={() => choose(timesOf(withoutTime(draft)))}
                onAddTime={() => choose(timesOf(withTime(draft, nowIn(tz).minutes)))}
              />
              {zoneRow}
            </PropertyGrid>
          }
          forEditor={
            <PropertyGrid>
              <PropertyRow tone="grey" label="For">
                <PersonToggles people={forChoices(people, draft.forIds)} selected={draft.forIds} onToggle={(id) => choose({ forIds: draft.forIds.includes(id) ? draft.forIds.filter((p) => p !== id) : [...draft.forIds, id] })} />
              </PropertyRow>
            </PropertyGrid>
          }
          guestsEditor={<GuestSection objectId={instance.object} guests={object?.master.attendees ?? []} writable busy={guestBusy} />}
          hasCall={video !== null}
          callLine={
            video ? (
              <div className="flex flex-wrap items-center gap-1.5">
                <JoinButton link={video} />
                {(draft.conference ?? '') !== '' ? (
                  <button type="button" onClick={() => choose({ conference: '' })} className="h-8 rounded-full px-2.5 text-[13px] text-[var(--ink-2)] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]">
                    Remove link
                  </button>
                ) : null}
              </div>
            ) : null
          }
          callEditor={<PropertyGrid><VideoCallRow link={null} added="" writable startOpen onChange={(conference) => choose({ conference })} /></PropertyGrid>}
        />
      </div>
    );
  }

  return (
    <div ref={root} onKeyDown={onKeyDown} className="flex flex-1 flex-col" data-testid="event-panel">
      <div className="flex flex-col gap-5 px-5 pb-6 pt-4 max-sm:px-3">
        {writable && askable && !handoff ? (
          <div role="group" aria-label="Changes apply to" className="flex flex-wrap gap-1">
            {EDIT_SCOPES.map((option) => (
              <button key={option.value} type="button" aria-pressed={scope === option.value} onClick={() => setScope(option.value)} className={`h-[30px] px-3 text-[12.5px] rounded-full font-medium outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] ${scope === option.value ? 'bg-[var(--active)] text-[var(--ink)]' : 'border border-[var(--line-2)] text-[var(--ink-2)] hover:bg-[var(--hover)]'}`}>
                {option.label}
              </button>
            ))}
          </div>
        ) : null}
        {changedElsewhere ? (
          <div role="status" className="rounded-[14px] bg-[var(--hue-orange-fill)] px-3 py-2.5 text-[13px] text-[var(--hue-orange-ink)]">
            <b className="font-semibold">Changed elsewhere.</b> This is the latest version; your change was not saved.
          </div>
        ) : null}
        {writable && !handoff ? (
          <TitleField value={draft.title} onChange={(title) => type({ title })} onBlur={() => void flush()} onEnter={() => void flush()} />
        ) : (
          <h3 className="text-2xl font-bold leading-[1.2] tracking-[-0.02em] text-[var(--ink)] [overflow-wrap:break-word]">{instance.summary}</h3>
        )}

        <OriginLine origin={originOf(instance, collection, people)} />

        {handoff ? (
          <HandoffFields instance={instance} people={people} draft={draft} choose={choose} planning={planning} />
        ) : writable ? (
          <>
          <PropertyGrid>
            <WhenRows
              value={{ ...draft, endDay: timed ? draft.endDay : addDays(draft.endDay, -1) }}
              today={today}
              onChange={(change) => choose(timed ? change : { ...change, ...(change.endDay ? { endDay: addDays(change.endDay, 1) } : {}) })}
              onRemoveTime={() => choose(timesOf(withoutTime(draft)))}
              onAddTime={() => choose(timesOf(withTime(draft, nowIn(tz).minutes)))}
            />
            {timed ? null : showAs}
          </PropertyGrid>
          {away ? (
            <p data-testid="zone-range" className="-mt-1 text-[13px] text-[var(--ink-2)]">{zoneRangeWords(draft.day, draft.start, draft.endDay, draft.end, tz, draft.zone ?? tz)}</p>
          ) : null}
          {away ? <PropertyGrid>{zoneRow}</PropertyGrid> : null}
          </>
        ) : (
          <p className="text-[13px] text-[var(--ink-2)]">
            {whenWords(instance)}
            {repeatWords ? ` · ${repeatWords}` : ''}
            {leaveWords(clock(instance.start), instance.travel ?? 0) ? ` · ${leaveWords(clock(instance.start), instance.travel ?? 0)}` : ''}
          </p>
        )}

        {handoff || (!writable && forNames === '') || (writable && !familyFields) ? null : (
          <PropertyGrid>
            <PropertyRow tone="grey" label="For">
              {writable ? (
                <PersonToggles people={forChoices(people, draft.forIds)} selected={draft.forIds} onToggle={(id) => choose({ forIds: draft.forIds.includes(id) ? draft.forIds.filter((p) => p !== id) : [...draft.forIds, id] })} />
              ) : (
                <span>{forNames}</span>
              )}
            </PropertyRow>
          </PropertyGrid>
        )}

        {handoff || (!video && !writable) ? null : (
          <PropertyGrid>
            <VideoCallRow link={video} added={writable ? (draft.conference ?? '') : ''} writable={writable} onChange={(conference) => choose({ conference })} />
          </PropertyGrid>
        )}

        <GuestSection objectId={instance.object} guests={object?.master.attendees ?? []} writable={writable} busy={guestBusy} />

        <PropertyGrid>
          {writable && !handoff ? (
            <PropertyRow line="places" tone="grey" label="Place">
              <div className="flex min-w-0 flex-col gap-1">
                <input value={draft.place} onChange={(event) => type({ place: event.target.value })} onBlur={() => void flush()} aria-label="Place" placeholder="Add a place" className={`${FIELD} w-full`} />
                <PlaceLink place={draft.place} />
              </div>
            </PropertyRow>
          ) : instance.location ? (
            <PropertyRow line="places" tone="grey" label="Place">
              <PlaceLink place={instance.location} always />
            </PropertyRow>
          ) : null}
          {writable ? (
            <PropertyRow line="text" tone="grey" label="Notes" className="items-start">
              <div className="flex min-w-0 flex-col gap-1">
                <textarea value={draft.notes} onChange={(event) => type({ notes: event.target.value })} onBlur={() => void flush()} rows={3} aria-label="Notes" placeholder="Add notes" className={`${FIELD} h-auto min-h-[72px] w-full resize-y py-2 leading-snug`} />
                <NoteLinks notes={draft.notes} />
              </div>
            </PropertyRow>
          ) : draft.notes ? (
            <PropertyRow line="text" tone="grey" label="Notes" className="items-start">
              <LinkedText text={draft.notes} look="notes" testId="notes-text" />
            </PropertyRow>
          ) : null}
          {writable && !handoff ? (
            <PropertyRow line="bell" tone="grey" label="Reminders" className="items-start">
              {canRepeat && askable && scope === 'occurrence' ? (
                <span data-testid="reminder-words">
                  {instance.reminders.length > 0 ? instance.reminders.map((at) => reminderLabel(at, tz)).join(', ') : 'None'}
                  <span className="block text-[12.5px] text-[var(--ink-2)]">Choose This and following or All events to change them.</span>
                </span>
              ) : (
                <ReminderField value={draft.reminders} onChange={(reminders) => choose({ reminders })} allDay={!timed} preferred={(timed ? collection?.alarmTimed : collection?.alarmDay) ?? ''} />
              )}
            </PropertyRow>
          ) : instance.reminders.length > 0 ? (
            <PropertyRow line="bell" tone="grey" label="Reminders">
              <ul aria-label="Reminders" className="flex flex-col gap-1">
                {instance.reminders.map((at) => (
                  <li key={at}>{reminderLabel(at, tz)}</li>
                ))}
              </ul>
            </PropertyRow>
          ) : null}
          {((writable && !handoff && familyFields) || instance.car) ? (
            <PropertyRow tone="grey" label="Car">
              <label className="flex items-center gap-2">
                <input type="checkbox" checked={writable ? draft.car : instance.car} disabled={!writable} onChange={(event) => choose({ car: event.target.checked })} className="h-4 w-4 accent-[var(--coral-strong)]" />
                {NEEDS_THE_CAR}
              </label>
            </PropertyRow>
          ) : null}
        </PropertyGrid>
        <CarClashNote uses={carUses} people={people} />

        {writable && !handoff ? (
          <MoreSection openWhen={grown} summary={[repeatWords, (draft.travel ?? 0) > 0 ? leaveWords(draft.start, draft.travel) : '', ''].filter((part) => part !== '').join(' · ')}>
            <PropertyGrid>
              {timed && !away ? zoneRow : null}
              {timed ? (
                <PropertyRow line="car" tone="grey" label="Travel">
                  <TravelField value={draft.travel} start={draft.start} onChange={(travel) => choose({ travel })} />
                </PropertyRow>
              ) : null}
              {canRepeat || repeatWords ? (
                <PropertyRow line="upcoming" tone="grey" label="Repeat" className="items-start">
                  {canRepeat && !(askable && scope === 'occurrence') ? (
                    <RepeatField value={draft.rrule} onChange={(rrule) => choose({ rrule })} day={repeatDay} allDay={!timed} tzid={editContext(object, tz, 'series').tzid} today={today} />
                  ) : (
                    <span data-testid="repeat-words">
                      {repeatWords}
                      {canRepeat && askable ? <span className="block text-[12.5px] text-[var(--ink-2)]">Choose This and following or All events to change it.</span> : null}
                    </span>
                  )}
                </PropertyRow>
              ) : null}
              {timed ? showAs : null}
            </PropertyGrid>
            {timed && to > from ? <FreeBusy day={day} from={from} to={to} who={who} people={people} instances={planning.instances} collections={planning.collections} exclude={instance.key} /> : null}
            {timed && to > from ? <FindTime day={day} who={who} people={people} tz={tz} minutes={to - from} onPick={(picked, start, end) => choose({ day: picked, endDay: picked, start: hhmm(start), end: hhmm(end) })} /> : null}
          </MoreSection>
        ) : null}
      </div>
      {writable ? (
        <SaveFooter
          status={status}
          offline={offline}
          problem={problem}
          onSave={() => void flush()}
          deleteLabel={deleteLabel}
          onDelete={remove}
          onDuplicate={instance.plan == null ? () => void duplicateEvent(instance) : undefined}
          asking={askingNode}
        />
      ) : null}
    </div>
  );
}
