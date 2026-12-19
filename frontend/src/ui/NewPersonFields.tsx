/**
 * @file NewPersonFields.tsx
 * @description The fields for one person to add: name, a kind (Member or Kid; with `withAdmin` also Admin), and for a kid a birth date and a group. A kid is a profile that never signs in. Used for each row of the first run's list of people and for the add-a-person form in Settings. With `refused` the name and the group are marked when the server refuses them (`prefix` is the row's part of the body, "people.1." on the first run); the kind and the birth date are chosen from lists that hold only what the server takes.
 * Used by: the setup screen and the People settings page.
 */
import { Input, Select, type SelectOption } from '@frameer/components';
import { DateField } from '@frameer/components/ui/date';
import { useToday } from '@/lib/useToday';
import { KIND_LABELS, kindOf, roleOfKind, type PersonDraft, type PersonKind } from '@/lib/personDraft';
import type { RefusedField } from '@/ui/useRefusedField';

const kindOptions = (withAdmin: boolean): SelectOption[] => (withAdmin ? (['member', 'admin', 'kid'] as const) : (['member', 'kid'] as const)).map((kind) => ({ value: kind, label: KIND_LABELS[kind] }));

interface Props {
  value: PersonDraft;
  onChange: (value: PersonDraft) => void;
  label: string;
  withAdmin?: boolean;
  refused?: Pick<RefusedField, 'mark' | 'said'>;
  prefix?: string;
  /** Only a kid is added (a managed Harbour: adults come from Yard); the role choice is left out. */
  kidsOnly?: boolean;
}

export function NewPersonFields({ value, onChange, label, withAdmin = false, refused, prefix = '', kidsOnly = false }: Props) {
  const today = useToday();
  const set = <K extends keyof PersonDraft>(key: K, next: PersonDraft[K]) => onChange({ ...value, [key]: next });
  return (
    <div className="grid grid-cols-1 gap-3 sm:grid-cols-[minmax(0,1fr)_9rem]">
      <Input {...refused?.mark(`${prefix}name`)} error={refused?.said(`${prefix}name`)} label={`${label}: name`} value={value.name} onChange={(e) => set('name', e.target.value)} placeholder="Name" autoComplete="off" />
      {kidsOnly ? null : (
        <div>
          <span className="mb-1.5 block text-sm font-medium text-[var(--color-text-primary)]">Role</span>
          <Select value={kindOf(value.role, value.admin === true)} onChange={(next) => onChange({ ...value, ...roleOfKind((['admin', 'member', 'kid'] as const).find((k): k is PersonKind => k === next) ?? 'member') })} options={kindOptions(withAdmin)} aria-label={`${label}: role`} fullWidth />
        </div>
      )}
      {value.role === 'kid' ? (
        <>
          <DateField label={`${label}: birth date`} value={value.birthDate || null} today={today} max={today} clearable onChange={(day) => set('birthDate', day ?? '')} />
          <Input {...refused?.mark(`${prefix}schoolGroup`)} error={refused?.said(`${prefix}schoolGroup`)} label={`${label}: group`} value={value.schoolGroup} onChange={(e) => set('schoolGroup', e.target.value)} placeholder="Group 5" autoComplete="off" />
        </>
      ) : null}
      {value.role === 'kid' ? <p className="text-xs text-[var(--ink-2)] sm:col-span-2">A kid is a profile with a calendar, care and a birthday. A kid never signs in.</p> : null}
    </div>
  );
}
