/**
 * @file EmailStep.tsx
 * @description Onboarding step 2 and 2b: "Where is your email now?" asks for the provider, never the protocol. Gmail is listed but cannot be picked ("comes later"). Outlook and Work or school cannot be picked while the admin has not set up the household's Microsoft app ("Needs your admin first", with what to ask, or for the admin a way to set it up). "Something else" opens a second screen for the address: Harbour looks the provider up (`POST /api/mail/discover`) once the address looks right, says what it found and whether it also has a calendar and contacts, and asks for the password of that address. "Enter server details" is the last resort: the address (https) of a CalDAV and CardDAV server, used when discovery found none.
 * Used by: OnboardingFlow.
 */
import { useEffect, useState } from 'react';
import { ChromeIcon, Input } from '@frameer/components';
import type { Person } from '@/api';
import { lookUpAddress, type AddressLookup } from '@/api/onboardingApi';
import { looksLikeAddress } from '@/lib/mailAccounts';
import { MAIL_OPTIONS, canContinue, needsAdmin, type Choices, type FoundSummary, type MailChoice, type Providers } from '../onboardingState';
import { NeedsAdmin } from './NeedsAdmin';
import { Badge, Ghost, Lead, Note, Primary, Problem, StepFrame, Tile } from './StepFrame';

const ICON: Record<MailChoice, 'inbox' | 'layers' | 'folder' | 'search'> = { outlook: 'inbox', gmail: 'inbox', icloud: 'folder', work: 'layers', other: 'search' };

interface Props {
  choices: Choices;
  /** Which sign-ins the admin has set up. */
  providers: Providers;
  me: Person;
  admin: Person | null;
  /** Opens the address screen (2b) at once: the way back from a mail sign-in that did not work. */
  atAddress: boolean;
  password: string;
  onPassword: (password: string) => void;
  onPick: (mail: MailChoice) => void;
  onFound: (address: string, found: FoundSummary | null) => void;
  onServer: (server: string) => void;
  onNext: () => void;
  onBack: () => void;
  onLater: () => void;
  onSetUp: () => void;
}

type Lookup = { state: 'idle' } | { state: 'looking' } | { state: 'done'; result: AddressLookup } | { state: 'failed' };

/** The address screen (2b). The lookup runs half a second after the person stops typing an address that looks right. */
function AddressScreen({ choices, password, onPassword, onFound, onServer, onNext, onBack }: Pick<Props, 'choices' | 'password' | 'onPassword' | 'onFound' | 'onServer' | 'onNext' | 'onBack'>) {
  const [address, setAddress] = useState(choices.address);
  const [lookup, setLookup] = useState<Lookup>({ state: 'idle' });
  const [details, setDetails] = useState(choices.server !== '');
  const [server, setServer] = useState(choices.server);
  const serverOk = /^https:\/\/[^\s/]+/.test(server.trim());

  useEffect(() => {
    const typed = address.trim().toLowerCase();
    if (!looksLikeAddress(typed)) {
      onFound(typed, null);
      return;
    }
    let cancelled = false;
    const timer = window.setTimeout(() => {
      setLookup({ state: 'looking' });
      lookUpAddress(typed)
        .then((result) => {
          if (cancelled) return;
          setLookup({ state: 'done', result });
          onFound(typed, result.kind === 'found' ? { provider: result.found.provider, caldav: result.found.caldav !== '', carddav: result.found.carddav !== '' } : null);
        })
        .catch(() => !cancelled && setLookup({ state: 'failed' }));
    }, 500);
    return () => {
      cancelled = true;
      window.clearTimeout(timer);
    };
    // onFound is a stable setter of the flow.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [address]);

  // A server typed by hand stands in for what discovery did not find.
  useEffect(() => {
    if (!details) return;
    onServer(serverOk ? server.trim() : '');
    if (serverOk && looksLikeAddress(address.trim())) onFound(address.trim().toLowerCase(), { provider: '', caldav: true, carddav: true });
    // onServer and onFound are stable setters of the flow.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [details, server, address]);

  const valid = looksLikeAddress(address.trim());
  const result = valid && lookup.state === 'done' ? lookup.result : null;
  const found = result?.kind === 'found' ? result.found : null;
  const hasDav = found !== null && (found.caldav !== '' || found.carddav !== '');
  return (
    <StepFrame
      step="email"
      band="build2b"
      title="What’s your email address?"
      footer={
        <>
          <Primary onClick={onNext} disabled={!canContinue('email', choices) || (found === null && !(details && serverOk)) || !valid || password === ''}>Continue</Primary>
          <Ghost onClick={() => setDetails(!details)}>{details ? 'Let Harbour look it up' : 'Couldn’t find it? Enter server details'}</Ghost>
          <Ghost onClick={onBack}>Back</Ghost>
        </>
      }
    >
      <Input type="email" label="Email address" value={address} onChange={(e) => setAddress(e.target.value)} autoComplete="email" inputMode="email" autoCapitalize="none" spellCheck={false} autoFocus />
      <div aria-live="polite" className="flex flex-col gap-3">
        {valid && lookup.state === 'looking' ? <p className="text-sm text-[var(--ink-2)]">Looking for your mail provider…</p> : null}
        {found ? (
          <div className="flex items-center gap-3 rounded-[var(--radius-card)] bg-[var(--coral-soft)] px-3.5 py-3 shadow-[inset_0_0_0_1px_var(--coral-line)]" data-testid="found-provider">
            <span className="grid h-[22px] w-[22px] flex-none place-items-center rounded-full bg-[var(--coral)] text-white" aria-hidden="true">
              <ChromeIcon name="check" className="h-3.5 w-3.5" />
            </span>
            <div className="text-[13.5px] leading-[1.4] text-[var(--ink)]">
              <b className="font-semibold">Found your mail provider</b>
              <div className="text-[12.5px] text-[var(--ink-2)]">{hasDav ? 'It also has a calendar and contacts. We’ll offer them next.' : 'We found mail only. Your calendar and contacts can come from elsewhere.'}</div>
            </div>
          </div>
        ) : null}
        {result?.kind === 'gmail' ? <Problem>{result.message} Pick Google under “And your calendar?” to connect those.</Problem> : null}
        {result?.kind === 'none' ? <Problem>Harbour could not find a mail provider for that address. Check it, or enter the server details.</Problem> : null}
        {result?.kind === 'invalid' ? <Problem>That does not look like an email address.</Problem> : null}
        {valid && lookup.state === 'failed' ? <Problem>Harbour could not look that up right now. Try again in a moment.</Problem> : null}
      </div>
      {details ? <Input type="url" label="Server address (calendar and contacts)" value={server} onChange={(e) => setServer(e.target.value)} autoCapitalize="none" spellCheck={false} placeholder="https://dav.example.org/" /> : null}
      {found || (details && serverOk) ? <Input type="password" label="Password for this address" value={password} onChange={(e) => onPassword(e.target.value)} autoComplete="current-password" placeholder="Your mail password" /> : null}
    </StepFrame>
  );
}

export function EmailStep(props: Props) {
  const { choices, providers, me, admin, atAddress, onPick, onNext, onBack, onLater, onSetUp } = props;
  const [address, setAddress] = useState(atAddress && choices.mail === 'other');
  if (address) return <AddressScreen {...props} onBack={() => setAddress(false)} />;
  return (
    <StepFrame
      step="email"
      title="Where is your email now?"
      footer={
        <>
          <Primary onClick={() => (choices.mail === 'other' ? setAddress(true) : onNext())} disabled={choices.mail === null || needsAdmin(choices.mail, providers)}>Continue</Primary>
          <Ghost onClick={onBack}>Back</Ghost>
          <Ghost onClick={onLater}>I’ll do this later</Ghost>
        </>
      }
    >
      <Lead>Your mail stays where it is. Harbour shows it, files it and finds plans in it.</Lead>
      <div role="group" aria-label="Your email provider" className="grid grid-cols-2 gap-2">
        {MAIL_OPTIONS.map((option) => {
          const waits = needsAdmin(option.id, providers);
          const sub = option.disabled ? 'Comes later' : waits ? 'Needs your admin first' : option.sub;
          return <Tile key={option.id} badge={<Badge><ChromeIcon name={ICON[option.id]} className="h-5 w-5" /></Badge>} title={option.title} sub={sub} on={choices.mail === option.id && !waits} wide={option.id === 'other'} disabled={option.disabled !== undefined || waits} onClick={() => onPick(option.id)} />;
        })}
      </div>
      {providers.microsoft ? null : <NeedsAdmin what="Outlook and Work or school" provider="Microsoft" me={me} admin={admin} onSetUp={onSetUp} />}
      <Note>{MAIL_OPTIONS.find((o) => o.disabled)?.disabled}</Note>
    </StepFrame>
  );
}
