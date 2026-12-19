/**
 * @file NewContactPage.tsx
 * @description New contact or home (`/contacts/new`): the paste box that highlights what it understood (parsed on the server 250 ms after the text stops changing), A person (the default) / A home, the name; for a person the first and last name (filled from the paste or the name, and correctable) and phones and e-mail addresses with their kinds; for a home who lives there with their roles; the address held once, Knows us via (the household's kids, the suggested one marked), where it lives (Family book or Only mine, and the folder), and Suggestions (the people who wrote to the family and are on no card) and Import beside it; on a phone the form, Suggestions and Import are tabs of the page. Cancel and the coral "Create the Benali home" sit in the docked bar. Nothing is saved until Create; creating asks the server at once, because the page needs the new id.
 * Used by: the `/contacts/new` route, as a lazy chunk.
 */
import { useCallback, useEffect, useMemo, useState } from 'react';
import { useRouter } from '@tanstack/react-router';
import { Select, toastError, toastSuccess } from '@frameer/components';
import { LineIcon } from '@frameer/icons/LineIcon';
import { useIsMobile } from '@frameer/shell/useShellMode';
import { listUnknownSenders } from '@/api/composeApi';
import type { UnknownSender } from '@/api/composeTypes';
import { createCard, createHome, parseText } from '@/api/contactsApi';
import type { ParseResult } from '@/api/contactsTypes';
import { STAGE_SCROLL, StageCrumb, stageScroll, type StageTool, useStageTools } from '@frameer/shell/parts';
import { useContactsStore } from '@/stores/contactsStore';
import { useHouseholdStore, selectPeople } from '@/stores/householdStore';
import { refreshBook } from '@/sync/dav/contactsOperations';
import { SectionPicture } from '@/pictures';
import { PersonAvatar } from '@/ui/PersonAvatar';
import { RefusedNote } from '@/ui/RefusedNote';
import { useRefusedField } from '@/ui/useRefusedField';
import { applyParse, buildCard, buildHome, canCreate, createLabel, emptyDraft, NOTHING_TOUCHED, typeName, typePart, type Draft } from './draft';
import { Field, TypedRows } from './EditRows';
import { ImportTab, Suggestions, type PanelTab } from './ImportPanel';
import { MembersEditor } from './MembersEditor';
import { PasteBox } from './PasteBox';
import { Kicker } from './parts';

const SEG = 'inline-flex gap-0.5 rounded-xl bg-[var(--paper-3)] p-[3px]';
const SEG_BTN = 'inline-flex h-[30px] max-md:h-11 items-center gap-1.5 rounded-[9px] px-3 text-[13px] font-medium outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]';
const ON = 'bg-[var(--paper)] text-[var(--ink)] shadow-[var(--shadow-pill)]';
const OFF = 'text-[var(--ink-2)] hover:text-[var(--ink)]';
/** What a refused field means (POST /api/contacts/cards and /api/contacts/homes name it): the name is marked, the rest said under Create. */
const NAME_FIELDS = { name: 'Give the card a name.', 'home.name': 'Give the home a name.' };
const CARD_WORDS = {
  card: 'Could not create the card. Check the phone numbers, e-mail addresses and the address.',
  folder: 'That folder is gone. Choose another place for the card.',
};

const FIELD = 'h-10 max-md:h-11 w-full rounded-[var(--radius-list)] border border-[var(--line-2)] bg-[var(--paper)] px-3 text-sm max-md:text-base text-[var(--ink)] outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]';

export function NewContactPage() {
  const isMobile = useIsMobile();
  const router = useRouter();
  const people = useHouseholdStore(selectPeople);
  const { books, view, cards } = useContactsStore();
  const [text, setText] = useState('');
  const onText = (next: string) => {
    setText(next);
    if (next.trim() === '') {
      setResult(null);
      setDraft((d) => ({ ...d, touched: NOTHING_TOUCHED }));
    }
  };
  const [draft, setDraft] = useState<Draft>(() => emptyDraft(view?.book ?? '', view?.folder ?? ''));
  const [result, setResult] = useState<ParseResult | null>(null);
  const [tab, setTab] = useState<PanelTab>('suggestions');
  /** On a phone the form, Suggestions and Import are three tabs of the page (a desktop has the panel beside the form). */
  const [phoneTab, setPhoneTab] = useState<'form' | PanelTab>('form');
  const [senders, setSenders] = useState<UnknownSender[]>([]);
  useEffect(() => {
    // Mail is for the adults and may not be set up: no suggestions then, and nothing to say about it.
    listUnknownSenders().then(setSenders, () => undefined);
  }, []);
  const [busy, setBusy] = useState(false);
  const refused = useRefusedField(NAME_FIELDS, { words: CARD_WORDS });
  const { fail } = refused;

  // The books arrive after the page may have opened: until then the draft takes the open folder.
  const eff = useMemo<Draft>(() => (draft.book === '' && view ? { ...draft, book: view.book, folder: view.folder } : draft), [draft, view]);

  // Paste to parse: 250 ms after the text stops changing.
  useEffect(() => {
    if (text.trim() === '') return;
    let live = true;
    const timer = setTimeout(() => {
      void parseText(text)
        .then((r) => {
          if (!live) return;
          setResult(r);
          setDraft((d) => applyParse(d, r));
        })
        .catch(() => undefined);
    }, 250);
    return () => {
      live = false;
      clearTimeout(timer);
    };
  }, [text]);

  const book = books.find((b) => b.id === eff.book);
  const kids = people.filter((p) => p.role === 'kid');
  const matches = useMemo(() => cards.filter((c) => result?.matches.includes(c.id)), [cards, result]);
  const touch = (part: keyof Draft['touched'], patch: Partial<Draft>) => setDraft((d) => ({ ...d, ...patch, touched: { ...d.touched, [part]: true } }));
  const suggested = result?.knowsVia ?? [];

  const cancel = useCallback(() => router.history.push('/contacts'), [router]);
  const create = useCallback(async () => {
    if (!canCreate(eff) || busy) return;
    setBusy(true);
    try {
      let id: string;
      if (eff.mode === 'home') id = (await createHome(buildHome(eff))).home.id;
      else id = (await createCard(eff.book, eff.folder || undefined, buildCard(eff))).id;
      await refreshBook(eff.book);
      const store = useContactsStore.getState();
      store.setView({ book: eff.book, folder: eff.folder });
      store.select(id);
      toastSuccess(`${eff.name.trim()} created`);
      router.history.push('/contacts');
    } catch (error) {
      const words = fail(error, 'Could not create the card.');
      if (words) toastError(words);
    } finally {
      setBusy(false);
    }
  }, [eff, busy, router, fail]);

  const label = createLabel(eff);
  const createButton = (
    <button type="button" onClick={() => void create()} disabled={!canCreate(eff) || busy} className="inline-flex h-9 max-md:h-11 items-center rounded-full bg-[var(--coral-strong)] px-4 text-[13.5px] font-semibold text-white outline-none hover:opacity-90 focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] disabled:opacity-50">
      {label}
    </button>
  );
  const tools = useMemo<StageTool[]>(
    () => [
      { id: 'new-cancel', label: 'Cancel', line: 'new', onClick: () => undefined, node: <button type="button" onClick={cancel} className="mr-3 h-9 max-md:h-11 rounded-full px-3 text-[13.5px] text-[var(--ink-2)] outline-none hover:text-[var(--ink)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]">Cancel</button> },
      { id: 'new-create', label: label, line: 'new', onClick: () => undefined, node: <span className="mr-1">{createButton}</span> },
    ],
    [cancel, label, eff, busy], // eslint-disable-line react-hooks/exhaustive-deps -- createButton follows draft and busy
  );
  useStageTools(isMobile ? null : tools);

  const form = (
    <div className="flex min-w-0 flex-1 flex-col gap-5 px-8 pb-24 pt-5 max-sm:px-4">
      <PasteBox text={text} spans={result?.spans ?? []} onChange={onText} />
      <div className="flex items-center gap-4">
        <span aria-hidden="true" className="flex-none max-sm:hidden">
          <SectionPicture section={draft.mode === 'home' ? 'family' : 'contacts'} size={72} />
        </span>
        <div className="flex min-w-0 flex-1 flex-col gap-2">
          <div role="group" aria-label="What is it" className={SEG}>
            {(['person', 'home'] as const).map((mode) => (
              <button key={mode} type="button" aria-pressed={draft.mode === mode} onClick={() => setDraft((d) => ({ ...d, mode }))} className={`${SEG_BTN} ${draft.mode === mode ? ON : OFF}`}>
                <LineIcon name={mode === 'home' ? 'home' : 'contacts'} size={16} />
                {mode === 'home' ? 'A home' : 'A person'}
              </button>
            ))}
          </div>
          <input {...refused.mark('name', 'home.name')} aria-label="Name" value={draft.name} placeholder={draft.mode === 'home' ? 'The … home' : 'Name'} onChange={(event) => setDraft((d) => typeName(d, event.target.value))} className="w-full min-h-11 bg-transparent text-[26px] font-[650] tracking-[-0.02em] text-[var(--ink)] outline-none placeholder:text-[var(--ink-3)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]" />
          <RefusedNote text={refused.said('name', 'home.name')} />
        </div>
      </div>

      {draft.mode === 'person' ? (
        <>
          <section className="grid grid-cols-2 gap-2 max-sm:grid-cols-1" aria-label="Name parts">
            <Field label="First name" value={draft.given} onChange={(given) => setDraft((d) => typePart(d, { given }))} />
            <Field label="Last name" value={draft.family} onChange={(family) => setDraft((d) => typePart(d, { family }))} />
          </section>
          <div className="grid grid-cols-2 gap-5 max-md:grid-cols-1">
            <TypedRows title="Phones" noun="phone number" inputType="tel" rows={draft.phones} onChange={(phones) => touch('phones', { phones })} />
            <TypedRows title="E-mail addresses" noun="e-mail address" inputType="email" rows={draft.emails} onChange={(emails) => touch('emails', { emails })} />
          </div>
        </>
      ) : null}

      {draft.mode === 'home' ? (
        <section className="flex flex-col gap-2" aria-label="Who lives there">
          <Kicker>Who lives there</Kicker>
          <MembersEditor members={draft.members} onChange={(members) => touch('members', { members })} />
        </section>
      ) : null}

      <div className="grid grid-cols-2 gap-5 max-md:grid-cols-1">
        <section className="flex flex-col gap-2">
          <Kicker>{draft.mode === 'home' ? 'Address, once for the home' : 'Address'}</Kicker>
          <input aria-label="Address" value={draft.address} placeholder="Street and number, town" onChange={(event) => touch('address', { address: event.target.value })} className={FIELD} />
        </section>
        <section className="flex flex-col gap-2" aria-label="Knows us via">
          <Kicker>Knows us via</Kicker>
          <div role="group" aria-label="Knows us via" className="flex flex-wrap gap-1.5">
            {kids.map((kid) => {
              const on = draft.knowsVia.some((k) => k.person === kid.id);
              const hint = suggested.find((k) => k.person === kid.id);
              return (
                <button
                  key={kid.id}
                  type="button"
                  aria-pressed={on}
                  onClick={() => touch('knows', { knowsVia: on ? draft.knowsVia.filter((k) => k.person !== kid.id) : [...draft.knowsVia, { person: kid.id, how: hint?.how ?? '' }] })}
                  className={`inline-flex h-8 max-md:h-11 items-center gap-1.5 rounded-full border pl-1 pr-3 text-[13px] font-medium outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] ${on ? 'border-[var(--coral-line)] bg-[var(--coral-soft)] text-[var(--ink)]' : 'border-[var(--line-2)] text-[var(--ink)] hover:bg-[var(--hover)]'}`}
                >
                  <PersonAvatar initial={kid.initial} hue={kid.hue} size={22} />
                  {kid.name}
                </button>
              );
            })}
          </div>
          {suggested[0]?.how ? <p className="text-xs text-[var(--ink-2)]">{suggested[0].how}, so we suggested {people.find((p) => p.id === suggested[0]?.person)?.name ?? 'them'}.</p> : null}
        </section>
      </div>

      <section className="flex flex-col gap-2" aria-label="Where it lives">
        <Kicker>Where it lives</Kicker>
        <div className="flex flex-wrap items-center gap-3">
          <div role="radiogroup" aria-label="Book" className={SEG}>
            {books.map((b) => (
              <button key={b.id} type="button" role="radio" aria-checked={eff.book === b.id} onClick={() => setDraft((d) => ({ ...d, book: b.id, folder: b.folders[0]?.id ?? '' }))} className={`${SEG_BTN} ${draft.book === b.id ? ON : OFF}`}>
                <LineIcon name={b.family ? 'home' : 'lock'} size={16} />
                {b.name}
              </button>
            ))}
          </div>
          <span className="inline-flex items-center gap-1.5">
            <LineIcon name="folder" size={16} />
            <Select aria-label="Folder" className="max-md:min-h-11" size={isMobile ? 'lg' : 'sm'} value={eff.folder} onChange={(value) => setDraft((d) => ({ ...d, book: eff.book, folder: value }))} options={[{ value: '', label: 'Not filed' }, ...(book?.folders ?? []).map((f) => ({ value: f.id, label: f.name }))]} />
          </span>
        </div>
      </section>
      <p className="text-xs text-[var(--ink-2)]">{result ? `Parsed from ${result.kind === 'none' ? 'nothing yet' : 'the pasted text'}` : 'Paste or type to begin'} · Nothing is saved until you create it</p>
      {isMobile ? (
        <div className="flex gap-2">
          <button type="button" onClick={cancel} className="h-9 max-md:h-11 rounded-full px-3 text-[13.5px] text-[var(--ink-2)]">Cancel</button>
          {createButton}
        </div>
      ) : null}
    </div>
  );

  const panel = (shown: PanelTab, onTab: (tab: PanelTab | 'form') => void) =>
    shown === 'suggestions' ? (
      <Suggestions
        matches={matches}
        senders={senders}
        onUse={(s) => {
          onText(s.name ? `${s.name} ${s.address}` : s.address);
          onTab('form');
        }}
        onImport={() => onTab('import')}
      />
    ) : (
      <ImportTab book={eff.book} folder={eff.folder} />
    );
  const tabs = (ids: ReadonlyArray<'form' | PanelTab>, current: 'form' | PanelTab, onTab: (tab: 'form' | PanelTab) => void, label: string, className: string) => (
    <div role="tablist" aria-label={label} className={`${SEG} ${className}`}>
      {ids.map((id) => (
        <button key={id} type="button" role="tab" aria-selected={current === id} onClick={() => onTab(id)} className={`${SEG_BTN} ${current === id ? ON : OFF}`}>
          {id === 'form' ? (draft.mode === 'home' ? 'Home' : 'Person') : id === 'suggestions' ? 'Suggestions' : 'Import'}
        </button>
      ))}
    </div>
  );

  if (isMobile) {
    return (
      <div className="flex h-full min-h-0 flex-col" data-testid="new-contact">
        <StageCrumb label={draft.mode === 'home' ? 'New home' : 'New contact'} />
        <div {...stageScroll} className={`min-h-0 flex-1 overflow-y-auto ${STAGE_SCROLL}`}>
          {tabs(['form', 'suggestions', 'import'], phoneTab, setPhoneTab, 'New contact', 'mx-4 mt-3')}
          {phoneTab === 'form' ? form : <div className="px-4 pb-24 pt-4">{panel(phoneTab, setPhoneTab)}</div>}
        </div>
      </div>
    );
  }

  return (
    <div className="flex h-full min-h-0 flex-col" data-testid="new-contact">
      <StageCrumb label={draft.mode === 'home' ? 'New home' : 'New contact'} />
      <div className="flex min-h-0 flex-1">
        <div {...stageScroll} className={`flex min-w-0 flex-1 overflow-y-auto ${STAGE_SCROLL}`}>
          {form}
        </div>
        <aside aria-label="Suggestions and import" className={`w-[330px] flex-none overflow-y-auto border-l border-[var(--line)] px-4 pb-24 ${STAGE_SCROLL}`}>
          {tabs(['suggestions', 'import'], tab, (id) => id !== 'form' && setTab(id), 'Panel', 'mb-4 mt-4')}
          {panel(tab, (id) => id !== 'form' && setTab(id))}
        </aside>
      </div>
    </div>
  );
}
