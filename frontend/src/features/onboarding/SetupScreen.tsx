/**
 * @file SetupScreen.tsx
 * @description First run, shown while the server has no household: name the household, pick its time zone (the browser's by default), set up the admin (name, e-mail, a password of at least 10 characters, typed twice) and, if you like, list the other people with their roles. The one-time setup secret the server printed at start comes from the link (`#setup=`) or is pasted into its field. One POST to /api/setup creates all of it and signs the admin in, and the admin goes on to onboarding to bring in their own mail, calendar and contacts.
 * Used by: the root layout while the phase is `setup`.
 */
import { useMemo, useState, type FormEvent } from 'react';
import { useNavigate } from '@tanstack/react-router';
import { Button, ChromeIcon, Input, Select, toastError, type SelectOption } from '@frameer/components';
import { postSetup } from '@/api';
import { FormError } from '@frameer/shell/parts';
import { AuthShell } from '@/features/auth/AuthShell';
import { EMPTY_DRAFT, PERSON_FIELDS, draftProblem, draftToPerson, type PersonDraft } from '@/lib/personDraft';
import { takeSetupSecret } from '@/lib/setupLink';
import { useAuthStore } from '@/stores/authStore';
import { useHouseholdStore } from '@/stores/householdStore';
import { NewPersonFields } from '@/ui/NewPersonFields';
import { RefusedNote } from '@/ui/RefusedNote';
import { useRefusedField } from '@/ui/useRefusedField';

const MIN_PASSWORD = 10;

/** What a refused field means (POST /api/setup names it with its part of the body); a listed person's are `people.<n>.` in the order sent. */
function setupFields(listed: number): Record<string, string> {
  const fields: Record<string, string> = {
    'household.name': 'Give the household a name of up to 100 characters.',
    'household.timeZone': 'Pick a time zone from the list.',
    'admin.name': 'Enter your name, up to 100 characters.',
    'admin.email': 'Enter your whole e-mail address, such as you@example.org.',
    'admin.password': `Choose a password of ${MIN_PASSWORD} to 71 characters.`,
  };
  for (let n = 0; n < listed; n += 1) {
    for (const [name, sentence] of Object.entries(PERSON_FIELDS)) fields[`people.${n}.${name}`] = sentence;
  }
  return fields;
}

/** The zones the browser knows, with the household's own first. */
function zoneOptions(current: string): SelectOption[] {
  const all = typeof Intl.supportedValuesOf === 'function' ? Intl.supportedValuesOf('timeZone') : [];
  const zones = all.includes(current) ? all : [current, ...all];
  return zones.map((zone) => ({ value: zone, label: zone.replace(/_/g, ' ') }));
}

export function SetupScreen() {
  const navigate = useNavigate();
  const detected = useMemo(() => Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC', []);
  const zones = useMemo(() => zoneOptions(detected), [detected]);
  const [householdName, setHouseholdName] = useState('');
  const [timeZone, setTimeZone] = useState(detected);
  const [adminName, setAdminName] = useState('');
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [repeat, setRepeat] = useState('');
  const [people, setPeople] = useState<PersonDraft[]>([]);
  const [secret, setSecret] = useState(takeSetupSecret);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const isListed = (p: PersonDraft) => p.name.trim() !== '' || p.birthDate !== '' || p.schoolGroup !== '';
  const fields = useMemo(() => setupFields(people.length), [people.length]);
  const refused = useRefusedField(fields);

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    setError(null);
    if (password.length < MIN_PASSWORD) return setError(`The password needs at least ${MIN_PASSWORD} characters`);
    if (password !== repeat) return setError('The two passwords do not match');
    const listed = people.filter(isListed);
    for (const person of listed) {
      const problem = draftProblem(person);
      if (problem) return setError(problem);
    }
    setBusy(true);
    try {
      const household = await postSetup({
        household: { name: householdName.trim(), timeZone },
        admin: { name: adminName.trim(), email: email.trim().toLowerCase(), password },
        people: listed.map(draftToPerson),
      }, secret);
      useHouseholdStore.getState().setHousehold(household);
      useAuthStore.getState().adoptSession();
      // The admin is offered onboarding too, as an invited adult is.
      await navigate({ to: '/onboarding' });
    } catch (err) {
      const message = refused.fail(err, 'Setup failed');
      setError(message);
      if (message) toastError(message);
    } finally {
      setBusy(false);
    }
  };

  const ready = householdName.trim() !== '' && adminName.trim() !== '' && email.trim() !== '' && password !== '' && repeat !== '' && secret.trim() !== '';

  return (
    <AuthShell title="Welcome to Harbour" subtitle="Name your household and set yourself up as its admin. Everyone else joins by invitation.">
      <form onSubmit={(e) => void submit(e)} className="space-y-4" aria-label="Set up Harbour">
        <FormError message={error} className="mb-4" />
        <Input {...refused.mark('household.name')} error={refused.said('household.name')} label="Household name" value={householdName} onChange={(e) => setHouseholdName(e.target.value)} placeholder="The Verbeek home" autoComplete="organization" required autoFocus />
        <div>
          <span className="mb-1.5 block text-sm font-medium text-[var(--color-text-primary)]">Time zone</span>
          <Select value={timeZone} onChange={setTimeZone} options={zones} aria-label="Time zone" fullWidth />
          <RefusedNote text={refused.said('household.timeZone')} live />
        </div>
        <div>
          <Input label="Setup secret" value={secret} onChange={(e) => setSecret(e.target.value)} autoComplete="off" autoCapitalize="none" spellCheck={false} required />
          <p className="mt-1 text-xs text-[var(--ink-2)]">
            Only whoever runs this server may set it up. The secret was printed in Harbour&rsquo;s log when it started, as a link ending in <code>#setup=&hellip;</code>; open that link or paste the secret here.
          </p>
        </div>
        <fieldset className="space-y-3 border-0 p-0">
          <legend className="mb-1 text-sm font-semibold text-[var(--ink)]">You, the admin</legend>
          <Input {...refused.mark('admin.name')} error={refused.said('admin.name')} label="Your name" value={adminName} onChange={(e) => setAdminName(e.target.value)} autoComplete="name" required />
          <Input {...refused.mark('admin.email')} error={refused.said('admin.email')} type="email" label="Email address" value={email} onChange={(e) => setEmail(e.target.value)} autoComplete="email" inputMode="email" autoCapitalize="none" spellCheck={false} required />
          <Input {...refused.mark('admin.password')} error={refused.said('admin.password')} type="password" label="Password" value={password} onChange={(e) => setPassword(e.target.value)} autoComplete="new-password" required />
          <Input type="password" label="Repeat the password" value={repeat} onChange={(e) => setRepeat(e.target.value)} autoComplete="new-password" required />
          <p className="text-xs text-[var(--ink-2)]">At least {MIN_PASSWORD} characters.</p>
        </fieldset>
        <fieldset className="space-y-3 border-0 p-0">
          <legend className="mb-1 text-sm font-semibold text-[var(--ink)]">The others at home (optional)</legend>
          {people.map((person, index) => (
            <div key={index} className="space-y-2 rounded-[var(--radius-list)] border border-[var(--line)] p-3">
              <NewPersonFields label={`Person ${index + 1}`} value={person} onChange={(next) => setPeople(people.map((p, i) => (i === index ? next : p)))} refused={refused} prefix={`people.${people.slice(0, index).filter(isListed).length}.`} />
              <Button type="button" variant="secondary" size="sm" onClick={() => setPeople(people.filter((_, i) => i !== index))}>
                Remove person {index + 1}
              </Button>
            </div>
          ))}
          <Button type="button" variant="secondary" size="sm" onClick={() => setPeople([...people, EMPTY_DRAFT])}>
            Add a person
          </Button>
          <p className="text-xs text-[var(--ink-2)]">They get a link to set their own password once you invite them from Settings.</p>
        </fieldset>
        <Button type="submit" variant="primary" size="md" className="w-full" disabled={busy || !ready}>
          {busy ? (
            <>
              <ChromeIcon name="loader" className="h-4 w-4 animate-spin" />
              Setting up…
            </>
          ) : (
            'Create the household'
          )}
        </Button>
      </form>
    </AuthShell>
  );
}
