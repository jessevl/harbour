/**
 * @file MicrosoftSignIn.tsx
 * @description Onboarding step 5 for Outlook, Hotmail and Microsoft 365: the device code. Harbour starts the sign-in (`POST /api/connect/microsoft` with what the person chose), shows the code in boxes with "Copy code" and "Open the page", and follows the flow until Microsoft says yes, no or too late. Waiting is polled every two seconds and also follows the flow's realtime topic. Denied and expired say so in words and offer a new code. "Use a different account" gets a new code. A code is asked for when the screen opens and when the person asks for another, never because the flow drew the screen again: the purpose is read when the code is asked for, so a new purpose object on a later render does not stop a code the person may be typing.
 * Used by: SignInStep.
 */
import { useCallback, useEffect, useRef, useState } from 'react';
import { toastError, toastSuccess } from '@frameer/components';
import { getFlow, startMicrosoft, stopFlow, subscribeFlow } from '@/api/connectorsApi';
import type { Flow, Purpose } from '@/api/connectorsTypes';
import { requestErrorMessage } from '@/stores/authStore';
import { flowErrorWords } from '../../onboardingState';
import { Ghost, Lead, Problem } from '../StepFrame';

/** About fifteen minutes of two-second polls; a code lives that long. */
const MAX_POLLS = 500;

type Phase = { name: 'starting' } | { name: 'waiting'; flow: Flow } | { name: 'ended'; flow: Flow } | { name: 'error'; message: string };

function minutesLeft(expiresAt: string, now: number): number {
  const at = Date.parse(expiresAt);
  return Number.isNaN(at) ? 15 : Math.max(0, Math.ceil((at - now) / 60000));
}

export function MicrosoftSignIn({ purpose, onDone }: { purpose: Purpose; onDone: (problem: string) => void }) {
  const [phase, setPhase] = useState<Phase>({ name: 'starting' });
  const [now, setNow] = useState(() => Date.now());
  const run = useRef(0);
  const finished = useRef(false);
  const latest = useRef(purpose);
  useEffect(() => {
    latest.current = purpose;
  }, [purpose]);

  const request = useCallback(() => {
    const mine = ++run.current;
    startMicrosoft(latest.current)
      .then((flow) => {
        if (mine === run.current) setPhase({ name: 'waiting', flow });
        // A code nobody is looking at any more (the page left, or a newer code was asked for) is stopped at once, so it cannot sign in twice.
        else void stopFlow(flow.id).catch(() => undefined);
      })
      .catch((error: unknown) => mine === run.current && setPhase({ name: 'error', message: requestErrorMessage(error, 'Harbour could not start the Microsoft sign-in.') }));
  }, []);

  const start = () => {
    setPhase({ name: 'starting' });
    request();
  };

  useEffect(() => {
    request();
    return () => {
      run.current += 1;
    };
  }, [request]);

  const waiting = phase.name === 'waiting' ? phase.flow : null;
  const waitingId = waiting?.id ?? '';
  useEffect(() => {
    if (!waitingId) return;
    let polls = 0;
    const check = () => {
      getFlow(waitingId)
        .then((flow) => flow.state !== 'pending' && setPhase((current) => (current.name === 'waiting' && current.flow.id === waitingId ? { name: 'ended', flow } : current)))
        .catch(() => undefined);
    };
    const timer = window.setInterval(() => {
      polls += 1;
      setNow(Date.now());
      if (polls > MAX_POLLS) window.clearInterval(timer);
      else check();
    }, 2000);
    const off = subscribeFlow(waitingId, check);
    return () => {
      window.clearInterval(timer);
      off();
    };
  }, [waitingId]);

  // Leaving while the code is open stops it at the server.
  useEffect(() => {
    if (!waitingId) return;
    return () => {
      if (!finished.current) void stopFlow(waitingId).catch(() => undefined);
    };
  }, [waitingId]);

  const ended = phase.name === 'ended' ? phase.flow : null;
  useEffect(() => {
    if (ended?.state === 'done' && !finished.current) {
      finished.current = true;
      onDone(ended.error);
    }
  }, [ended, onDone]);

  if (phase.name === 'error') {
    return (
      <>
        <Problem>{phase.message}</Problem>
        <Ghost onClick={start}>Try again</Ghost>
      </>
    );
  }
  if (ended && ended.state !== 'done') {
    const words =
      ended.state === 'denied'
        ? 'You chose not to allow Harbour at Microsoft, so nothing was connected.'
        : ended.state === 'expired'
          ? 'The code ran out before it was entered. Nothing was connected.'
          : flowErrorWords(ended.error);
    return (
      <>
        <Problem>{words}</Problem>
        <Ghost onClick={start}>Get a new code</Ghost>
      </>
    );
  }
  if (!waiting) return <p role="status" className="text-sm text-[var(--ink-2)]">Asking Microsoft for a code…</p>;

  const code = waiting.userCode;
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(code);
      toastSuccess('Code copied');
    } catch {
      toastError('Could not copy. Select the code and press Ctrl+C.');
    }
  };
  const left = minutesLeft(waiting.expiresAt, now);
  return (
    <>
      <Lead>
        On your phone or this computer, go to <b className="font-semibold text-[var(--ink)]">{waiting.verificationUri.replace(/^https?:\/\//, '')}</b> and enter:
      </Lead>
      <div role="img" aria-label={`Code ${code.split('').join(' ')}`} data-testid="device-code" className="flex justify-center gap-[5px]">
        {code.split('').map((c, i) =>
          c === '-' ? (
            <span key={i} className="self-center text-[var(--ink-2)]">–</span>
          ) : (
            <span key={i} className="grid h-[46px] w-[33px] place-items-center rounded-[11px] bg-[var(--paper-2)] font-mono text-[21px] font-semibold text-[var(--ink)] shadow-[inset_0_0_0_1px_var(--line-2)]">
              {c}
            </span>
          ),
        )}
      </div>
      <div className="flex justify-center gap-2">
        <button type="button" onClick={() => void copy()} className="h-9 rounded-full border border-[var(--line-2)] px-4 text-[13px] font-medium text-[var(--ink)] outline-none hover:bg-[var(--paper-2)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]">
          Copy code
        </button>
        <a href={waiting.verificationUri} target="_blank" rel="noreferrer" className="inline-flex h-9 items-center rounded-full border border-[var(--line-2)] px-4 text-[13px] font-medium text-[var(--ink)] outline-none hover:bg-[var(--paper-2)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]">
          Open the page
        </a>
      </div>
      <div className="overflow-clip rounded-[var(--radius-list)] border border-[var(--line)] [&>*+*]:border-t [&>*+*]:border-[var(--line)]">
        <div role="status" className="flex min-h-[46px] items-center gap-3 px-3.5 text-sm font-medium text-[var(--ink)]">
          <span className="h-4 w-4 animate-spin rounded-full border-2 border-[var(--line-2)] border-t-[var(--coral)]" aria-hidden="true" />
          Waiting for Microsoft
          <span className="ml-auto text-xs font-normal text-[var(--ink-2)]">{left} min left</span>
        </div>
        <div className="px-3.5 py-3 text-[13px] leading-[1.45] text-[var(--ink-2)]">Harbour will ask for mail, calendar and contacts, and nothing else.</div>
      </div>
      <Ghost onClick={start}>Use a different account</Ghost>
    </>
  );
}
