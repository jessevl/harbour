/**
 * @file OnboardingFlow.tsx
 * @description The first-run flow of an adult: Welcome, Email, Calendar, Contacts, Sign in and Done, one card at a time. It is client-orchestrated over the existing endpoints (mail discover, connect, accounts, devices); the server only keeps where the person is: every step is saved with `PUT /api/me/onboarding` (step, status, small choices; never a password) through the onboarding store, so a reload, or another device, resumes. "I'll do this later" saves status `later` at the step and opens the calendar; "Finish setting up" (Settings, the command palette) comes back to that step. "Open Harbour" saves `done`. It reads which sign-ins the admin has set up (`GET /api/connectors/apps`), so Outlook, Work or school and Google say they need the admin first instead of failing at the sign-in; the admin is offered Settings › Connectors, with their place kept. Kids and helpers have nothing to bring in and go straight to the calendar.
 * Used by: routes/onboarding.tsx.
 */
import { useCallback, useEffect, useState } from 'react';
import { useNavigate } from '@tanstack/react-router';
import { ChromeIcon } from '@frameer/components';
import { getApps } from '@/api/connectorsApi';
import type { FamilyLevel } from '@/api/connectorsTypes';
import type { OnboardingStatus } from '@/api/onboardingApi';
import { useHouseholdStore } from '@/stores/householdStore';
import { useMePerson } from '@/stores/mePerson';
import { useOnboardingStore } from '@/stores/onboardingStore';
import {
  ALL_PROVIDERS,
  EMPTY_CHOICES,
  choicesFrom,
  defaultCalendar,
  defaultContacts,
  nextStep,
  pendingTask,
  previousStep,
  providersFrom,
  resumeStep,
  type CalendarChoice,
  type Choices,
  type ContactsChoice,
  type FoundSummary,
  type MailChoice,
  type Providers,
  type Step,
} from './onboardingState';
import { CalendarStep } from './steps/CalendarStep';
import { ContactsStep } from './steps/ContactsStep';
import { DoneStep } from './steps/DoneStep';
import { EmailStep } from './steps/EmailStep';
import { PhoneStep } from './steps/PhoneStep';
import { SignInStep } from './steps/SignInStep';
import { WelcomeStep } from './steps/WelcomeStep';

export function OnboardingFlow({ returnedFlow }: { returnedFlow: string }) {
  const navigate = useNavigate();
  const me = useMePerson();
  const household = useHouseholdStore((s) => s.household);
  const [ready, setReady] = useState(false);
  const [step, setStep] = useState<Step>('welcome');
  const [choices, setChoices] = useState<Choices>(EMPTY_CHOICES);
  // The password typed under Something else: carried in memory to the sign-in, never saved.
  const [password, setPassword] = useState('');
  const [phone, setPhone] = useState(false);
  const [providers, setProviders] = useState<Providers>(ALL_PROVIDERS);
  // The Email card opens at the address screen when a mail sign-in sends the person back to change it.
  const [atAddress, setAtAddress] = useState(false);

  const isAdult = me?.role === 'adult';
  const personId = me?.id ?? '';

  useEffect(() => {
    if (!personId) return;
    if (!isAdult) {
      void navigate({ to: '/calendar', replace: true });
      return;
    }
    let cancelled = false;
    // Which sign-ins the admin set up is known before a card shows, so a sign-in never starts for one that cannot work.
    const apps = getApps().then(providersFrom, () => ALL_PROVIDERS);
    const progress = useOnboardingStore
      .getState()
      .load(personId)
      .catch(() => null);
    void Promise.all([progress, apps]).then(([saved, set]) => {
      if (cancelled) return;
      setProviders(set);
      if (saved?.status === 'done') {
        void navigate({ to: '/calendar', replace: true });
        return;
      }
      setChoices(choicesFrom(saved?.choices ?? {}));
      // Google's sign-in comes back here mid-way: pick up at the sign-in.
      setStep(returnedFlow && saved?.status === 'in-progress' ? 'sign-in' : resumeStep(saved));
      setReady(true);
    });
    return () => {
      cancelled = true;
    };
  }, [personId, isAdult, navigate, returnedFlow]);

  /** Saves where the person is. A failed save does not stop the flow; the next step saves again. */
  const save = useCallback(
    (at: Step, next: Choices, status: OnboardingStatus = 'in-progress') => {
      void useOnboardingStore.getState().save(personId, { step: at, status, choices: { ...next } }).catch(() => undefined);
    },
    [personId],
  );

  const go = (at: Step, next: Choices = choices) => {
    setChoices(next);
    setStep(at);
    save(at, next);
  };

  const later = () => {
    save(step, choices, 'later');
    void navigate({ to: '/calendar' });
  };

  /** The admin goes to set up Microsoft or Google: the place is kept as put off, and "Finish setting up" brings them back. */
  const setUpProviders = () => {
    save(step, choices, 'later');
    void navigate({ to: '/settings/$section', params: { section: 'connectors' } });
  };

  /** Back to the address screen of the Email card (Something else), to change the address or the password. */
  const editAddress = () => {
    setAtAddress(true);
    go('email');
  };

  const open = () => {
    save('done', choices, 'done');
    void navigate({ to: '/calendar' });
  };

  const startSignIn = (next: Choices) => {
    const fresh: Choices = { ...next, finished: [], problems: {} };
    go(pendingTask(fresh) ? 'sign-in' : 'done', fresh);
  };

  /** What discovery found for the typed address, kept with the choices (a functional update: the address screen calls it from an effect). */
  const foundAddress = useCallback((address: string, found: FoundSummary | null) => setChoices((c) => ({ ...c, address, found })), []);

  const setServerAddress = useCallback((server: string) => setChoices((c) => ({ ...c, server })), []);

  const finished = (taskId: string, problem: string) => {
    const next: Choices = { ...choices, finished: choices.finished.includes(taskId) ? choices.finished : [...choices.finished, taskId], problems: problem ? { ...choices.problems, [taskId]: problem } : choices.problems };
    if (returnedFlow) void navigate({ to: '/onboarding', search: {}, replace: true });
    go(pendingTask(next) ? 'sign-in' : 'done', next);
  };

  if (!me || !isAdult || !ready) {
    return (
      <div className="flex min-h-dvh flex-col items-center justify-center gap-2 bg-[var(--canvas)]" role="status" aria-label="Loading">
        <ChromeIcon name="loader" size={28} className="animate-spin text-[var(--coral)]" />
      </div>
    );
  }

  const admin = household?.people.find((p) => p.owner) ?? household?.people.find((p) => p.admin) ?? null;
  const pickMail = (mail: MailChoice) => setChoices({ ...choices, mail, found: mail === choices.mail ? choices.found : null, calendar: [], contacts: null });

  switch (step) {
    case 'welcome':
      return <WelcomeStep me={me} admin={admin} onNext={() => go(nextStep(step))} onLater={later} />;
    case 'email':
      return (
        <EmailStep
          choices={choices}
          providers={providers}
          me={me}
          admin={admin}
          atAddress={atAddress}
          password={password}
          onPassword={setPassword}
          onPick={pickMail}
          onFound={foundAddress}
          onServer={setServerAddress}
          onNext={() => go('calendar', { ...choices, calendar: choices.calendar.length > 0 ? choices.calendar : defaultCalendar(choices) })}
          onBack={() => go(previousStep('email'))}
          onLater={later}
          onSetUp={setUpProviders}
        />
      );
    case 'calendar':
      return (
        <CalendarStep
          choices={choices}
          providers={providers}
          onChange={(calendar: CalendarChoice[]) => setChoices({ ...choices, calendar })}
          onNext={() => go('contacts', { ...choices, contacts: choices.contacts ?? defaultContacts(choices) })}
          onNone={() => go('contacts', { ...choices, calendar: [], contacts: choices.contacts ?? defaultContacts(choices) })}
          onBack={() => go(previousStep('calendar'))}
          onLater={later}
        />
      );
    case 'contacts':
      return (
        <ContactsStep
          choices={choices}
          onChange={(contacts: ContactsChoice) => setChoices({ ...choices, contacts })}
          onNext={() => startSignIn(choices)}
          onBack={() => go(previousStep('contacts'))}
          onLater={later}
        />
      );
    case 'sign-in': {
      const task = pendingTask(choices);
      if (!task) return <DoneStep personId={personId} choices={choices} onLevel={(level: FamilyLevel) => go('done', { ...choices, level })} onOpen={open} onPhone={() => setPhone(true)} />;
      return (
        <SignInStep
          task={task}
          choices={choices}
          providers={providers}
          me={me}
          admin={admin}
          password={password}
          name={me.name}
          returnedFlow={returnedFlow}
          onFinished={finished}
          onBack={() => go('contacts')}
          onLater={later}
          onEditAddress={editAddress}
          onSetUp={setUpProviders}
        />
      );
    }
    case 'done':
      if (phone) return <PhoneStep firstName={me.name.split(' ')[0] ?? me.name} onBack={() => setPhone(false)} />;
      return <DoneStep personId={personId} choices={choices} onLevel={(level: FamilyLevel) => go('done', { ...choices, level })} onOpen={open} onPhone={() => setPhone(true)} />;
  }
}
