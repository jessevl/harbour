/**
 * @file ProfileSettings.tsx
 * @description Settings › Profile: who you are, as a card with your avatar, name and address and Sign out, then one group of rows that each open in place: the name (typed, so it has its own Save, and asks before the page is left while it is not saved), the initial (picked from the letters of your name; it saves at once) and the colour (saves at once). A field the server refuses says why under it. Under Yard the name and the address are Yard's: they show as rows leading there, and the initial and colour stay here. "Finish setting up" leads the page while onboarding is not done. The password and sign-in are on Sign-in and security.
 * Used by: the settings page.
 */
import { useState } from 'react';
import { Button, Input, toastError, toastSuccess } from '@frameer/components';
import { ManagedByYard } from '@frameer/shell/parts';
import { patchPerson, type PersonPatch } from '@/api';
import { useAuthStore } from '@/stores/authStore';
import { useHouseholdStore } from '@/stores/householdStore';
import { useMePerson } from '@/stores/mePerson';
import { useSuiteInfo } from '@/stores/suiteStore';
import { HuePicker } from '@/ui/HuePicker';
import { PersonAvatar } from '@/ui/PersonAvatar';
import { Group, Row } from '@frameer/settings';
import { SAVE_BUTTON } from '@frameer/settings';
import { useUnsavedText } from '@/ui/unsavedText';
import { useRefusedField } from '@/ui/useRefusedField';
import { FinishSetupCard } from './FinishSetupCard';
import { initialChoices } from './settingsHelpers';

/** What a refused field of the profile means (PATCH /api/household/people/{id} names it). */
const PROFILE_FIELDS = {
  name: 'Enter a name of up to 100 characters.',
  initial: 'Use at most four letters for the initial.',
};

function NameForm({ name, onSave, busy, refused }: { name: string; onSave: (name: string) => Promise<boolean>; busy: boolean; refused: ReturnType<typeof useRefusedField> }) {
  const [typed, setTyped] = useState(name);
  const dirty = typed.trim() !== name;
  useUnsavedText('profile-name', dirty);
  return (
    <form
      aria-label="Your name"
      className="flex items-end gap-2"
      onSubmit={(event) => {
        event.preventDefault();
        if (typed.trim() === '') return void toastError('Enter a name');
        void onSave(typed.trim());
      }}
    >
      <div className="min-w-0 flex-1">
        <Input {...refused.mark('name')} error={refused.said('name')} label="Name" value={typed} onChange={(event) => setTyped(event.target.value)} autoComplete="name" />
      </div>
      <button type="submit" className={SAVE_BUTTON} disabled={busy || !dirty || typed.trim() === ''}>
        {busy ? 'Saving…' : 'Save'}
      </button>
    </form>
  );
}

export function ProfileSettings() {
  const person = useMePerson();
  const signOut = useAuthStore((s) => s.signOut);
  const refresh = useHouseholdStore((s) => s.refresh);
  const suite = useSuiteInfo();
  const refused = useRefusedField(PROFILE_FIELDS);
  const [busy, setBusy] = useState(false);
  const [nameOpen, setNameOpen] = useState(false);
  if (!person) return null;
  const yardAccount = `${suite.yardUrl}/account`;

  /** Saves at once; true when it worked. A refused field says why under itself, anything else in a toast. */
  const save = async (patch: PersonPatch): Promise<boolean> => {
    setBusy(true);
    try {
      await patchPerson(person.id, patch);
      await refresh();
      toastSuccess('Saved');
      return true;
    } catch (error) {
      const words = refused.fail(error, 'Could not save the profile');
      if (words) toastError(words);
      return false;
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="space-y-6" data-testid="account-settings">
      <FinishSetupCard />
      <div className="flex items-center gap-4 rounded-2xl bg-[var(--paper)] p-4 shadow-[0_0_0_1px_var(--line)]">
        <PersonAvatar initial={person.initial} hue={person.hue} size={56} />
        <div className="min-w-0 flex-1">
          <p className="truncate text-[17px] font-[650] text-[var(--ink)]">{person.name}</p>
          <p className="truncate text-[13px] text-[var(--ink-2)]" data-testid="signed-in-as">
            {person.email}
          </p>
        </div>
        <Button type="button" variant="secondary" size="sm" onClick={signOut} className="max-sm:h-11">
          Sign out
        </Button>
      </div>

      {suite.managed ? (
        <div className="space-y-2">
          <ManagedByYard things="Your name and address" verb="are" href={yardAccount} />
          <Group label="Kept in Yard">
            <Row line="rename" label="Name" hint="Change in Yard" value={person.name} href={yardAccount} external testId="locked-row" />
            <Row line="mail" label="E-mail address" hint="Change in Yard" value={person.email} href={yardAccount} external testId="locked-row" />
          </Group>
        </div>
      ) : null}

      <Group label="Profile">
        {suite.managed ? null : (
          <Row line="rename" label="Name" value={person.name} open={nameOpen} onOpenChange={setNameOpen}>
            <NameForm key={person.name} name={person.name} busy={busy} refused={refused} onSave={async (name) => (await save({ name })) && (setNameOpen(false), true)} />
          </Row>
        )}
        <Row line="text" label="Initial" value={person.initial}>
          <div className="flex flex-wrap gap-1.5" role="radiogroup" aria-label="Initial">
            {initialChoices(person.name, person.initial).map((choice) => (
              <button
                key={choice}
                type="button"
                role="radio"
                aria-checked={choice === person.initial}
                aria-label={choice}
                disabled={busy}
                onClick={() => choice !== person.initial && void save({ initial: choice })}
                className={`flex h-11 w-11 items-center justify-center rounded-full outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] ${choice === person.initial ? 'shadow-[0_0_0_2px_var(--coral)]' : ''}`}
              >
                <PersonAvatar initial={choice} hue={person.hue} size={36} />
              </button>
            ))}
          </div>
          {refused.said('initial') ? <p className="text-sm font-medium text-[var(--color-state-error)]">{refused.said('initial')}</p> : null}
        </Row>
        <Row line="palette" label="Colour" value={<PersonAvatar initial={person.initial} hue={person.hue} size={22} />}>
          <HuePicker label="Your colour" value={person.hue} onChange={(hue) => hue !== person.hue && void save({ hue })} />
        </Row>
      </Group>
    </div>
  );
}
