/**
 * @file SwapForm.tsx
 * @description Swap this day: pick another care day of the week and the block moves there with the same times and handoffs. Swaps are unlimited. When the new day already holds care of the child that would overlap, the server answers with the clashes; the form names what would be replaced and swaps only after the person confirms.
 * Used by: the calendar's care day panel (in its side panel).
 */
import { useState } from 'react';
import { conflictOf, getDay } from '@/api/careApi';
import type { CareBlock } from '@/api/careTypes';
import { dayLabel, longDayLabel, weekdayShort } from '@/lib/calendarDates';
import { OUTLINE, PRIMARY, QUIET } from '@/ui/care/careClasses';
import { CareFormFrame, type FormHost } from './CareFormFrame';
import { joinNames, kindNames, kindWords, peopleById as indexPeople } from '@/ui/care/careWords';
import { useRefusedField } from '@/ui/useRefusedField';
import { RefusedGroup } from './RefusedGroup';
import { useCareStore } from '@/stores/careStore';
import type { Person } from '@/api/types';

interface Props {
  block: CareBlock;
  childName: string;
  date: string;
  /** The week's care days to choose from. */
  days: readonly string[];
  people: readonly Person[];
  onClose: () => void;
  host?: FormHost;
}

interface Pending {
  to: string;
  replaces: string[];
  words: string;
}

const SWAP_FIELDS = { to: 'Choose another care day of this week.', from: 'This day cannot be swapped.', rule: 'This care does not run for the child on that day.' };

export function SwapForm({ block, childName, date, days, people, onClose, host }: Props) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const refused = useRefusedField(SWAP_FIELDS);
  const [pending, setPending] = useState<Pending | null>(null);
  const index = indexPeople(people);

  const swap = async (to: string, replaces?: string[]) => {
    if (block.rule === null) return;
    setBusy(true);
    setError('');
    try {
      await useCareStore.getState().swap({ child: block.child, rule: block.rule, from: date, to, ...(replaces ? { replaces } : {}) });
      onClose();
    } catch (failure) {
      const conflict = conflictOf(failure);
      if (conflict && conflict.clashes.length > 0 && !replaces) {
        const rules = [...new Set(conflict.clashes.map((c) => c.with))];
        const day = await getDay(to).catch(() => null);
        const held = (day?.blocks ?? []).filter((b) => b.child === block.child && b.rule !== null && rules.includes(b.rule));
        const words = joinNames(held.map((b) => `${kindWords(b.kind, kindNames(index, b.people), 'short')} ${b.from}–${b.to}`));
        setPending({ to, replaces: rules, words: words || 'the care already planned' });
      } else {
        setError(conflict ? 'That day already has other care at that time. Choose another day.' : (refused.fail(failure, 'Could not swap the day.') ?? ''));
      }
      setBusy(false);
    }
  };

  return (
    <CareFormFrame onClose={onClose} title={`Swap ${dayLabel(date)}`} host={host}>
      <div className="flex flex-col gap-3.5">
        {pending ? (
          <>
            <p className="text-[13.5px] text-[var(--ink)]" data-testid="swap-clash">
              {childName} already has {pending.words} on {longDayLabel(pending.to)}. Swapping replaces it.
            </p>
            <div className="flex items-center justify-end gap-2">
              <button type="button" onClick={() => setPending(null)} className={QUIET}>
                Back
              </button>
              <button type="button" disabled={busy} onClick={() => void swap(pending.to, pending.replaces)} className={PRIMARY}>
                Replace and swap
              </button>
            </div>
          </>
        ) : (
          <>
            <p className="text-[13.5px] text-[var(--ink-2)]">
              {childName}’s {kindWords(block.kind, kindNames(index, block.people), 'short').toLowerCase()} on {longDayLabel(date)} moves to the day you pick, with the same times and handoffs.
            </p>
            <RefusedGroup refused={refused} names={['to', 'from', 'rule']} label="Days to swap to">
            <ul aria-label="Days to swap to" className="flex flex-wrap gap-2">
              {days
                .filter((d) => d !== date)
                .map((d) => (
                  <li key={d}>
                    <button type="button" disabled={busy || block.rule === null} onClick={() => void swap(d)} aria-label={longDayLabel(d)} className={OUTLINE}>
                      {weekdayShort(d)}
                    </button>
                  </li>
                ))}
            </ul>
            </RefusedGroup>
            {block.rule === null ? <p className="text-[13px] text-[var(--ink-2)]">This block is a one-off change, so it cannot be swapped.</p> : null}
            {error ? (
              <p role="alert" className="text-[13px] text-[var(--ink)]">
                {error}
              </p>
            ) : null}
            <div className="flex justify-end">
              <button type="button" onClick={onClose} className={QUIET}>
                Cancel
              </button>
            </div>
          </>
        )}
      </div>
    </CareFormFrame>
  );
}
