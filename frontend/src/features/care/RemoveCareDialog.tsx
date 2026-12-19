/**
 * @file RemoveCareDialog.tsx
 * @description Remove care from the plan: care that is running stops from a date ("Stop from", today by default) and the days before it stay as they were; a draft, or care that has not started, is removed whole. The dialog asks the server (a dry run) how many changed drop-offs and pick-ups on later dates go with it and says so.
 * Used by: the plan's care list.
 */
import { useEffect, useState } from 'react';
import { AdaptiveDialog } from '@frameer/components';
import { DateField } from '@frameer/components/ui/date';
import { countChangedOnStop } from '@/api/careApi';
import { dayLabel } from '@/lib/calendarDates';
import { isWhole, type CareSeries } from '@/lib/careSeries';
import { useRefusedField } from '@/ui/useRefusedField';
import { RefusedGroup } from '@/ui/care/RefusedGroup';
import { useCareStore } from '@/stores/careStore';
import { PRIMARY, QUIET } from '@/ui/care/careClasses';


interface Props {
  series: CareSeries;
  /** "Nina · De Berkhof · Mon to Thu, full days" */
  title: string;
  today: string;
  onClose: () => void;
}

export function RemoveCareDialog({ series, title, today, onClose }: Props) {
  const whole = isWhole(series, today);
  const [from, setFrom] = useState(today);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [changed, setChanged] = useState(0);

  // The changed drop-offs and pick-ups on later days that go with the care, asked of the server (a dry run).
  useEffect(() => {
    let live = true;
    const date = whole ? '' : from;
    if (!whole && date === '') return;
    void countChangedOnStop(series.series, date)
      .then((n) => live && setChanged(n))
      .catch(() => live && setChanged(0));
    return () => {
      live = false;
    };
  }, [series.series, whole, from]);
  const goes = changed === 0 ? '' : changed === 1 ? ' 1 changed drop-off or pick-up goes too.' : ` ${changed} changed drop-offs and pick-ups go too.`;

  const refused = useRefusedField({ from: 'Choose the day it stops.', fromDate: 'Choose the day it stops.' });
  const remove = async () => {
    setBusy(true);
    setError('');
    try {
      await useCareStore.getState().removeSeries(series.series, whole ? '' : from);
      onClose();
    } catch (failed) {
      setError(refused.fail(failed, 'Could not remove the care.') ?? '');
      setBusy(false);
    }
  };

  return (
    <AdaptiveDialog onClose={onClose} title="Remove care" size="md">
      <div className="flex flex-col gap-3" data-testid="remove-care">
        <p className="text-[15px] text-[var(--ink)]">{title}</p>
        {whole ? (
          <p className="text-[14px] text-[var(--ink-2)]">{series.draft ? 'This draft is removed from the plan.' : 'This care has not started, so it is removed from the plan whole.'} {goes}</p>
        ) : (
          <>
            <RefusedGroup refused={refused} names={['from', 'fromDate']} label="Stop from">
            <DateField label="Stop from" value={from} today={today} min={today} onChange={(day) => day && setFrom(day)} className="w-[150px]" />
            </RefusedGroup>
            <p className="text-[14px] text-[var(--ink-2)]">{`The care stops on ${from ? dayLabel(from) : 'that day'}; the days before it stay as they were.${goes}`}</p>
          </>
        )}
        {error ? (
          <p role="alert" className="text-[13px] text-[var(--ink)]">
            {error}
          </p>
        ) : null}
        <div className="flex justify-end gap-2">
          <button type="button" onClick={onClose} className={QUIET}>
            Keep it
          </button>
          <button type="button" disabled={busy || (!whole && from === '')} onClick={() => void remove()} className={PRIMARY}>
            {whole ? 'Remove' : 'Stop the care'}
          </button>
        </div>
      </div>
    </AdaptiveDialog>
  );
}
