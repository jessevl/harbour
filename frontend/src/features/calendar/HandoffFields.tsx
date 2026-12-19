/**
 * @file HandoffFields.tsx
 * @description The event panel's fields for a drop-off or pick-up of the care plan, for an adult: its times that day (a change touches only that occurrence; the day is fixed), who does it (one adult, or a contact of the Family book, who is asked by e-mail and gets it when they say yes; until then the panel says it is asked; "Someone else" chooses another card of the book, and a contact with no e-mail address is not mailed, which the panel says), that person's free and busy around it, and a note when the time is outside the place's opening hours. Nothing is blocked.
 * Used by: EventPanel.
 */
import { useState } from 'react';
import { TimeField, moveRangeEnd, moveRangeStart } from '@frameer/components/ui/date';
import { PropertyGrid, PropertyRow } from '@frameer/components/ui/PropertyRow';
import type { CalCollection, Instance } from '@/api/davTypes';
import type { Person } from '@/api/types';
import { askHandoff } from '@/api/helperApi';
import type { CareContact } from '@/api/careApi';
import { careContactPerson, notMailedWords } from '@/lib/careContacts';
import { useHouseholdStore } from '@/stores/householdStore';
import { ContactPicker } from '@/ui/ContactPicker';
import { weekStart } from '@/lib/calendarDates';
import { handoffPeople, hoursNote, isAsked } from '@/lib/handoffEvent';
import { useCareStore } from '@/stores/careStore';
import { useCalendarStore } from '@/stores/calendarStore';
import { FreeBusy } from './FreeBusy';

interface Draft {
  day: string;
  start: string;
  end: string;
  forIds: string[];
}

interface Props {
  instance: Instance;
  people: readonly Person[];
  draft: Draft;
  choose: (patch: Partial<Draft>) => void;
  planning: { instances: readonly Instance[]; collections: readonly CalCollection[] };
}

const toMinutes = (value: string) => Number(value.slice(0, 2)) * 60 + Number(value.slice(3, 5));

export function HandoffFields({ instance, people, draft, choose, planning }: Props) {
  const legs = instance.plan?.legs ?? [];
  const first = useCalendarStore((s) => s.firstDay);
  const careDay = useCareStore((s) => s.weeks[weekStart(draft.day, first)]?.days.find((d) => d.date === draft.day));
  const place = useCareStore((s) => s.places.find((p) => p.name === instance.location));
  const [asking, setAsking] = useState<string | null>(null);
  const [failed, setFailed] = useState(false);
  const [choosing, setChoosing] = useState(false);
  // The contact just chosen from the Family book, until the household's list carries them.
  const [chosen, setChosen] = useState<Person | null>(null);
  const asked = asking !== null || isAsked(careDay, legs);
  const from = toMinutes(draft.start);
  const to = toMinutes(draft.end);
  const note = hoursNote(place, draft.day, from, to);
  const range = { from: draft.start, to: draft.end };
  const change = (next: { from: string | null; to: string | null }) => next.from && next.to && choose({ start: next.from, end: next.to });
  const askedPerson = people.find((p) => p.id === asking) ?? (chosen?.id === asking ? chosen : undefined);
  const askedName = askedPerson?.name;

  const pick = (person: Person) => {
    setFailed(false);
    if (person.role === 'contact') {
      setAsking(person.id);
      askHandoff([person.id], legs)
        .then(() => useCareStore.getState().refresh())
        .catch(() => {
          setAsking(null);
          setFailed(true);
        });
      return;
    }
    choose({ forIds: [person.id] });
  };

  return (
    <>
      <PropertyGrid>
        <PropertyRow
          tone="grey"
          label="Time"
          testId="prop-time"
          second={<TimeField label="To" hideLabel value={draft.end} from={draft.start} min={draft.start} onChange={(next) => change(moveRangeEnd(range, next))} className="w-full" />}
        >
          <TimeField label="From" hideLabel value={draft.start} onChange={(next) => change(moveRangeStart(range, next))} className="w-full" />
        </PropertyRow>
      </PropertyGrid>
      <p className="-mt-3.5 text-[12.5px] text-[var(--ink-2)]">Changes go to this day only.</p>
      {note ? (
        <p role="note" data-testid="handoff-hours-note" className="rounded-[12px] bg-[var(--paper-3)] px-3 py-2 text-[13px] text-[var(--ink)]">
          {note}
        </p>
      ) : null}

      <PropertyGrid>
        <PropertyRow tone="grey" label="Who does it" className="items-start">
          <div role="group" aria-label="Who does it" className="flex min-w-0 flex-col gap-1.5">
            <div className="flex flex-wrap gap-1">
              {handoffPeople(people).map((person) => {
                const on = asking === person.id || (asking === null && draft.forIds.includes(person.id));
                return (
                  <button key={person.id} type="button" aria-pressed={on} onClick={() => pick(person)} className={`h-[30px] rounded-full px-3 text-[12.5px] font-medium outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] ${on ? 'bg-[var(--active)] text-[var(--ink)]' : 'border border-[var(--line-2)] text-[var(--ink-2)] hover:bg-[var(--hover)]'}`}>
                    {person.role === 'contact' ? `Ask ${person.name}` : person.name}
                  </button>
                );
              })}
              {choosing ? null : (
                <button type="button" onClick={() => setChoosing(true)} className="h-[30px] rounded-full border border-dashed border-[var(--line-2)] px-3 text-[12.5px] font-medium text-[var(--ink-2)] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]">
                  Someone else…
                </button>
              )}
            </div>
            {choosing ? (
              <ContactPicker
                exclude={handoffPeople(people).map((p) => p.id)}
                onClose={() => setChoosing(false)}
                onPick={(contact: CareContact) => {
                  setChoosing(false);
                  useHouseholdStore.getState().addCarer(contact);
                  const person = careContactPerson(contact);
                  setChosen(person);
                  pick(person);
                }}
              />
            ) : null}
            {asked ? (
              <p role="status" data-testid="handoff-asked" className="text-[13px] text-[var(--ink)]">
                {askedName ? `Asked ${askedName}` : 'Asked'}, waiting for an answer.
              </p>
            ) : null}
            {askedPerson && notMailedWords(askedPerson) ? (
              <p role="note" data-testid="handoff-not-mailed" className="text-[13px] text-[var(--ink-2)]">
                {notMailedWords(askedPerson)}
              </p>
            ) : null}
            {failed ? (
              <p role="alert" className="text-[13px] text-[var(--hue-red-ink)]">
                The ask was not sent. Try again.
              </p>
            ) : null}
          </div>
        </PropertyRow>
      </PropertyGrid>

      {to > from && draft.forIds.length > 0 ? <FreeBusy day={draft.day} from={from} to={to} who={draft.forIds} people={people} instances={planning.instances} collections={planning.collections} exclude={instance.key} /> : null}
    </>
  );
}
