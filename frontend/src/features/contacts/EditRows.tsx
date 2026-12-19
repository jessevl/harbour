/**
 * @file EditRows.tsx
 * @description The pieces of the card editor: a labelled text field, a list of typed rows (phones and e-mail addresses with a kind), address rows, plain text rows (web addresses), "Knows us via" lines and a home's members with their roles. Each takes its rows and says the new rows; the editor owns the form.
 * Used by: CardEditor.
 */
import { Select } from '@frameer/components';
import { LineIcon } from '@frameer/icons/LineIcon';
import { MEMBER_ROLES } from '@/api/contactsTypes';
import type { Card } from '@/api/davTypes';
import type { Person } from '@/api/types';
import { emptyAddress, rowKey, type AddressRow, type EditForm, type TextRow, type TypedRow } from '@/lib/contactsEdit';
import { ROLE_LABELS } from '@/lib/contactsSelect';
import { Kicker } from './parts';
import { FIELD } from './editStyles';

const ICON = 'flex h-8 w-8 max-md:h-11 max-md:w-11 flex-none items-center justify-center rounded-full text-[var(--ink-2)] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]';
const ADD = 'inline-flex h-8 max-md:h-11 w-fit items-center gap-1.5 rounded-full border border-dashed border-[var(--line-2)] px-3 text-[13px] text-[var(--ink)] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]';

export function Field({ label, value, onChange, placeholder, className = '' }: { label: string; value: string; onChange: (value: string) => void; placeholder?: string; className?: string }) {
  return (
    <label className={`flex min-w-0 flex-col gap-1 text-[12.5px] text-[var(--ink-2)] ${className}`}>
      {label}
      <input value={value} placeholder={placeholder} onChange={(event) => onChange(event.target.value)} className={FIELD} />
    </label>
  );
}

function Remove({ label, onClick }: { label: string; onClick: () => void }) {
  return (
    <button type="button" aria-label={label} onClick={onClick} className={ICON}>
      <LineIcon name="trash" size={16} />
    </button>
  );
}

function AddButton({ children, onClick }: { children: string; onClick: () => void }) {
  return (
    <button type="button" onClick={onClick} className={ADD}>
      <LineIcon name="new" size={14} />
      {children}
    </button>
  );
}

/** What the form calls a stored kind; any other kind the card holds is kept as it is. */
/** The kind's select, as tall as the field beside it (a finger's size on a phone). */
const KIND = 'h-9 max-md:h-11 w-28 flex-none rounded-[var(--radius-list)] border border-[var(--line-2)] bg-[var(--paper)] px-2.5 text-[13px] text-[var(--ink)] outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]';

const KINDS: Array<{ value: string; label: string }> = [
  { value: '', label: 'Other' },
  { value: 'cell', label: 'Mobile' },
  { value: 'home', label: 'Home' },
  { value: 'work', label: 'Work' },
];

const kindOf = (types: string[]): string => KINDS.find((k) => k.value !== '' && types.includes(k.value))?.value ?? '';

export function TypedRows({ title, noun, rows, onChange, inputType }: { title: string; noun: string; rows: TypedRow[]; onChange: (rows: TypedRow[]) => void; inputType: 'tel' | 'email' }) {
  const set = (key: string, patch: Partial<TypedRow>) => onChange(rows.map((r) => (r.key === key ? { ...r, ...patch } : r)));
  return (
    <section className="flex flex-col gap-2" aria-label={title}>
      <Kicker>{title}</Kicker>
      {rows.map((r) => (
        <div key={r.key} className="flex items-center gap-2">
          <Select
            aria-label={`Kind of ${noun}`}
            className={KIND}
            value={kindOf(r.types)}
            onChange={(value) => set(r.key, { types: [...r.types.filter((t) => !KINDS.some((k) => k.value === t)), ...(value ? [value] : [])] })}
            options={KINDS}
          />
          <input type={inputType} aria-label={noun} value={r.value} onChange={(event) => set(r.key, { value: event.target.value })} className={FIELD} />
          <Remove label={`Remove ${noun} ${r.value}`.trim()} onClick={() => onChange(rows.filter((x) => x.key !== r.key))} />
        </div>
      ))}
      <AddButton onClick={() => onChange([...rows, { key: rowKey(), base: {}, value: '', types: [] }])}>{`Add ${noun}`}</AddButton>
    </section>
  );
}

export function AddressRows({ rows, onChange }: { rows: AddressRow[]; onChange: (rows: AddressRow[]) => void }) {
  const set = (key: string, patch: Partial<AddressRow>) => onChange(rows.map((r) => (r.key === key ? { ...r, ...patch } : r)));
  return (
    <section className="flex flex-col gap-2" aria-label="Addresses">
      <Kicker>Addresses</Kicker>
      {rows.map((r) => (
        <div key={r.key} className="flex items-start gap-2">
          <div className="grid min-w-0 flex-1 grid-cols-2 gap-2">
            <Field label="Street" value={r.street} onChange={(street) => set(r.key, { street })} className="col-span-2" />
            <Field label="Postcode" value={r.postcode} onChange={(postcode) => set(r.key, { postcode })} />
            <Field label="Town" value={r.locality} onChange={(locality) => set(r.key, { locality })} />
            <Field label="Region" value={r.region} onChange={(region) => set(r.key, { region })} />
            <Field label="Country" value={r.country} onChange={(country) => set(r.key, { country })} />
          </div>
          <Remove label={`Remove address ${r.street}`.trim()} onClick={() => onChange(rows.filter((x) => x.key !== r.key))} />
        </div>
      ))}
      <AddButton onClick={() => onChange([...rows, emptyAddress()])}>Add address</AddButton>
    </section>
  );
}

export function TextRows({ title, noun, rows, onChange }: { title: string; noun: string; rows: TextRow[]; onChange: (rows: TextRow[]) => void }) {
  return (
    <section className="flex flex-col gap-2" aria-label={title}>
      <Kicker>{title}</Kicker>
      {rows.map((r) => (
        <div key={r.key} className="flex items-center gap-2">
          <input aria-label={noun} value={r.value} onChange={(event) => onChange(rows.map((x) => (x.key === r.key ? { ...x, value: event.target.value } : x)))} className={FIELD} />
          <Remove label={`Remove ${noun} ${r.value}`.trim()} onClick={() => onChange(rows.filter((x) => x.key !== r.key))} />
        </div>
      ))}
      <AddButton onClick={() => onChange([...rows, { key: rowKey(), value: '' }])}>{`Add ${noun}`}</AddButton>
    </section>
  );
}

export function KnowsViaRows({ rows, people, onChange }: { rows: EditForm['knowsVia']; people: readonly Person[]; onChange: (rows: EditForm['knowsVia']) => void }) {
  const free = people.filter((p) => !rows.some((r) => r.person === p.id));
  return (
    <section className="flex flex-col gap-2" aria-label="Knows us via">
      <Kicker>Knows us via</Kicker>
      {rows.map((r, index) => {
        const name = people.find((p) => p.id === r.person)?.name ?? 'Someone';
        return (
          <div key={r.person} className="flex items-center gap-2">
            <span className="w-24 flex-none truncate text-sm">{name}</span>
            <input aria-label={`How we know them via ${name}`} value={r.how} placeholder="same class" onChange={(event) => onChange(rows.map((x, i) => (i === index ? { ...x, how: event.target.value } : x)))} className={FIELD} />
            <Remove label={`Remove ${name}`} onClick={() => onChange(rows.filter((_, i) => i !== index))} />
          </div>
        );
      })}
      {free.length > 0 ? (
        <span className="w-fit">
          <Select aria-label="Add knows us via" size="sm" value="" placeholder="Add a person…" onChange={(value) => value && onChange([...rows, { person: value, how: '' }])} options={free.map((p) => ({ value: p.id, label: p.name }))} />
        </span>
      ) : null}
    </section>
  );
}

export function MemberRows({ rows, cards, candidates, onChange }: { rows: EditForm['members']; cards: ReadonlyMap<string, Card>; candidates: readonly Card[]; onChange: (rows: EditForm['members']) => void }) {
  const free = candidates.filter((c) => !rows.some((r) => r.id === c.id));
  return (
    <section className="flex flex-col gap-2" aria-label="In this home">
      <Kicker>In this home</Kicker>
      {rows.map((r, index) => {
        const name = (r.id ? cards.get(r.id)?.name.full : undefined) ?? 'Someone';
        return (
          <div key={r.card} className="flex items-center gap-2">
            <span className="min-w-0 flex-1 truncate text-sm">{name}</span>
            <Select aria-label={`Role of ${name}`} size="sm" value={r.role} onChange={(value) => onChange(rows.map((x, i) => (i === index ? { ...x, role: value } : x)))} options={MEMBER_ROLES.map((role) => ({ value: role, label: ROLE_LABELS[role] ?? role }))} />
            <Remove label={`Take ${name} out of this home`} onClick={() => onChange(rows.filter((_, i) => i !== index))} />
          </div>
        );
      })}
      {free.length > 0 ? (
        <span className="w-fit">
          <Select
            aria-label="Add someone to this home"
            size="sm"
            value=""
            placeholder="Add someone…"
            onChange={(value) => {
              const c = free.find((x) => x.id === value);
              if (c) onChange([...rows, { card: `urn:uuid:${c.uid.replace(/^urn:uuid:/i, "")}`, id: c.id, role: 'other' }]);
            }}
            options={free.map((c) => ({ value: c.id, label: c.name.full }))}
          />
        </span>
      ) : null}
    </section>
  );
}
