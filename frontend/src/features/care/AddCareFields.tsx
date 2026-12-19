/**
 * @file AddCareFields.tsx
 * @description The choices of Add care that are not the half-day grid: For (the children), What kind (the seven kinds of care, from the generated list), Where (a place of that kind, the helpers, or a parent), How often (every week, A and B weeks, just once; the dates; term time only) and the handoffs of each chosen weekday (who drops off and picks up, and when). Each is a labelled control; kinds and children are radio groups.
 * Used by: Add care.
 */
import { useState } from 'react';
import { Select } from '@frameer/components';
import { DateField, TimeField } from '@frameer/components/ui/date';
import Toggle from '@frameer/components/ui/Toggle';
import { AppLink } from '@frameer/shell/AppLink';
import { CARE_KINDS, type CareKindId } from '@/generated/careKinds';
import type { CarePlace } from '@/api/careTypes';
import type { Person } from '@/api/types';
import type { AddCareChoices, HandoffChoice } from '@/lib/addCare';
import { notMailedWords } from '@/lib/careContacts';
import { useToday } from '@/lib/useToday';
import { useHouseholdStore } from '@/stores/householdStore';
import { CareDot } from '@/ui/care/CareDot';
import { ContactPicker } from '@/ui/ContactPicker';
import { PersonAvatar } from '@/ui/PersonAvatar';

const MINUTES = 'h-9 w-[64px] flex-none rounded-[10px] border border-[var(--line-2)] bg-[var(--paper)] px-2 text-sm text-[var(--ink)] outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]';
const KICKER = 'text-[11px] font-semibold uppercase tracking-[0.08em] text-[var(--ink-2)]';
const WEEKDAYS = ['Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday'];
export type Repeat = 'every' | 'ab' | 'once';

export function Label({ children, right }: { children: string; right?: string }) {
  return (
    <div className="flex items-center gap-2">
      <span className={`${KICKER} flex-1`}>{children}</span>
      {right ? <span className="text-[12.5px] text-[var(--ink-2)]">{right}</span> : null}
    </div>
  );
}

export function Kids({ kids, value, onChange }: { kids: readonly Person[]; value: string; onChange: (id: string) => void }) {
  return (
    <div role="radiogroup" aria-label="For" className="flex flex-wrap gap-2">
      {kids.map((kid) => {
        const on = kid.id === value;
        return (
          <button
            key={kid.id}
            type="button"
            role="radio"
            aria-checked={on}
            onClick={() => onChange(kid.id)}
            className={`inline-flex h-[38px] items-center gap-[7px] rounded-full pl-1.5 pr-3.5 text-sm font-medium outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] ${on ? 'bg-[var(--coral-soft)] text-[var(--coral-ink)] shadow-[inset_0_0_0_1.5px_var(--coral-line)]' : 'text-[var(--ink)] shadow-[inset_0_0_0_1px_var(--line-2)]'}`}
          >
            <PersonAvatar initial={kid.initial} hue={kid.hue} size={28} />
            {kid.name}
          </button>
        );
      })}
    </div>
  );
}

export function Kinds({ value, onChange, words }: { value: CareKindId; onChange: (kind: CareKindId) => void; words: (kind: CareKindId) => string }) {
  return (
    <div role="radiogroup" aria-label="What kind" className="grid grid-cols-4 gap-1.5 md:grid-cols-7">
      {CARE_KINDS.map((kind) => {
        const on = kind.id === value;
        return (
          <button
            key={kind.id}
            type="button"
            role="radio"
            aria-checked={on}
            onClick={() => onChange(kind.id)}
            className={`flex flex-col items-start gap-2 rounded-[14px] p-2.5 text-left outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] ${on ? 'bg-[var(--coral-soft)] shadow-[inset_0_0_0_1.5px_var(--coral-line)]' : 'shadow-[inset_0_0_0_1px_var(--line-2)]'}`}
          >
            <CareDot kind={kind.id} size={30} />
            <span className="text-[13px] font-semibold leading-tight text-[var(--ink)]">{words(kind.id)}</span>
          </button>
        );
      })}
    </div>
  );
}

interface WhereProps {
  kind: CareKindId;
  place: string;
  people: readonly string[];
  places: readonly CarePlace[];
  helpers: readonly Person[];
  adults: readonly Person[];
  onPlace: (id: string) => void;
  onPeople: (ids: string[]) => void;
}

export function Where({ kind, place, people, places, helpers, adults, onPlace, onPeople }: WhereProps) {
  const at = CARE_KINDS.find((k) => k.id === kind)?.at;
  if (at === 'place') {
    const options = places.filter((p) => p.kind === kind);
    return options.length === 0 ? (
      <p className="text-[13px] text-[var(--ink-2)]">
        No place of this kind yet.{' '}
        <AppLink href="/care" className="text-[var(--coral-ink)] underline">
          New place
        </AppLink>
      </p>
    ) : (
      <div className="max-w-[420px]">
        <Select aria-label="Where" fullWidth value={place} onChange={onPlace} options={options.map((p) => ({ value: p.id, label: p.name }))} />
      </div>
    );
  }
  if (at === 'helpers') {
    return <ContactChoice people={people} helpers={helpers} onPeople={onPeople} />;
  }
  return (
    <div className="max-w-[260px]">
      <Select aria-label="Which parent" fullWidth value={people[0] ?? ''} onChange={(id) => onPeople([id])} options={adults.map((a) => ({ value: a.id, label: a.name }))} />
    </div>
  );
}

/** The contacts of the Family book who can hold the care: those the care already names, and "Someone else…" for another card. A contact with no address is not mailed, which the line says. */
function ContactChoice({ people, helpers, onPeople }: { people: readonly string[]; helpers: readonly Person[]; onPeople: (ids: string[]) => void }) {
  const [choosing, setChoosing] = useState(false);
  const chosen = helpers.filter((h) => people.includes(h.id));
  return (
    <div className="flex min-w-0 flex-col gap-2">
      <div role="group" aria-label="Where" className="flex flex-wrap gap-2">
        {helpers.map((h) => {
          const on = people.includes(h.id);
          return (
            <label key={h.id} className={`inline-flex h-[38px] cursor-pointer items-center gap-2 rounded-full pl-1.5 pr-3.5 text-sm ${on ? 'bg-[var(--coral-soft)] text-[var(--coral-ink)] shadow-[inset_0_0_0_1.5px_var(--coral-line)]' : 'shadow-[inset_0_0_0_1px_var(--line-2)]'}`}>
              <input type="checkbox" className="sr-only" checked={on} onChange={() => onPeople(on ? people.filter((p) => p !== h.id) : [...people, h.id])} />
              <PersonAvatar initial={h.initial} hue={h.hue} size={28} />
              {h.name}
            </label>
          );
        })}
        {choosing ? null : (
          <button type="button" onClick={() => setChoosing(true)} className="h-[38px] rounded-full border border-dashed border-[var(--line-2)] px-3.5 text-sm text-[var(--ink-2)] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]">
            Someone else…
          </button>
        )}
      </div>
      {choosing ? (
        <ContactPicker
          exclude={helpers.map((h) => h.id)}
          onClose={() => setChoosing(false)}
          onPick={(contact) => {
            setChoosing(false);
            useHouseholdStore.getState().addCarer(contact);
            onPeople([...people, contact.id]);
          }}
        />
      ) : null}
      {chosen.flatMap((h) => {
        const words = notMailedWords(h);
        return words ? [<p key={h.id} role="note" className="text-[13px] text-[var(--ink-2)]">{words}</p>] : [];
      })}
    </div>
  );
}

interface HowOftenProps {
  repeat: Repeat;
  start: string;
  end: string;
  termOnly: boolean;
  onRepeat: (r: Repeat) => void;
  onStart: (d: string) => void;
  onEnd: (d: string) => void;
  onTerm: (on: boolean) => void;
  /** Editing a series that is running: "Change from" instead of "First day", and no "Just once". */
  changing?: boolean;
}

export function HowOften({ repeat, start, end, termOnly, onRepeat, onStart, onEnd, onTerm, changing = false }: HowOftenProps) {
  const today = useToday();
  const options: { id: Repeat; label: string }[] = [
    { id: 'every', label: 'Every week' },
    { id: 'ab', label: 'A and B weeks' },
    ...(changing ? [] : [{ id: 'once' as const, label: 'Just once' }]),
  ];
  return (
    <div className="flex flex-wrap items-end gap-x-4 gap-y-2.5">
      <div role="radiogroup" aria-label="Repeat" className="inline-flex gap-0.5 rounded-xl bg-[var(--paper-3)] p-[3px]">
        {options.map((o) => (
          <button
            key={o.id}
            type="button"
            role="radio"
            aria-checked={repeat === o.id}
            onClick={() => onRepeat(o.id)}
            className={`h-[30px] rounded-[9px] px-3 text-[13px] font-medium outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] ${repeat === o.id ? 'bg-[var(--paper)] text-[var(--ink)] shadow-[var(--shadow-pill)]' : 'text-[var(--ink-2)]'}`}
          >
            {o.label}
          </button>
        ))}
      </div>
      <DateField label={changing ? 'Change from' : repeat === 'once' ? 'The day' : 'First day'} value={start || null} today={today} onChange={(day) => day && onStart(day)} className="w-[150px]" />
      {repeat === 'once' ? null : <DateField label="Last day (optional)" value={end || null} today={today} min={start || undefined} clearable onChange={(day) => onEnd(day ?? '')} className="w-[150px]" />}
      <div className="flex h-9 items-center gap-2 text-[13px] text-[var(--ink)]">
        <span aria-hidden="true">Term time only</span>
        <Toggle checked={termOnly} onChange={onTerm} label="Term time only" />
      </div>
    </div>
  );
}

interface HandoffsProps {
  weekdays: readonly number[];
  handoffs: AddCareChoices['handoffs'];
  options: readonly Person[];
  onChange: (weekday: number, patch: Partial<HandoffChoice>) => void;
}

export function Handoffs({ weekdays, handoffs, options, onChange }: HandoffsProps) {
  if (weekdays.length === 0) return <p className="text-[13px] text-[var(--ink-2)]">Choose half days to set who drops off and picks up.</p>;
  const person = (label: string, value: string | null, set: (by: string | null) => void) => (
    <div className="w-[136px] flex-none">
      <Select aria-label={label} fullWidth size="sm" value={value ?? ''} onChange={(id) => set(id === '' ? null : id)} options={[{ value: '', label: 'Who?' }, ...options.map((p) => ({ value: p.id, label: p.name }))]} />
    </div>
  );
  const minutes = (label: string, value: number, set: (m: number) => void) => (
    <span className="flex items-center gap-1 text-xs text-[var(--ink-2)]">
      <input type="number" inputMode="numeric" min={5} max={120} aria-label={label} value={Number.isNaN(value) ? '' : value} onChange={(e) => set(e.target.valueAsNumber)} className={MINUTES} />
      min
    </span>
  );
  const time = (label: string, value: string, set: (t: string) => void) => <TimeField label={label} hideLabel value={value || null} onChange={(t) => t && set(t)} className="w-[112px] flex-none" />;
  return (
    <ul className="flex flex-col divide-y divide-[var(--line)] rounded-2xl shadow-[inset_0_0_0_1px_var(--line)]">
      {weekdays.map((weekday) => {
        const h = handoffs[weekday];
        const day = WEEKDAYS[weekday - 1] ?? '';
        if (!h) return null;
        return (
          <li key={weekday} className="flex flex-wrap items-center gap-x-4 gap-y-1.5 px-3 py-2">
            <span className="w-[78px] text-[13.5px] font-medium">{day}</span>
            <div className="flex items-center gap-2">
              <span className="w-[58px] text-[12.5px] text-[var(--ink-2)]">Drop-off</span>
              {person(`${day} drop-off by`, h.dropBy, (by) => onChange(weekday, { dropBy: by }))}
              {time(`${day} drop-off time`, h.dropTime, (t) => onChange(weekday, { dropTime: t }))}
              {minutes(`${day} drop-off minutes`, h.dropMinutes, (m) => onChange(weekday, { dropMinutes: m }))}
            </div>
            <div className="flex items-center gap-2">
              <span className="w-[58px] text-[12.5px] text-[var(--ink-2)]">Pick-up</span>
              {person(`${day} pick-up by`, h.pickBy, (by) => onChange(weekday, { pickBy: by }))}
              {time(`${day} pick-up time`, h.pickTime, (t) => onChange(weekday, { pickTime: t }))}
              {minutes(`${day} pick-up minutes`, h.pickMinutes, (m) => onChange(weekday, { pickMinutes: m }))}
            </div>
          </li>
        );
      })}
    </ul>
  );
}
