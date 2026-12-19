/**
 * @file SignInStep.tsx
 * @description Onboarding step 5: the sign-ins the choices need, one at a time. Outlook and Microsoft 365 take the device code, iCloud an app-specific password, a server found from the typed address that address's password, Google a browser sign-in (calendar and contacts only), a link needs no account. "Google or iCloud" under Calendar asks which, and while the admin has not set up Google it offers iCloud and says what to ask for. Each finished sign-in moves to the next, and the last moves to Done; a part that did not work (the mail account, the move) is remembered for the Done screen to say.
 * Used by: OnboardingFlow.
 */
import { useState, type ReactNode } from 'react';
import type { Person } from '@/api';
import type { Task } from '../onboardingState';
import { providerName, type Choices, type Providers } from '../onboardingState';
import { NeedsAdmin } from './NeedsAdmin';
import { Ghost, Primary, StepFrame } from './StepFrame';
import { GoogleSignIn } from './signin/GoogleSignIn';
import { LinkSignIn } from './signin/LinkSignIn';
import { MailOnlySignIn } from './signin/MailOnlySignIn';
import { MicrosoftSignIn } from './signin/MicrosoftSignIn';
import { PasswordSignIn } from './signin/PasswordSignIn';

interface Props {
  task: Task;
  choices: Choices;
  providers: Providers;
  me: Person;
  admin: Person | null;
  /** The password typed under Something else; in memory only. */
  password: string;
  name: string;
  /** The `?flow=` Google sent the browser back with, if any. */
  returnedFlow: string;
  onFinished: (taskId: string, problem: string) => void;
  onBack: () => void;
  onLater: () => void;
  /** Back to the address screen, to change the address or the password (Something else). */
  onEditAddress: () => void;
  onSetUp: () => void;
}

const TITLE: Record<Task['kind'], string> = {
  microsoft: 'One sign-in for all three.',
  icloud: 'Sign in to iCloud.',
  caldav: 'Sign in to your provider.',
  'mail-only': 'Adding your mail.',
  another: 'Another calendar.',
  link: 'Your calendar link.',
};

interface AnotherProps {
  task: Extract<Task, { kind: 'another' }>;
  returnedFlow: string;
  google: boolean;
  needsAdmin: ReactNode;
  onDone: (problem: string) => void;
}

/** "Google or iCloud": which one first. Google is not offered while it waits for the admin. */
function Another({ task, returnedFlow, google, needsAdmin, onDone }: AnotherProps) {
  const [which, setWhich] = useState<'google' | 'icloud' | null>(returnedFlow ? 'google' : null);
  if (which === 'google') return <GoogleSignIn purpose={task.purpose} returnedFlow={returnedFlow} onDone={onDone} />;
  if (which === 'icloud') return <PasswordSignIn provider="icloud" purpose={task.purpose} email="" server="" carried="" onDone={onDone} />;
  return (
    <div role="group" aria-label="Which account" className="flex flex-col gap-2">
      {google ? <Primary onClick={() => setWhich('google')}>Google</Primary> : null}
      <Primary onClick={() => setWhich('icloud')}>iCloud</Primary>
      {google ? null : needsAdmin}
    </div>
  );
}

export function SignInStep({ task, choices, providers, me, admin, password, name, returnedFlow, onFinished, onBack, onLater, onEditAddress, onSetUp }: Props) {
  const done = (problem: string) => onFinished(task.id, problem);
  const ofTask = () => {
    switch (task.kind) {
      case 'microsoft':
        // Chosen before the admin removed the household's Microsoft app: say so instead of asking for a code that cannot come.
        if (!providers.microsoft) return <NeedsAdmin what="Outlook and Work or school" provider="Microsoft" me={me} admin={admin} onSetUp={onSetUp} />;
        return <MicrosoftSignIn key={task.id} purpose={task.purpose} onDone={done} />;
      case 'icloud':
        return <PasswordSignIn key={task.id} provider="icloud" purpose={task.purpose} email="" server="" carried="" onDone={done} />;
      case 'caldav':
        return <PasswordSignIn key={task.id} provider="caldav" purpose={task.purpose} email={choices.address} server={choices.server} carried={password} onDone={done} />;
      case 'mail-only':
        return <MailOnlySignIn key={task.id} address={choices.address} name={name} password={password} onDone={done} onEdit={onEditAddress} />;
      case 'another':
        return <Another key={task.id} task={task} returnedFlow={returnedFlow} google={providers.google} needsAdmin={<NeedsAdmin what="Google" provider="Google" me={me} admin={admin} onSetUp={onSetUp} />} onDone={done} />;
      case 'link':
        return <LinkSignIn key={task.id} onDone={done} />;
    }
  };
  const title = task.kind === 'caldav' ? `Sign in to ${providerName(choices)}.` : TITLE[task.kind];
  return (
    <StepFrame
      step="sign-in"
      title={title}
      footer={
        <>
          <Ghost onClick={onBack}>Back</Ghost>
          <Ghost onClick={onLater}>I’ll do this later</Ghost>
        </>
      }
    >
      {ofTask()}
    </StepFrame>
  );
}
