/**
 * @file NeedsAdmin.tsx
 * @description The note under a choice that waits for the admin: Outlook and Work or school sign in with the household's own Microsoft app, Google with its own Google app, and neither works until an admin has added it under Settings › Connectors (Admin, once). Another adult reads who to ask and what to ask for; the admin gets one button that keeps their place (the flow saves it as put off) and opens that page, and "Finish setting up" in Settings brings them back.
 * Used by: EmailStep and SignInStep.
 */
import type { Person } from '@/api';
import { Note } from './StepFrame';

interface Props {
  /** What waits, as the person picks it: "Outlook and Work or school", "Google". */
  what: string;
  provider: 'Microsoft' | 'Google';
  /** The person on the card. */
  me: Person;
  /** An admin of the household, to name. */
  admin: Person | null;
  /** Opens Settings › Connectors (the flow keeps the place first); only offered to an admin. */
  onSetUp: () => void;
}

export function NeedsAdmin({ what, provider, me, admin, onSetUp }: Props) {
  if (me.admin) {
    return (
      <Note>
        <span>
          {what} {what.includes(' and ') ? 'need' : 'needs'} the household’s own {provider} app first. You add it once, under Settings › Connectors.{' '}
        </span>
        <button type="button" onClick={onSetUp} className="font-semibold text-[var(--ink)] underline underline-offset-2 outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]">
          Set up {provider} now
        </button>
      </Note>
    );
  }
  const who = admin && admin.id !== me.id ? admin.name : 'the person who set up Harbour';
  return (
    <Note>
      {what} {what.includes(' and ') ? 'need' : 'needs'} your admin first: ask {who} to add {provider} under Settings › Connectors. Until then, pick another way.
    </Note>
  );
}
