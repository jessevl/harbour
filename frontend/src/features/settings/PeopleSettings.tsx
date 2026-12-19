/**
 * @file PeopleSettings.tsx
 * @description Settings › People: the household's name and time zone as the first rows (admins change them, HouseholdNameZone), then its people in two groups, Adults (an Admin or a Member, who sign in) and Kids (profiles that never sign in), one row each with the avatar, the name and what they are. For an admin a person's row opens in place: Invite for an adult with no sign-in yet (an invitation link with Copy), and PersonEditor (what they are, a kid's birth date and group, Remove). Add a person is the last row and opens its form in place (name, Admin, Member or Kid, for a kid a birth date and a group); typed text asks before the page is left. Admins see a line when the server address is unset or not the one this browser uses (ServerAddressNotice). Under Yard adults are Yard's: their rows only show them, and adding one leads to Yard; kids are still added here. A kid has no invitation, no e-mail and no device.
 * Used by: the settings page.
 */
import { useRef, useState } from 'react';
import { Input, toastError, toastSuccess } from '@frameer/components';
import { ChromeIcon } from '@frameer/components/ui/ChromeIcons';
import { ManagedByYard } from '@frameer/shell/parts';
import { createInvitation, createPerson, type Person } from '@/api';
import { EMPTY_DRAFT, PERSON_FIELDS, draftProblem, draftToPerson, roleLabel, type PersonDraft } from '@/lib/personDraft';
import { requestErrorMessage } from '@/stores/authStore';
import { useHouseholdStore } from '@/stores/householdStore';
import { useMePerson } from '@/stores/mePerson';
import { useSuiteInfo } from '@/stores/suiteStore';
import { NewPersonFields } from '@/ui/NewPersonFields';
import { PersonAvatar } from '@/ui/PersonAvatar';
import { Group, Note, Row } from '@frameer/settings';
import { ROW_BUTTON, SAVE_BUTTON } from '@frameer/settings';
import { useUnsavedText } from '@/ui/unsavedText';
import { useRefusedField } from '@/ui/useRefusedField';
import { HouseholdRows } from './HouseholdNameZone';
import { PersonEditor } from './PersonEditor';
import { ServerAddressNotice } from './ServerAddressNotice';

/** "Works until 9 November." for the invitation link's end. */
function expiryText(expiresAt: string): string {
  const date = new Date(expiresAt);
  return Number.isNaN(date.getTime()) ? '' : `Works until ${date.toLocaleDateString('en-GB', { day: 'numeric', month: 'long' })}.`;
}

function Invitation({ person }: { person: Person }) {
  const [busy, setBusy] = useState(false);
  const [link, setLink] = useState<{ url: string; expiresAt: string } | null>(null);
  const [copied, setCopied] = useState(false);
  const input = useRef<HTMLInputElement>(null);
  const invite = async () => {
    setBusy(true);
    try {
      setLink(await createInvitation(person.id));
      setCopied(false);
    } catch (error) {
      toastError(requestErrorMessage(error, 'Could not make an invitation link'));
    } finally {
      setBusy(false);
    }
  };
  const copy = async (url: string) => {
    try {
      await navigator.clipboard.writeText(url);
      setCopied(true);
      toastSuccess('Invitation link copied');
    } catch {
      // No clipboard permission (plain http on the LAN): select the text so Ctrl+C works.
      input.current?.select();
      toastError('Could not copy. The link is selected: press Ctrl+C.');
    }
  };
  if (!link) {
    return (
      <button type="button" className={SAVE_BUTTON} disabled={busy} onClick={() => void invite()} aria-label={`Invite ${person.name}`}>
        Invite
      </button>
    );
  }
  return (
    <div className="space-y-1.5">
      <div className="flex items-end gap-2">
        <div className="min-w-0 flex-1">
          <Input ref={input} label="Invitation link" readOnly value={link.url} onFocus={(event) => event.currentTarget.select()} />
        </div>
        <button type="button" className={ROW_BUTTON} onClick={() => void copy(link.url)}>
          <ChromeIcon name={copied ? 'check' : 'copy'} className="mr-1 h-4 w-4" />
          {copied ? 'Copied' : 'Copy'}
        </button>
      </div>
      <p className="text-xs text-[var(--ink-2)]">
        Send it yourself. {expiryText(link.expiresAt)}{' '}
        <button type="button" className="underline underline-offset-2" disabled={busy} onClick={() => void invite()}>
          New link
        </button>
      </p>
    </div>
  );
}

/** What a person's row says under the name: what they are, and the group or whether they sign in. */
function personHint(person: Person, yard: boolean): string {
  const kind = roleLabel(person.role, person.admin);
  if (person.role === 'kid') return person.schoolGroup ? `${kind} · ${person.schoolGroup}` : kind;
  return `${kind} · ${yard ? 'Signs in with Yard' : person.hasSignIn ? 'Can sign in' : 'No sign-in yet'}`;
}

/** `yard`: this adult is Yard's to change: the row only shows them. `kidsOnly`: the editor leaves the role alone. */
function PersonRow({ person, admin, isMe, yard, kidsOnly }: { person: Person; admin: boolean; isMe: boolean; yard: boolean; kidsOnly: boolean }) {
  const [open, setOpen] = useState(false);
  const lead = <PersonAvatar initial={person.initial} hue={person.hue} size={32} />;
  const label = (
    <>
      {person.name}
      {isMe ? <span className="text-[var(--ink-2)]"> (you)</span> : null}
    </>
  );
  if (!admin || yard) return <Row lead={lead} label={label} hint={personHint(person, yard)} testId="person-row" />;
  return (
    <Row lead={lead} label={label} name={`Change ${person.name}`} hint={personHint(person, yard)} open={open} onOpenChange={setOpen} testId="person-row">
      {person.role === 'adult' && !person.hasSignIn ? <Invitation person={person} /> : null}
      <PersonEditor person={person} isMe={isMe} onDone={() => setOpen(false)} kidsOnly={kidsOnly} />
    </Row>
  );
}

/** `kidsOnly`: adults come from Yard on a managed Harbour, so only a kid is added. */
function AddPerson({ kidsOnly }: { kidsOnly: boolean }) {
  const [open, setOpen] = useState(false);
  const empty: PersonDraft = kidsOnly ? { ...EMPTY_DRAFT, role: 'kid' } : EMPTY_DRAFT;
  const [draft, setDraft] = useState<PersonDraft>(empty);
  const [busy, setBusy] = useState(false);
  const refused = useRefusedField(PERSON_FIELDS);
  const refresh = useHouseholdStore((s) => s.refresh);
  useUnsavedText('add-person', open && (draft.name !== '' || draft.birthDate !== '' || draft.schoolGroup !== ''));
  const title = kidsOnly ? 'Add kid' : 'Add a person';

  const submit = async () => {
    const problem = draftProblem(draft);
    if (problem) return toastError(problem);
    setBusy(true);
    try {
      await createPerson(draftToPerson(draft));
      await refresh();
      toastSuccess(`${draft.name.trim()} added`);
      setDraft(empty);
      setOpen(false);
    } catch (error) {
      const words = refused.fail(error, 'Could not add the person');
      if (words) toastError(words);
    } finally {
      setBusy(false);
    }
  };

  return (
    <Row line="plus" label={title} open={open} onOpenChange={setOpen}>
      <form
        onSubmit={(event) => {
          event.preventDefault();
          void submit();
        }}
        className="space-y-3"
        aria-label={title}
      >
        <NewPersonFields label={kidsOnly ? 'New kid' : 'New person'} value={draft} onChange={setDraft} withAdmin={!kidsOnly} kidsOnly={kidsOnly} refused={refused} />
        <div className="flex justify-end gap-2">
          <button
            type="button"
            className={ROW_BUTTON}
            onClick={() => {
              setOpen(false);
              setDraft(empty);
            }}
          >
            Cancel
          </button>
          <button type="submit" className={SAVE_BUTTON} disabled={busy || draft.name.trim() === ''}>
            {busy ? 'Adding…' : kidsOnly ? 'Add kid' : 'Add'}
          </button>
        </div>
      </form>
    </Row>
  );
}

export function PeopleSettings() {
  const household = useHouseholdStore((s) => s.household);
  const error = useHouseholdStore((s) => s.error);
  const me = useMePerson();
  const admin = me?.admin === true;
  const suite = useSuiteInfo();
  const managed = suite.managed;

  if (household === null) return <Note role={error ? 'alert' : 'status'}>{error ?? 'Loading the household…'}</Note>;
  const adults = household.people.filter((p) => p.role === 'adult');
  const kids = household.people.filter((p) => p.role === 'kid');
  const row = (person: Person, yard: boolean) => <PersonRow key={person.id} person={person} admin={admin} isMe={person.id === me?.id} yard={yard} kidsOnly={managed} />;

  return (
    <div className="space-y-6" data-testid="people-settings">
      {admin ? <ServerAddressNotice /> : null}
      <Group label="Household">
        <HouseholdRows household={household} admin={admin} />
      </Group>
      {managed ? <ManagedByYard things="Adults" href={`${suite.yardUrl}/people`} /> : null}
      <Group title="Adults">
        {adults.map((person) => row(person, managed))}
        {admin && managed ? <Row line="plus" label="Add person in Yard" href={`${suite.yardUrl}/people`} external /> : null}
      </Group>
      <Group title="Kids" foot="Kids never sign in.">
        {kids.map((person) => row(person, false))}
        {admin && managed ? <AddPerson kidsOnly /> : null}
      </Group>
      {admin && !managed ? (
        <Group label="Add">
          <AddPerson kidsOnly={false} />
        </Group>
      ) : null}
      {admin ? null : <Note>Only the household&rsquo;s admins add and change people.</Note>}
    </div>
  );
}
