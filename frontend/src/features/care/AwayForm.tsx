/**
 * @file AwayForm.tsx
 * @description Away days: who is away (the adults and the helpers, as avatar toggles; the person who opened it, or the helpers from their card, to start with) and the dates, From and To. Away days are for everyone: on them that person's drop-offs and pick-ups are open ("Who?"), the calendar's all-day row says "Jelle away", and the dinner row counts them out. A form with two hosts, the side panel on desktop and a sheet on a phone.
 * Used by: the care layout's form host (the plan's Away card).
 */
import { useState } from 'react';
import { DateRangeFields } from '@frameer/components/ui/date';
import type { Person } from '@/api/types';
import { RefusedGroup } from '@/ui/care/RefusedGroup';
import { useRefusedField } from '@/ui/useRefusedField';
import { useCareStore } from '@/stores/careStore';
import { CareFormFrame, type FormHost } from '@/ui/care/CareFormFrame';
import { PRIMARY, QUIET } from '@/ui/care/careClasses';
import { joinNames } from '@/ui/care/careWords';
import { PersonToggles } from '@/ui/PersonChip';

interface Props {
  /** Who may be away: the household's adults and helpers. */
  people: readonly Person[];
  /** Who is chosen when the form opens. */
  chosen: readonly string[];
  today: string;
  onClose: () => void;
  host?: FormHost;
}

/** "Jelle is away on these days.", "Oma and Opa are away on these days.", or the question when nobody is chosen. */
function awaySentence(names: readonly string[]): string {
  if (names.length === 0) return 'Who is away?';
  return `${joinNames(names)} ${names.length === 1 ? 'is' : 'are'} away on these days.`;
}

const AWAY_FIELDS = { from: 'Choose the first day away.', to: 'The last day must be on or after the first.', people: 'Choose who is away.' };

export function AwayForm({ people, chosen, today, onClose, host }: Props) {
  const [who, setWho] = useState<readonly string[]>(chosen);
  const [from, setFrom] = useState(today);
  const [to, setTo] = useState(today);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const refused = useRefusedField(AWAY_FIELDS);
  const picked = people.filter((p) => who.includes(p.id));
  const toggle = (id: string) => setWho((now) => (now.includes(id) ? now.filter((x) => x !== id) : [...now, id]));
  const save = async () => {
    setBusy(true);
    setError('');
    try {
      await useCareStore.getState().addAway({ people: picked.map((p) => p.id), from, to });
      onClose();
    } catch (failure) {
      setError(refused.fail(failure, 'Could not save the away days.') ?? '');
      setBusy(false);
    }
  };
  return (
    <CareFormFrame onClose={onClose} title="Away days" host={host}>
      <form
        className="flex flex-col gap-3.5"
        onSubmit={(event) => {
          event.preventDefault();
          void save();
        }}
      >
        <RefusedGroup refused={refused} names={['people']} label="Who is away" className="flex items-center gap-3 text-[13px] text-[var(--ink-2)]">
          <span>Who</span>
          <PersonToggles people={people} selected={who} onToggle={toggle} label="Who is away" />
        </RefusedGroup>
        <p className="text-[13.5px] text-[var(--ink-2)]">{awaySentence(picked.map((p) => p.name))}</p>
        <RefusedGroup refused={refused} names={['from', 'to']} label="Away from and to">
          <DateRangeFields from={from} to={to} today={today} min={today} onChange={(range) => { if (range.from) setFrom(range.from); if (range.to) setTo(range.to); }} />
        </RefusedGroup>
        {error ? (
          <p role="alert" className="text-[13px] text-[var(--ink)]">
            {error}
          </p>
        ) : null}
        <div className="flex justify-end gap-2">
          <button type="button" onClick={onClose} className={QUIET}>
            Cancel
          </button>
          <button type="submit" disabled={busy || picked.length === 0 || from === '' || to < from} className={PRIMARY}>
            Save away days
          </button>
        </div>
      </form>
    </CareFormFrame>
  );
}
