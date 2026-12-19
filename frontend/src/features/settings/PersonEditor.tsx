/**
 * @file PersonEditor.tsx
 * @description Settings › People, for admins, in a person's row: change what a person is (Admin, Member or Kid), a kid's birth date and group, and Remove the person. An adult who signs in cannot become a kid, and a kid becomes an adult only to be invited. A role or admin change and a removal ask first and say what they do (lib/personChange). The owner stays an admin and cannot be removed, nobody removes themselves, and the server refuses anything that would leave the household without an admin.
 * Used by: PeopleSettings (a person's row, opened in place).
 */
import { useEffect, useState } from 'react';
import { Button, Input, Select, toastError, toastSuccess } from '@frameer/components';
import { DateField } from '@frameer/components/ui/date';
import { useConfirmStore } from '@frameer/stores/confirmStore';
import { patchPerson, removePerson, type Person, type PersonPatch, type PersonRole } from '@/api';
import { removalWords, roleChangeWords } from '@/lib/personChange';
import { KIND_LABELS, PERSON_FIELDS, kindOf, roleOfKind, type PersonKind } from '@/lib/personDraft';
import { useToday } from '@/lib/useToday';
import { requestErrorMessage } from '@/stores/authStore';
import { useHouseholdStore } from '@/stores/householdStore';
import { useNavigationBlockerStore } from '@frameer/stores';
import { useRefusedField } from '@/ui/useRefusedField';


function Lines({ lines }: { lines: readonly string[] }) {
  return (
    <ul className="list-disc space-y-1 pl-5 text-sm text-[var(--ink-2)]">
      {lines.map((line) => (
        <li key={line}>{line}</li>
      ))}
    </ul>
  );
}

/** `kidsOnly`: a managed Harbour keeps adults in Yard, so a kid stays a kid and the role choice is left out. */
export function PersonEditor({ person, isMe, onDone, kidsOnly = false }: { person: Person; isMe: boolean; onDone: () => void; kidsOnly?: boolean }) {
  const today = useToday();
  const refresh = useHouseholdStore((s) => s.refresh);
  const [role, setRole] = useState<PersonRole>(person.role === 'kid' ? 'kid' : 'adult');
  const [admin, setAdmin] = useState(person.admin);
  const [birthDate, setBirthDate] = useState(person.birthDate);
  const [group, setGroup] = useState(person.schoolGroup);
  const [busy, setBusy] = useState(false);
  const refused = useRefusedField(PERSON_FIELDS);
  const owner = person.owner === true;
  const nextAdmin = role === 'adult' && admin;
  // An adult who signs in never becomes a kid (a kid has no sign-in); the owner stays an admin.
  const kindOptions = (['member', 'admin', 'kid'] as const).filter((kind) => kind !== 'kid' || !person.hasSignIn).map((kind) => ({ value: kind, label: KIND_LABELS[kind] }));
  const patch: PersonPatch = {
    ...(role !== person.role ? { role } : {}),
    ...(nextAdmin !== person.admin ? { admin: nextAdmin } : {}),
    ...(role === 'kid' && birthDate !== person.birthDate ? { birthDate } : {}),
    ...(role === 'kid' && group.trim() !== person.schoolGroup ? { schoolGroup: group.trim() } : {}),
  };
  const dirty = Object.keys(patch).length > 0;

  useEffect(() => {
    const { setDirty, clearDirty } = useNavigationBlockerStore.getState();
    const key = `person-${person.id}`;
    setDirty(key, dirty);
    return () => clearDirty(key);
  }, [dirty, person.id]);

  const send = async () => {
    setBusy(true);
    try {
      await patchPerson(person.id, patch);
      await refresh();
      toastSuccess(`${person.name} saved`);
      onDone();
    } catch (error) {
      const words = refused.fail(error, `Could not change ${person.name}`);
      if (words) toastError(words);
    } finally {
      setBusy(false);
    }
  };

  const save = () => {
    const lines = roleChangeWords(person, role, admin);
    if (lines.length === 0) return void send();
    useConfirmStore.getState().requestConfirm({
      title: role !== person.role ? `Make ${person.name} ${role === 'adult' ? (admin ? 'an admin' : 'a member') : 'a kid'}?` : nextAdmin ? `Make ${person.name} an admin?` : `Make ${person.name} a member?`,
      message: 'This changes what they can do and see:',
      children: <Lines lines={lines} />,
      confirmLabel: 'Change',
      variant: 'warning',
      onConfirm: () => void send(),
    });
  };

  const remove = () => {
    useConfirmStore.getState().requestConfirm({
      title: `Remove ${person.name}?`,
      message: `${person.name} leaves the household:`,
      children: <Lines lines={removalWords(person)} />,
      confirmLabel: `Remove ${person.name}`,
      variant: 'danger',
      onConfirm: () => {
        setBusy(true);
        removePerson(person.id)
          .then(async () => {
            await refresh();
            toastSuccess(`${person.name} removed`);
          })
          .catch((error: unknown) => {
            toastError(requestErrorMessage(error, `Could not remove ${person.name}`));
            setBusy(false);
          });
      },
    });
  };

  return (
    <form
      aria-label={`Change ${person.name}`}
      className="space-y-3"
      onSubmit={(event) => {
        event.preventDefault();
        save();
      }}
    >
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
        {kidsOnly ? null : (
        <div>
          <span className="mb-1.5 block text-sm font-medium text-[var(--color-text-primary)]">Role</span>
          <Select
            value={kindOf(role, admin)}
            onChange={(next) => {
              const kind = (['admin', 'member', 'kid'] as const).find((k): k is PersonKind => k === next) ?? 'member';
              const chosen = roleOfKind(kind);
              setRole(chosen.role);
              setAdmin(chosen.admin);
            }}
            options={kindOptions}
            aria-label={`${person.name}: role`}
            fullWidth
            disabled={owner || busy}
          />
        </div>
        )}
        {role === 'adult' ? <p className="self-end pb-2 text-xs text-[var(--ink-2)]">{admin ? 'Changes the household and its people.' : 'Uses Harbour; does not change the household.'}</p> : null}
        {role === 'kid' ? (
          <>
            <DateField label={`${person.name}: birth date`} value={birthDate || null} today={today} max={today} clearable onChange={(day) => setBirthDate(day ?? '')} />
            <Input {...refused.mark('schoolGroup')} error={refused.said('schoolGroup')} label={`${person.name}: group`} value={group} onChange={(e) => setGroup(e.target.value)} placeholder="Group 5" autoComplete="off" disabled={busy} />
          </>
        ) : null}
      </div>
      {owner ? <p className="text-xs text-[var(--ink-2)]">The owner stays an admin and cannot be removed.</p> : null}
      <div className="flex flex-wrap items-center justify-between gap-2">
        {!owner && !isMe ? (
          <Button type="button" variant="secondary" size="sm" disabled={busy} onClick={remove}>
            Remove {person.name}…
          </Button>
        ) : (
          <span />
        )}
        <div className="flex gap-2">
          <Button type="button" variant="secondary" size="sm" disabled={busy} onClick={onDone}>
            Cancel
          </Button>
          <Button type="submit" variant="primary" size="sm" disabled={busy || !dirty}>
            {busy ? 'Saving…' : 'Save'}
          </Button>
        </div>
      </div>
    </form>
  );
}
