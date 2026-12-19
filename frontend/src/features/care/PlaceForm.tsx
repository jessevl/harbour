/**
 * @file PlaceForm.tsx
 * @description The place editor: a form (in the side panel on desktop, a sheet on a phone) to add a place or change one. Name and kind, the children who go there, opening hours (they fill Add care's times), where its closed days come from (the term calendar, another place's, days entered by hand), the pick-up note, the mail address, the group and its leader, and extra days with their price in words. Saving goes through the care store and the plan and the Family pane show it at once; deleting asks first and says so when rules still use the place.
 * Used by: the plan page and the place cards.
 */
import { useState } from 'react';
import { TimeRangeFields } from '@frameer/components/ui/date';
import Toggle from '@frameer/components/ui/Toggle';
import { Select } from '@frameer/components';
import { ClientResponseError } from 'pocketbase';
import { CARE_KIND_BY_ID, PLACE_KINDS, type CareKindId } from '@/generated/careKinds';
import type { CarePlace, PlaceFields } from '@/api/careTypes';
import type { Person } from '@/api/types';
import { RefusedGroup } from '@/ui/care/RefusedGroup';
import { RefusedNote } from '@/ui/RefusedNote';
import { useRefusedField } from '@/ui/useRefusedField';
import { useCareStore } from '@/stores/careStore';
import { CareFormFrame, type FormHost } from '@/ui/care/CareFormFrame';
import { FIELD, PRIMARY, QUIET } from '@/ui/care/careClasses';
import { PersonToggles } from '@/ui/PersonChip';
import { ClosedDaysFields, HoursFields } from './PlaceHoursFields';

interface Props {
  /** The place to change; null adds one. */
  place: CarePlace | null;
  places: readonly CarePlace[];
  kids: readonly Person[];
  onClose: () => void;
  host?: FormHost;
}

/** What a refused field of the place means, in the form's words (the server's names and text never show). */
const PLACE_FIELDS: Readonly<Record<string, string>> = {
  name: 'Give the place a name.',
  hours: 'Check the opening hours: each row needs weekdays and a start before its end.',
  'closed.days': 'Check the closed days: each needs a first and a last day, in order.',
  'closed.calendar': 'Choose a calendar for the closed days.',
  children: 'Choose the children who go here.',
};

const EMPTY: PlaceFields = {
  name: '',
  kind: 'school',
  children: [],
  hours: [{ weekdays: [1, 2, 3, 4, 5], from: '08:30', to: '15:00' }],
  closed: { calendar: '', termCalendar: false, like: '', days: [] },
  site: '',
  collectsFrom: '',
  group: '',
  leader: '',
  pickupNote: '',
  mail: '',
  invoicesTo: '',
  extraDays: null,
};

function fieldsOf(place: CarePlace | null): PlaceFields {
  if (!place) return EMPTY;
  return { name: place.name, kind: place.kind, children: place.children, hours: place.hours, closed: place.closed, site: place.site, collectsFrom: place.collectsFrom, group: place.group, leader: place.leader, pickupNote: place.pickupNote, mail: place.mail, invoicesTo: place.invoicesTo, extraDays: place.extraDays };
}

function Labelled({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <label className="flex flex-col gap-1.5 text-[13px] text-[var(--ink-2)]">
      {label}
      {children}
    </label>
  );
}

export function PlaceForm({ place, places, kids, onClose, host }: Props) {
  const [f, setF] = useState<PlaceFields>(() => fieldsOf(place));
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const refused = useRefusedField(PLACE_FIELDS, { words: { kind: 'Choose what kind of place it is.' } });
  const [confirmDelete, setConfirmDelete] = useState(false);
  const set = (patch: Partial<PlaceFields>) => setF((current) => ({ ...current, ...patch }));
  const others = places.filter((p) => p.id !== place?.id);

  const run = async (action: () => Promise<void>, failure: string) => {
    setBusy(true);
    setError('');
    try {
      await action();
      onClose();
    } catch (caught) {
      setError(caught instanceof ClientResponseError && caught.status === 409 ? 'Rules still use this place, so it cannot be deleted.' : (refused.fail(caught, failure) ?? ''));
      setBusy(false);
    }
  };

  const valid = f.name.trim() !== '' && f.hours.every((h) => h.weekdays.length > 0 && h.from !== '' && h.to !== '' && h.from < h.to) && f.closed.days.every((d) => d.from !== '' && d.to !== '');

  return (
    <CareFormFrame onClose={onClose} title={place ? `Change ${place.name}` : 'Add a place'} size="lg" host={host}>
      <form
        className="flex max-h-[70vh] flex-col gap-4 overflow-y-auto px-0.5 pb-1"
        onSubmit={(event) => {
          event.preventDefault();
          if (valid) void run(() => useCareStore.getState().savePlace(place?.id ?? null, { ...f, name: f.name.trim() }), 'Could not save the place.');
        }}
      >
        <div className="grid gap-3 sm:grid-cols-2">
          <Labelled label="Name">
            <input {...refused.mark('name')} autoFocus value={f.name} onChange={(event) => set({ name: event.target.value })} maxLength={100} placeholder="De Rozenhoek" className={FIELD} />
          </Labelled>
          <RefusedNote text={refused.said('name')} />
          <Labelled label="Kind">
            <Select
              aria-label="Kind"
              fullWidth
              value={f.kind}
              onChange={(value) => set({ kind: PLACE_KINDS.find((k) => k === value) ?? f.kind })}
              options={PLACE_KINDS.map((k: CareKindId) => ({ value: k, label: CARE_KIND_BY_ID[k].label }))}
            />
          </Labelled>
        </div>
        <RefusedGroup refused={refused} names={['children']} label="Children who go here" className="flex items-center gap-3 text-[13px] text-[var(--ink-2)]">
          <span>Children</span>
          <PersonToggles people={kids} selected={f.children} onToggle={(id) => set({ children: f.children.includes(id) ? f.children.filter((c) => c !== id) : [...f.children, id] })} label="Children who go here" />
        </RefusedGroup>
        <RefusedGroup refused={refused} names={['hours']} label="Opening hours">
          <HoursFields hours={f.hours} onChange={(hours) => set({ hours })} />
        </RefusedGroup>
        <div className="flex flex-col gap-2.5">
          <div className="flex items-center gap-3 text-[13.5px] text-[var(--ink)]">
            <Toggle checked={f.closed.termCalendar} onChange={(termCalendar) => set({ closed: { ...f.closed, termCalendar } })} label="Closed with the term calendar" />
            <span>Closed on the term calendar’s holidays</span>
          </div>
          <Labelled label="Same closed days as">
            <Select aria-label="Same closed days as" fullWidth value={f.closed.like} onChange={(like) => set({ closed: { ...f.closed, like } })} options={[{ value: '', label: 'No other place' }, ...others.map((p) => ({ value: p.id, label: p.name }))]} />
          </Labelled>
          <RefusedGroup refused={refused} names={['closed.days', 'closed.calendar']} label="Closed days">
            <ClosedDaysFields days={f.closed.days} onChange={(days) => set({ closed: { ...f.closed, days } })} />
          </RefusedGroup>
        </div>
        <div className="grid gap-3 sm:grid-cols-2">
          <Labelled label="Pick-up note">
            <input value={f.pickupNote} onChange={(event) => set({ pickupNote: event.target.value })} placeholder="the side gate" className={FIELD} />
          </Labelled>
          <Labelled label="Mail address">
            <input type="email" value={f.mail} onChange={(event) => set({ mail: event.target.value })} placeholder="office@example.org" className={FIELD} />
          </Labelled>
          <Labelled label="Group">
            <input value={f.group} onChange={(event) => set({ group: event.target.value })} className={FIELD} />
          </Labelled>
          <Labelled label="Group leader">
            <input value={f.leader} onChange={(event) => set({ leader: event.target.value })} className={FIELD} />
          </Labelled>
          <Labelled label="Sits in">
            <Select aria-label="Sits in" fullWidth value={f.site} onChange={(site) => set({ site })} options={[{ value: '', label: 'Nowhere else' }, ...others.map((p) => ({ value: p.id, label: p.name }))]} />
          </Labelled>
          <Labelled label="Collects children from">
            <Select aria-label="Collects children from" fullWidth value={f.collectsFrom} onChange={(collectsFrom) => set({ collectsFrom })} options={[{ value: '', label: 'Nobody; parents bring them' }, ...others.map((p) => ({ value: p.id, label: p.name }))]} />
          </Labelled>
        </div>
        <div className="flex flex-col gap-2.5">
          <div className="flex items-center gap-3 text-[13.5px] text-[var(--ink)]">
            <Toggle checked={f.extraDays !== null} onChange={(on) => set({ extraDays: on ? { from: '08:00', to: '18:00', price: '' } : null })} label="Offers extra days" />
            <span>Offers extra days</span>
          </div>
          {f.extraDays ? (
            <div className="flex flex-wrap items-center gap-2">
              <TimeRangeFields from={f.extraDays.from || null} to={f.extraDays.to || null} hideLabels labels={{ from: 'Extra days from', to: 'Extra days to' }} onChange={(range) => f.extraDays && set({ extraDays: { ...f.extraDays, from: range.from ?? f.extraDays.from, to: range.to ?? f.extraDays.to } })} />
              <input aria-label="Price" placeholder="€62.50 a day" value={f.extraDays.price} onChange={(event) => f.extraDays && set({ extraDays: { ...f.extraDays, price: event.target.value } })} className={`${FIELD} w-40 px-2`} />
            </div>
          ) : null}
        </div>
        {error ? (
          <p role="alert" className="text-[13px] text-[var(--ink)]">
            {error}
          </p>
        ) : null}
        <div className="flex items-center gap-2 pt-1">
          {place ? (
            confirmDelete ? (
              <>
                <span className="text-[13px] text-[var(--ink)]">Delete {place.name}?</span>
                <button type="button" disabled={busy} onClick={() => void run(() => useCareStore.getState().removePlace(place.id), 'Could not delete the place.')} className={QUIET}>
                  Yes, delete
                </button>
                <button type="button" onClick={() => setConfirmDelete(false)} className={QUIET}>
                  Keep it
                </button>
              </>
            ) : (
              <button type="button" onClick={() => setConfirmDelete(true)} className={QUIET}>
                Delete place
              </button>
            )
          ) : null}
          <span className="flex-1" />
          <button type="button" onClick={onClose} className={QUIET}>
            Cancel
          </button>
          <button type="submit" disabled={busy || !valid} className={PRIMARY}>
            {place ? 'Save place' : 'Add place'}
          </button>
        </div>
      </form>
    </CareFormFrame>
  );
}
