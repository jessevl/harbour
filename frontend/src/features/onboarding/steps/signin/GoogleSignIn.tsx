/**
 * @file GoogleSignIn.tsx
 * @description Onboarding step 5 for a Google account: Google connects calendar and contacts only (Gmail comes later). "Continue with Google" starts the sign-in (`POST /api/connect/google`) and sends the browser to Google; Google sends it back to /onboarding with `?flow=<id>`, which this reads to say done, "you chose not to" or "it ran out".
 * Used by: SignInStep.
 */
import { useEffect, useRef, useState } from 'react';
import { getFlow, startGoogle } from '@/api/connectorsApi';
import type { Flow, Purpose } from '@/api/connectorsTypes';
import { requestErrorMessage } from '@/stores/authStore';
import { flowErrorWords } from '../../onboardingState';
import { Lead, Primary, Problem } from '../StepFrame';

function endedWords(flow: Flow): string {
  if (flow.state === 'done' || flow.state === 'pending') return '';
  if (flow.state === 'denied') return 'You chose not to allow Harbour at Google, so nothing was connected.';
  if (flow.state === 'expired') return 'The sign-in took too long. Nothing was connected.';
  return flowErrorWords(flow.error);
}

export function GoogleSignIn({ purpose, returnedFlow, onDone }: { purpose: Purpose; returnedFlow: string; onDone: (problem: string) => void }) {
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState('');
  const [back, setBack] = useState<Flow | null>(null);
  const finished = useRef(false);

  useEffect(() => {
    if (!returnedFlow) return;
    let cancelled = false;
    getFlow(returnedFlow)
      .then((flow) => !cancelled && setBack(flow))
      .catch((error: unknown) => !cancelled && setMessage(requestErrorMessage(error, 'Harbour could not read how the sign-in went.')));
    return () => {
      cancelled = true;
    };
  }, [returnedFlow]);

  useEffect(() => {
    if (back?.state === 'done' && !finished.current) {
      finished.current = true;
      onDone(back.error);
    }
  }, [back, onDone]);

  const go = async () => {
    setBusy(true);
    setMessage('');
    try {
      const flow = await startGoogle({ ...purpose, mail: false });
      window.location.assign(flow.authorizeUrl);
    } catch (error) {
      setMessage(requestErrorMessage(error, 'Harbour could not start the Google sign-in.'));
      setBusy(false);
    }
  };

  const ended = back ? endedWords(back) : '';
  return (
    <>
      <Lead>Google opens a browser sign-in. Harbour asks for calendar and contacts, and nothing else. Gmail comes later.</Lead>
      {ended ? <Problem>{ended}</Problem> : null}
      {message ? <Problem>{message}</Problem> : null}
      <Primary onClick={() => void go()} busy={busy}>Continue with Google</Primary>
    </>
  );
}
