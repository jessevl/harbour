/**
 * @file SickForm.tsx
 * @description "Pip is ill today" (or "tomorrow", "on Tuesday 17 November": the day it was opened for, in the household's zone; "was ill" for a day gone): who stays with the child (the options with their facts, the first selected), whether to tell the place by mail, whether to move the child's handoffs off the day, and one button that does it ("Ask Oma and tell De Berkhof"). The mail is prepared for reading before it goes, and the sheet then shows where to read it (the draft in Compose, or a mailto: link without a mail account). The day's blocks, options and moves come from the sick endpoint when the form opens.
 * Used by: the calendar's "Call in sick" (in its side panel) and the care forms' host (a dialog).
 */
import { useEffect, useMemo, useState } from 'react';
import Switch from '@frameer/components/ui/Toggle';
import { AppLink } from '@frameer/shell/AppLink';
import { getSick } from '@/api/careApi';
import type { Person } from '@/api/types';
import type { SickOption, SickResult, SickSheetData } from '@/api/careTypes';
import { dayWords, longDayLabel, nowIn } from '@/lib/calendarDates';
import { factWords } from '@/lib/careFacts';
import { spanWord, DEFAULT_AXIS } from '@/lib/careWeek';
import { requestErrorMessage } from '@/stores/authStore';
import { useCareStore } from '@/stores/careStore';
import { useHouseholdStore } from '@/stores/householdStore';
import { PRIMARY, QUIET } from '@/ui/care/careClasses';
import { joinNames, kindNames, kindWords, peopleById, shortName, type PeopleById } from '@/ui/care/careWords';
import { PersonAvatar } from '@/ui/PersonAvatar';
import { useRefusedField } from '@/ui/useRefusedField';
import { CareFormFrame, type FormHost } from './CareFormFrame';
import { RefusedGroup } from './RefusedGroup';

interface Props {
  child: string;
  date: string;
  people: readonly Person[];
  /** Place names by id, for "Tell De Berkhof by mail". */
  placeNames: ReadonlyMap<string, string>;
  onClose: () => void;
  host?: FormHost;
}

function optionName(option: SickOption, index: PeopleById): string {
  if (option.kind === 'helper') return joinNames((option.helpers ?? []).map((id) => shortName(index.get(id)?.name ?? '')));
  return index.get(option.person ?? '')?.name ?? 'A parent';
}

const optionKey = (option: SickOption): string => `${option.kind}:${option.person ?? (option.helpers ?? []).join(',')}`;

function Toggle({ label, checked, onChange }: { label: string; checked: boolean; onChange: (on: boolean) => void }) {
  return (
    <div className="flex min-h-[52px] items-center gap-3 border-t border-[var(--line)] px-1 text-[14.5px] text-[var(--ink)] first:border-t-0">
      <span className="flex-1" aria-hidden="true">
        {label}
      </span>
      <Switch checked={checked} onChange={onChange} label={label} />
    </div>
  );
}

/** "the 08:15 drop-off off Jelle’s day and the 17:45 pick-up off Mila’s day". */
function moveWords(sheet: SickSheetData, index: PeopleById): string {
  return joinNames(
    sheet.moves.map((m) => `the ${m.time} ${m.kind === 'drop' ? 'drop-off' : 'pick-up'}${m.by ? ` off ${index.get(m.by)?.name ?? 'someone'}’s day` : ''}`),
  );
}

export function SickForm({ child, date, people, placeNames, onClose, host }: Props) {
  const index = useMemo(() => peopleById(people), [people]);
  const [sheet, setSheet] = useState<SickSheetData | null>(null);
  const [choice, setChoice] = useState('');
  const [tell, setTell] = useState(true);
  const [move, setMove] = useState(true);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const refused = useRefusedField({ stays: 'Choose who stays with the child.' }, { words: { child: 'This child has no care at a place that day.' } });
  const [result, setResult] = useState<SickResult | null>(null);
  const kid = index.get(child);
  const today = nowIn(useHouseholdStore((s) => s.household?.timeZone) ?? 'Europe/Amsterdam').date;

  useEffect(() => {
    let live = true;
    void getSick(child, date)
      .then((data) => {
        if (!live) return;
        setSheet(data);
        const first = data.options.find((o) => o.selected) ?? data.options[0];
        setChoice(first ? optionKey(first) : '');
        setTell(data.mail !== null);
      })
      .catch((failure: unknown) => live && setError(requestErrorMessage(failure, 'Could not read the day.')));
    return () => {
      live = false;
    };
  }, [child, date]);

  const selected = sheet?.options.find((o) => optionKey(o) === choice);
  const first = sheet?.blocks[0];
  const place = sheet?.mail ? placeNames.get(sheet.mail.place) : first?.place ? placeNames.get(first.place) : undefined;
  const blockWords = first ? `${kindWords(first.kind, kindNames(index, first.people), 'label')}, ${spanWord({ from: sheet?.blocks[0]?.from ?? '', to: sheet?.blocks[sheet.blocks.length - 1]?.to ?? '' }, DEFAULT_AXIS).toLowerCase()}${place ? ` · ${place}` : ''}` : '';
  const doing = selected ? (selected.kind === 'helper' ? `Ask ${optionName(selected, index)}` : `${optionName(selected, index)} stays home`) : 'Call in sick';
  const button = tell && sheet?.mail && place ? `${doing} and tell ${place}` : doing;

  const submit = async () => {
    if (!selected) return;
    setBusy(true);
    setError('');
    try {
      const stays = selected.kind === 'helper' ? ({ kind: 'helper', helpers: selected.helpers ?? [] } as const) : ({ kind: 'adult', person: selected.person ?? '' } as const);
      setResult(await useCareStore.getState().sick({ child, date, stays, tellPlace: tell && sheet?.mail !== null, move }));
    } catch (failure) {
      setError(refused.fail(failure, 'Could not call in sick.') ?? '');
    } finally {
      setBusy(false);
    }
  };

  const prepared = result ? [result, ...result.drafts].find((m) => m.draft || m.mailto) : undefined;
  const name = kid?.name ?? 'The child';

  return (
    <CareFormFrame onClose={onClose} title={`${name} ${date < today ? 'was' : 'is'} ill ${dayWords(date, today)}`} host={host}>
      <div className="flex flex-col gap-3.5" data-testid="sick-sheet">
        <div className="flex items-center gap-3">
          {kid ? <PersonAvatar initial={kid.initial} hue={kid.hue} size={40} /> : null}
          <div>
            <p className="text-[13px] text-[var(--ink-2)]">{longDayLabel(date)}</p>
            <p className="text-[13px] text-[var(--ink-2)]">{blockWords}</p>
          </div>
        </div>
        {result ? (
          <div role="status" className="flex flex-col gap-2 text-[14px] text-[var(--ink)]" data-testid="sick-done">
            <p>{`${name}’s day is in the week.`}</p>
            {prepared ? (
              <p>
                The mail{place ? ` to ${place}` : ''} is ready to read before it goes.{' '}
                {prepared.draft ? (
                  <AppLink href={`/mail?draft=${encodeURIComponent(prepared.draft)}`} className="text-[var(--coral-ink)] underline">
                    Open the draft
                  </AppLink>
                ) : (
                  <a href={prepared.mailto} className="text-[var(--coral-ink)] underline">
                    Open the mail
                  </a>
                )}
              </p>
            ) : null}
            <div className="flex justify-end">
              <button type="button" onClick={onClose} className={PRIMARY}>
                Done
              </button>
            </div>
          </div>
        ) : !sheet ? (
          <p role={error ? 'alert' : 'status'} className="text-sm text-[var(--ink-2)]">
            {error || 'Looking at the day…'}
          </p>
        ) : sheet.blocks.length === 0 ? (
          <p className="text-sm text-[var(--ink-2)]">{`${name} has no care planned that day, so there is nothing to call off.`}</p>
        ) : (
          <>
            <RefusedGroup refused={refused} names={['stays']} label={`Who stays with ${name}?`}>
            <div role="radiogroup" aria-label={`Who stays with ${name}?`} className="flex flex-col gap-2">
              <span className="text-[11px] font-semibold uppercase tracking-[0.08em] text-[var(--ink-2)]">{`Who stays with ${name}?`}</span>
              <div className="flex gap-2">
                {sheet.options.map((option) => {
                  const on = optionKey(option) === choice;
                  const person = option.kind === 'adult' ? index.get(option.person ?? '') : index.get(option.helpers?.[0] ?? '');
                  return (
                    <button
                      key={optionKey(option)}
                      type="button"
                      role="radio"
                      aria-checked={on}
                      onClick={() => setChoice(optionKey(option))}
                      className={`flex flex-1 flex-col items-center gap-1.5 rounded-2xl px-1.5 py-3 text-center outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] ${on ? 'bg-[var(--coral-soft)] shadow-[inset_0_0_0_1.5px_var(--coral-line)]' : 'shadow-[inset_0_0_0_1px_var(--line-2)]'}`}
                    >
                      {person ? <PersonAvatar initial={person.initial} hue={person.hue} size={36} /> : null}
                      <b className="text-sm font-semibold text-[var(--ink)]">{optionName(option, index)}</b>
                      <span className="text-xs leading-tight text-[var(--ink-2)]">{option.facts.map((f) => factWords(f, null, index)).filter(Boolean).join(', ')}</span>
                    </button>
                  );
                })}
              </div>
            </div>
            </RefusedGroup>
            <div className="flex flex-col rounded-2xl bg-[var(--paper)] px-3 shadow-[inset_0_0_0_1px_var(--line)]">
              {sheet.mail ? <Toggle label={`Tell ${place ?? 'the place'} by mail`} checked={tell} onChange={setTell} /> : null}
              {sheet.moves.length > 0 ? <Toggle label={`Move ${moveWords(sheet, index)}`} checked={move} onChange={setMove} /> : null}
            </div>
            <p className="text-[12.5px] leading-snug text-[var(--ink-2)]">The mail is ready to read before it goes.</p>
            {error ? (
              <p role="alert" className="text-[13px] text-[var(--ink)]">
                {error}
              </p>
            ) : null}
            <div className="flex items-center justify-end gap-2">
              <button type="button" onClick={onClose} className={QUIET}>
                Cancel
              </button>
              <button type="button" disabled={busy || !selected} onClick={() => void submit()} className={PRIMARY}>
                {button}
              </button>
            </div>
          </>
        )}
      </div>
    </CareFormFrame>
  );
}
