/**
 * @file CardEditor.tsx
 * @description Edit card: every field Harbour models for a person (names, nickname, organisation, title, phones, e-mail addresses, addresses, birthday, web addresses, notes, who knows them via whom) or a home (its name, the address held once, members with their roles, notes). Save sends only the fields that changed, as one queued patch; the server writes just those lines into the card's own text, so what else the card holds (phones' labels, photos, unknown properties) stays.
 * Used by: CardDetail.
 */
import { useMemo, useState } from 'react';
import type { Card } from '@/api/davTypes';
import type { Person } from '@/api/types';
import { changesFromForm, composeName, editProblem, formFromCard, type EditForm } from '@/lib/contactsEdit';
import { queueCardEdit } from '@/sync/dav/contactsOperations';
import { FIELD } from './editStyles';
import { AddressRows, Field, KnowsViaRows, MemberRows, TextRows, TypedRows } from './EditRows';
import { Kicker } from './parts';

const BUTTON = 'inline-flex h-9 items-center rounded-full border border-[var(--line-2)] px-4 text-[13.5px] font-medium text-[var(--ink)] outline-none hover:bg-[var(--paper-2)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]';
const SAVE = 'inline-flex h-9 items-center rounded-full bg-[var(--coral-strong)] px-4 text-[13.5px] font-semibold text-white outline-none hover:opacity-90 focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] disabled:opacity-50';

export interface CardEditorProps {
  card: Card;
  allCards: readonly Card[];
  people: readonly Person[];
  onDone: () => void;
}

export function CardEditor({ card, allCards, people, onDone }: CardEditorProps) {
  const home = card.kind === 'group';
  const [form, setForm] = useState<EditForm>(() => formFromCard(card));
  const [shown, setShown] = useState(false);
  const byId = useMemo(() => new Map(allCards.map((c) => [c.id, c])), [allCards]);
  const candidates = useMemo(() => allCards.filter((c) => c.book === card.book && c.kind === 'individual'), [allCards, card.book]);
  const changes = changesFromForm(card, form);
  const problem = editProblem(form);
  const set = (patch: Partial<EditForm>) => setForm((f) => ({ ...f, ...patch }));
  /** Editing a part rewrites the display name too, unless the person has written their own. */
  const setPart = (patch: Partial<Pick<EditForm, 'given' | 'family' | 'prefix' | 'suffix'>>) =>
    setForm((f) => {
      const next = { ...f, ...patch };
      return composeName(f) === f.full.trim() || f.full.trim() === '' ? { ...next, full: composeName(next) } : next;
    });

  function save() {
    if (problem) {
      setShown(true);
      return;
    }
    if (Object.keys(changes).length > 0) void queueCardEdit(card, changes);
    onDone();
  }

  return (
    <form
      aria-label={`Edit ${card.name.full}`}
      data-testid="card-editor"
      className="flex flex-col gap-5 px-9 pb-24 pt-2 max-sm:px-4"
      onSubmit={(event) => {
        event.preventDefault();
        save();
      }}
    >
      <section className="flex flex-col gap-2" aria-label="Name">
        <Kicker>Name</Kicker>
        <Field label={home ? 'Name of the home' : 'Shown as'} value={form.full} onChange={(full) => set({ full })} />
        {!home ? (
          <div className="grid grid-cols-4 gap-2 max-sm:grid-cols-2">
            <Field label="Title before" value={form.prefix} onChange={(prefix) => setPart({ prefix })} />
            <Field label="First name" value={form.given} onChange={(given) => setPart({ given })} />
            <Field label="Last name" value={form.family} onChange={(family) => setPart({ family })} />
            <Field label="Title after" value={form.suffix} onChange={(suffix) => setPart({ suffix })} />
          </div>
        ) : null}
        {!home ? (
          <div className="grid grid-cols-3 gap-2 max-sm:grid-cols-1">
            <Field label="Nickname" value={form.nickname} onChange={(nickname) => set({ nickname })} />
            <Field label="Organisation" value={form.org} onChange={(org) => set({ org })} />
            <Field label="Job title" value={form.title} onChange={(title) => set({ title })} />
          </div>
        ) : null}
      </section>

      {home ? <MemberRows rows={form.members} cards={byId} candidates={candidates} onChange={(members) => set({ members })} /> : null}
      {!home ? <TypedRows title="Phones" noun="phone number" inputType="tel" rows={form.phones} onChange={(phones) => set({ phones })} /> : null}
      {!home ? <TypedRows title="E-mail addresses" noun="e-mail address" inputType="email" rows={form.emails} onChange={(emails) => set({ emails })} /> : null}
      <AddressRows rows={form.addresses} onChange={(addresses) => set({ addresses })} />
      {!home ? (
        <section className="flex flex-col gap-2" aria-label="Birthday">
          <Kicker>Birthday</Kicker>
          <Field label="Birthday" value={form.birthday} placeholder="2018-12-02, or --12-02 without a year" onChange={(birthday) => set({ birthday })} className="max-w-xs" />
        </section>
      ) : null}
      <TextRows title="Web addresses" noun="web address" rows={form.urls} onChange={(urls) => set({ urls })} />
      <KnowsViaRows rows={form.knowsVia} people={people} onChange={(knowsVia) => set({ knowsVia })} />
      <section className="flex flex-col gap-2" aria-label="Notes">
        <Kicker>Our notes</Kicker>
        <textarea aria-label="Notes" rows={4} value={form.notes} onChange={(event) => set({ notes: event.target.value })} className={`${FIELD} h-auto py-2`} />
      </section>

      {shown && problem ? (
        <p role="alert" className="text-[13px] text-[var(--coral-ink)]">
          {problem}
        </p>
      ) : null}
      <div className="flex items-center gap-2">
        <button type="submit" className={SAVE}>
          Save
        </button>
        <button type="button" className={BUTTON} onClick={onDone}>
          Cancel
        </button>
      </div>
    </form>
  );
}
