/**
 * @file CardDetail.tsx
 * @description The open card: a home (its members with call and write buttons and their roles, the address held once, who knows it via whom, our notes, Message all, which writes to the home as one home chip) or a person (phones, each with Call, e-mail addresses, each with Write, address, birthday, the homes they are in), with With us (the next planned things linked to the card, recent mail) beside it; With us says "Looking…" while it loads, and when it could not be loaded says so with Try again rather than "Nothing planned". The folder tag is a select: choosing another folder moves the card (a column write on the server, so phones fetch nothing). Writing opens Harbour's compose with them in To (or a mailto link for someone without mail in Harbour: useWriteTo). Edit opens the card editor; Delete asks first in place ("Delete Sam Visser?"), with the focus on its first button, and Keep puts the focus back on Delete.
 * Used by: the contacts page.
 */
import { useEffect, useMemo, useRef, useState } from 'react';
import { Select } from '@frameer/components';
import { LineIcon, type LineName } from '@frameer/icons/LineIcon';
import { getWithUs } from '@/api/contactsApi';
import type { ContactBook, WithUs } from '@/api/contactsTypes';
import type { Card } from '@/api/davTypes';
import type { Person } from '@/api/types';
import { addressLine, nextBirthday, ROLE_LABELS, shortDate } from '@/lib/contactsSelect';
import { SectionPicture } from '@/pictures';
import { queueCardDelete, queueMoveToFolder } from '@/sync/dav/contactsOperations';
import { LoadFailed } from '@/ui/LoadState';
import { PersonAvatar } from '@/ui/PersonAvatar';
import type { Recipient } from '@/api/composeTypes';
import { telHref } from '@/lib/contactLinks';
import { homeRecipient, personRecipient } from '@/lib/contactRecipients';
import { CardEditor } from './CardEditor';
import { deleteQuestion } from './deleteWords';
import { AvatarStack, BorderedList, CardAvatar, Kicker, Tag } from './parts';
import { useWriteTo } from './useWriteTo';

const TOOL = 'inline-flex h-9 items-center gap-2 rounded-full border border-[var(--line-2)] px-3.5 text-[13px] font-medium text-[var(--ink)] outline-none hover:bg-[var(--paper-2)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]';
const ICON_LINK = 'flex h-8 w-8 max-md:h-11 max-md:w-11 items-center justify-center rounded-full text-[var(--ink-2)] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]';
/** Call and Write beside a number or an address: small, but a finger's size on a phone. */
const REACH = 'inline-flex h-8 max-md:h-11 items-center gap-1.5 rounded-full border border-[var(--line-2)] bg-[var(--paper)] px-3 text-[13px] font-medium text-[var(--ink)] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]';

function Prop({ icon, label, children, action }: { icon: LineName; label: string; children: React.ReactNode; action?: React.ReactNode }) {
  return (
    <div className="flex min-h-11 items-center gap-3 rounded-[var(--radius-list)] bg-[var(--paper-2)] px-3.5 py-2 text-sm max-sm:px-3">
      <LineIcon name={icon} size={18} className="flex-shrink-0 text-[var(--ink-2)]" />
      <span className="w-24 flex-shrink-0 text-[13px] text-[var(--ink-2)]">{label}</span>
      <span className="flex min-w-0 flex-1 flex-wrap items-center justify-end gap-x-3 gap-y-1 text-right text-[var(--ink)] [overflow-wrap:anywhere]">{children}</span>
      {action}
    </div>
  );
}

/** Call: a tel link, for the phone's dialler. */
function CallButton({ number }: { number: string }) {
  return (
    <a href={telHref(number)} aria-label={`Call ${number}`} className={REACH}>
      <LineIcon name="phone" size={16} />
      Call
    </a>
  );
}

/** Write: Harbour's compose with them in To (or the device's mail app for someone without mail in Harbour). */
function WriteButton({ label, to, onWrite }: { label: string; to: Recipient | null; onWrite: (to: readonly Recipient[]) => void }) {
  return to ? (
    <button type="button" aria-label={label} onClick={() => onWrite([to])} className={REACH}>
      <LineIcon name="write" size={16} />
      Write
    </button>
  ) : null;
}

function WithUsList({ cardId }: { cardId: string }) {
  const [data, setData] = useState<WithUs | null>(null);
  const [failed, setFailed] = useState(false);
  const [attempt, setAttempt] = useState(0);
  useEffect(() => {
    let live = true;
    void getWithUs(cardId)
      .then((d) => live && setData(d))
      .catch(() => live && setFailed(true));
    return () => {
      live = false;
    };
  }, [cardId, attempt]);
  const retry = () => {
    setFailed(false);
    setAttempt((n) => n + 1);
  };
  return (
    <>
      <Kicker>With us</Kicker>
      <BorderedList label="With us">
        {data === null && failed ? (
          <li className="px-1.5 py-2">
            <LoadFailed compact message="What is planned with them could not be loaded." offline="Not on this device. What is planned with them comes when you are back online." onRetry={retry} />
          </li>
        ) : data === null ? (
          <li className="px-3.5 py-3 max-sm:px-3 text-[13px] text-[var(--ink-2)]">Looking…</li>
        ) : data.instances.length === 0 ? (
          <li className="px-3.5 py-3 max-sm:px-3 text-[13px] text-[var(--ink-2)]">Nothing planned with them in the next 60 days.</li>
        ) : (
          data.instances.map((i) => (
            <li key={i.key} className="flex items-center gap-3 px-3.5 py-3 max-sm:px-3">
              <LineIcon name="calendar" size={18} className="text-[var(--ink-2)]" />
              <span className="flex-1 truncate text-[13.5px] font-medium">{i.summary}</span>
              <span className="text-xs text-[var(--ink-2)]">{shortDate(i.start.slice(0, 10))}</span>
            </li>
          ))
        )}
      </BorderedList>
    </>
  );
}

function MemberRow({ member, role, people, today, onOpen, onWrite }: { member: Card; role: string; people: readonly Person[]; today: string; onOpen: (id: string) => void; onWrite: (to: readonly Recipient[]) => void }) {
  const next = member.birthday && role === 'child' ? nextBirthday(member.birthday, today) : null;
  const meta = [ROLE_LABELS[role] ?? 'Other', next && next.turns !== null ? `turns ${next.turns} on ${shortDate(next.date)}` : ''].filter(Boolean).join(' · ');
  const phone = member.phones?.[0]?.value;
  const mail = personRecipient(member);
  return (
    <li className="flex min-h-[52px] items-center gap-3 px-3.5 py-1.5 max-sm:px-3">
      <button type="button" onClick={() => onOpen(member.id)} className="flex min-w-0 flex-1 items-center gap-3 rounded-lg text-left outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]">
        <CardAvatar card={member} people={people} />
        <span className="min-w-0 flex-1">
          <span className="block truncate text-sm font-semibold">{member.name.full.split(' ')[0]}</span>
          <span className="block truncate text-[12.5px] text-[var(--ink-2)]">{meta}</span>
        </span>
      </button>
      {phone ? <span className="hidden text-[13px] tabular-nums text-[var(--ink-2)] sm:inline">{phone}</span> : null}
      {phone ? (
        <a href={telHref(phone)} aria-label={`Call ${member.name.full}`} className={ICON_LINK}>
          <LineIcon name="phone" size={18} />
        </a>
      ) : null}
      {mail ? (
        <button type="button" onClick={() => onWrite([mail])} aria-label={`Write to ${member.name.full}`} className={ICON_LINK}>
          <LineIcon name="mail" size={18} />
        </button>
      ) : null}
    </li>
  );
}

export interface CardDetailProps {
  card: Card;
  allCards: readonly Card[];
  books: readonly ContactBook[];
  people: readonly Person[];
  today: string;
  readOnly: boolean;
  onOpen: (id: string) => void;
  onGone: () => void;
}

export function CardDetail({ card, allCards, books, people, today, readOnly, onOpen, onGone }: CardDetailProps) {
  const [confirming, setConfirming] = useState(false);
  const [editing, setEditing] = useState(false);
  const writeTo = useWriteTo();
  const onWrite = (to: readonly Recipient[]) => void writeTo(to);
  // The Delete question replaces the button that asked it: the focus goes to its first button, and back to Delete on Keep.
  const askDelete = useRef<HTMLButtonElement>(null);
  const confirmDelete = useRef<HTMLButtonElement>(null);
  const asked = useRef(false);
  useEffect(() => {
    if (confirming) {
      asked.current = true;
      confirmDelete.current?.focus();
    } else if (asked.current) {
      asked.current = false;
      askDelete.current?.focus();
    }
  }, [confirming]);
  const byId = useMemo(() => new Map(allCards.map((c) => [c.id, c])), [allCards]);
  const home = card.kind === 'group';
  const members = (card.members ?? []).flatMap((m) => {
    const found = m.id ? byId.get(m.id) : undefined;
    return found ? [{ card: found, role: m.role }] : [];
  });
  const book = books.find((b) => b.id === card.book);
  const inHomes = card.homes.map((id) => byId.get(id)).filter((c): c is Card => c !== undefined);
  const everyone = home ? homeRecipient(card, byId) : null;
  const question = deleteQuestion(card);
  const address = addressLine(card);
  const birthday = card.birthday ? nextBirthday(card.birthday, today) : null;
  const names = members.map((m) => m.card.name.full.split(' ')[0]);
  const who = names.length > 1 ? `${names.slice(0, -1).join(', ')} and ${names[names.length - 1]}` : (names[0] ?? '');

  return (
    <article aria-label={card.name.full} className="@container flex flex-col gap-[18px] px-9 pb-24 pt-6 max-lg:px-5 max-sm:px-3 max-sm:pt-3" data-testid="card-detail">
      <header className="flex flex-wrap items-center gap-x-[18px] gap-y-3">
        <span aria-hidden="true" className="hidden flex-none @xl:block">
          <SectionPicture section={home ? 'family' : 'contacts'} size={96} />
        </span>
        <div className="flex min-w-[12rem] flex-1 flex-col gap-1.5">
          <h1 className="text-[26px] font-[650] leading-tight tracking-[-0.02em] text-[var(--ink)]">{card.name.full}</h1>
          <div className="flex items-center gap-2 text-[13.5px] text-[var(--ink-2)]">
            {home && members.length > 0 ? <AvatarStack cards={members.map((m) => m.card)} people={people} size={22} /> : null}
            <span className="truncate">{home ? `${who} · in the ${book?.name.toLowerCase() ?? 'address book'}` : (card.title ?? card.org ?? `In the ${book?.name.toLowerCase() ?? 'address book'}`)}</span>
          </div>
          <div className="flex flex-wrap items-center gap-1.5">
            <span className="inline-flex items-center gap-1 text-[var(--ink)]">
              <LineIcon name="folder" size={14} />
              <Select
                aria-label="Folder"
                size="sm"
                value={card.folder}
                disabled={readOnly}
                onChange={(value) => void queueMoveToFolder(card, value)}
                options={[...(card.folder === '' ? [{ value: '', label: 'Not filed' }] : []), ...(book?.folders ?? []).map((f) => ({ value: f.id, label: f.name }))]}
              />
            </span>
            {(card.knowsVia ?? []).map((k) => {
              const person = people.find((p) => p.id === k.person);
              return person ? (
                <Tag key={k.person + k.how} hue={person.hue}>
                  {person.name}’s {/^same class/i.test(k.how) ? 'friend' : k.how}
                </Tag>
              ) : null;
            })}
          </div>
        </div>
        {everyone ? (
          <button type="button" onClick={() => onWrite([everyone])} className={TOOL}>
            <LineIcon name="mail" size={18} />
            Message all
          </button>
        ) : null}
        {!readOnly && !editing ? (
          <button type="button" className={TOOL} onClick={() => setEditing(true)}>
            <LineIcon name="rename" size={18} />
            Edit
          </button>
        ) : null}
        {!readOnly ? (
          confirming ? (
            <span role="group" aria-label={question.title} className="inline-flex flex-wrap items-center gap-1.5 text-[13px]">
              <span className="text-[var(--ink)]">{question.title}</span>
              <button ref={confirmDelete} type="button" className={`${TOOL} border-[var(--coral-line)] text-[var(--coral-ink)]`} onClick={() => { void queueCardDelete(card); onGone(); }}>
                {question.confirmLabel}
              </button>
              <button type="button" className={TOOL} onClick={() => setConfirming(false)}>
                Keep
              </button>
            </span>
          ) : (
            <button ref={askDelete} type="button" aria-label={`Delete ${card.name.full}`} className={ICON_LINK} onClick={() => setConfirming(true)}>
              <LineIcon name="trash" size={18} />
            </button>
          )
        ) : null}
      </header>

      {editing ? (
        <CardEditor card={card} allCards={allCards} people={people} onDone={() => setEditing(false)} />
      ) : (
      <div className="grid grid-cols-1 gap-[18px] @2xl:grid-cols-[minmax(0,1.25fr)_minmax(0,1fr)]">
        <div className="flex flex-col gap-2.5">
          {home ? (
            <>
              <Kicker>In this home</Kicker>
              <BorderedList label="In this home">
                {members.map((m) => (
                  <MemberRow key={m.card.id} member={m.card} role={m.role} people={people} today={today} onOpen={onOpen} onWrite={onWrite} />
                ))}
              </BorderedList>
            </>
          ) : null}
          <Kicker className="mt-1.5">About</Kicker>
          {(card.phones ?? []).map((p) => (
            <Prop key={p.value} icon="phone" label="Phone" action={<CallButton number={p.value} />}>
              {p.value}
            </Prop>
          ))}
          {(card.emails ?? []).map((e) => (
            <Prop key={e.value} icon="mail" label="E-mail" action={<WriteButton label={`Write to ${e.value}`} to={personRecipient(card, e.value)} onWrite={onWrite} />}>
              {e.value}
            </Prop>
          ))}
          {address ? (
            <Prop icon="places" label="Address">
              {address}
            </Prop>
          ) : null}
          {!home && birthday ? (
            <Prop icon="today" label="Birthday">
              {shortDate(birthday.date)}
              {birthday.turns !== null ? ` · turns ${birthday.turns}` : ''}
            </Prop>
          ) : null}
          {(card.knowsVia ?? []).map((k) => {
            const person = people.find((p) => p.id === k.person);
            return person ? (
              <Prop key={k.person + k.how} icon="people" label="Knows us via">
                <PersonAvatar initial={person.initial} hue={person.hue} size={18} />
                {person.name}, {k.how}
              </Prop>
            ) : null;
          })}
          {!home && inHomes.length > 0 ? (
            <Prop icon="home" label="Lives in">
              {inHomes.map((h) => (
                <button key={h.id} type="button" onClick={() => onOpen(h.id)} className="rounded underline decoration-[var(--line-2)] underline-offset-2 outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]">
                  {h.name.full}
                </button>
              ))}
            </Prop>
          ) : null}
          {card.notes ? (
            <div className="flex flex-col gap-1 rounded-[var(--radius-list)] border border-[var(--line)] bg-[var(--paper)] px-3.5 py-3 max-sm:px-3">
              <Kicker>Our notes</Kicker>
              <p className="whitespace-pre-line text-[14.5px] leading-[1.55] [font-family:var(--font-reading)]">{card.notes}</p>
            </div>
          ) : null}
        </div>
        <div className="flex flex-col gap-2.5">
          <WithUsList cardId={card.id} />
        </div>
      </div>
      )}
    </article>
  );
}
