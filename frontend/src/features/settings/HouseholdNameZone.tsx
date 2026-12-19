/**
 * @file HouseholdNameZone.tsx
 * @description The household's name and time zone as the first two rows of Settings › People. Everyone sees them; admins open a row to change it, each with its own Save (typed text asks before the page is left while it is not saved). A new zone asks first and says what moves ("Events without a time zone and dinners follow the new zone"); then the server rebuilds what followed the old zone as a job, and the row shows how far it is ("Moving the calendar to Europe/London: 214 of 312"). A refused field says why under it.
 * Used by: PeopleSettings.
 */
import { useMemo, useState } from 'react';
import { Input, toastError, toastSuccess } from '@frameer/components';
import { useConfirmStore } from '@frameer/stores/confirmStore';
import { patchHousehold, type Household } from '@/api';
import { followJob, type JobProgress } from '@/api/jobsApi';
import { ZONE_CHANGE_WORDS } from '@/lib/personChange';
import { useHouseholdStore } from '@/stores/householdStore';
import { Row } from '@frameer/settings';
import { SAVE_BUTTON } from '@frameer/settings';
import { useUnsavedText } from '@/ui/unsavedText';
import { useRefusedField } from '@/ui/useRefusedField';

/** What a refused field of the household means (PATCH /api/household names it). */
const HOUSEHOLD_FIELDS = {
  name: 'Give the household a name of up to 100 characters.',
  timeZone: 'Pick a time zone from the list, such as Europe/Amsterdam.',
};

/** The zones this browser knows, UTC included (some browsers leave it out of the list). */
function zoneNames(): string[] {
  const names = Intl.supportedValuesOf('timeZone');
  return names.includes('UTC') ? names : [...names, 'UTC'];
}

function progressText(zone: string, progress: JobProgress): string {
  if (progress.state === 'pending') return `Moving the calendar to ${zone}: waiting to start…`;
  if (progress.total > 0) return `Moving the calendar to ${zone}: ${progress.done.toLocaleString('en-GB')} of ${progress.total.toLocaleString('en-GB')}`;
  return `Moving the calendar to ${zone}…`;
}

/** One typed field of the household with its Save. */
function Field({ field, label, saved, list, busy, refused, onSave }: { field: 'name' | 'timeZone'; label: string; saved: string; list?: string; busy: boolean; refused: ReturnType<typeof useRefusedField>; onSave: (value: string) => void }) {
  const [value, setValue] = useState(saved);
  const dirty = value.trim() !== saved;
  useUnsavedText(`household-${field}`, dirty);
  return (
    <form
      aria-label={label}
      className="flex items-end gap-2"
      onSubmit={(event) => {
        event.preventDefault();
        onSave(value.trim());
      }}
    >
      <div className="min-w-0 flex-1">
        <Input {...refused.mark(field)} error={refused.said(field)} label={label} value={value} onChange={(e) => setValue(e.target.value)} list={list} autoComplete="off" spellCheck={false} disabled={busy} />
      </div>
      <button type="submit" className={SAVE_BUTTON} disabled={busy || !dirty}>
        {busy ? 'Saving…' : 'Save'}
      </button>
    </form>
  );
}

export function HouseholdRows({ household, admin }: { household: Household; admin: boolean }) {
  const [busy, setBusy] = useState(false);
  const [opened, setOpened] = useState<'name' | 'zone' | null>(null);
  const refused = useRefusedField(HOUSEHOLD_FIELDS);
  const [moving, setMoving] = useState<{ zone: string; progress: JobProgress } | null>(null);
  const setHousehold = useHouseholdStore((s) => s.setHousehold);
  const refresh = useHouseholdStore((s) => s.refresh);
  const zones = useMemo(() => zoneNames(), []);

  const send = async (patch: { name?: string; timeZone?: string }) => {
    setBusy(true);
    try {
      const { household: saved, zoneJob } = await patchHousehold(patch);
      setHousehold(saved);
      setOpened(null);
      if (!zoneJob) {
        toastSuccess('Household saved');
        return;
      }
      setMoving({ zone: saved.timeZone, progress: { state: 'pending', done: 0, total: 0, error: '' } });
      await followJob(zoneJob, (progress) => setMoving({ zone: saved.timeZone, progress }));
      toastSuccess(`The calendar follows ${saved.timeZone} now`);
      await refresh();
    } catch (error) {
      const words = refused.fail(error, 'Could not save the household');
      if (words) toastError(words);
    } finally {
      setMoving(null);
      setBusy(false);
    }
  };

  const saveName = (name: string) => {
    if (name === '') return toastError('Give the household a name');
    void send({ name });
  };
  const saveZone = (zone: string) => {
    if (!zones.includes(zone)) return toastError('Pick a time zone from the list, such as Europe/Amsterdam');
    const [first, ...rest] = ZONE_CHANGE_WORDS;
    useConfirmStore.getState().requestConfirm({
      title: `Change the time zone to ${zone}?`,
      message: first ?? '',
      children: (
        <ul className="list-disc space-y-1 pl-5 text-sm text-[var(--ink-2)]">
          {rest.map((line) => (
            <li key={line}>{line}</li>
          ))}
        </ul>
      ),
      confirmLabel: 'Change the time zone',
      variant: 'warning',
      onConfirm: () => void send({ timeZone: zone }),
    });
  };
  const name = household.name || 'Household';
  const zoneValue = moving ? <span role="status">{progressText(moving.zone, moving.progress)}</span> : household.timeZone;

  if (!admin) {
    return (
      <>
        <Row line="home" label="Household" value={name} />
        <Row line="globe" label="Time zone" value={zoneValue} />
      </>
    );
  }
  return (
    <>
      <Row line="home" label="Household" value={name} open={opened === 'name'} onOpenChange={(on) => setOpened(on ? 'name' : null)}>
        <Field key={household.name} field="name" label="Household name" saved={household.name} busy={busy} refused={refused} onSave={saveName} />
      </Row>
      <Row line="globe" label="Time zone" hint="Days, dinners and care follow it" value={zoneValue} open={opened === 'zone'} onOpenChange={(on) => setOpened(on ? 'zone' : null)}>
        <Field key={household.timeZone} field="timeZone" label="Time zone" saved={household.timeZone} list="household-zones" busy={busy} refused={refused} onSave={saveZone} />
        <datalist id="household-zones">
          {zones.map((z) => (
            <option key={z} value={z} />
          ))}
        </datalist>
      </Row>
    </>
  );
}
