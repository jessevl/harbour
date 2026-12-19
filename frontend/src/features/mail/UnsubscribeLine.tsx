/**
 * @file UnsubscribeLine.tsx
 * @description The line by a message that offers leaving the sender's list. Three forms: a list Harbour may call itself (a verified signature covers List-Unsubscribe and List-Unsubscribe-Post) asks "Unsubscribe from X's list?", and only on Yes calls it, then says "Unsubscribed" and offers Archive; a list with only a web link opens that link in a new tab; a list with only a mailto link asks, then opens a draft to the list's address for the person to send. Nothing is called before the person says Yes.
 * Used by: MessageBody.
 */
import { useState } from 'react';
import { useNavigate } from '@tanstack/react-router';
import { toastError } from '@frameer/components';
import { unsubscribe } from '@/api/mailApi';
import type { Unsubscribe } from '@/api/mailTypes';
import { useMailStore } from '@/stores/mailStore';

// On a phone the press area is 44 px high but sticks out over the line above and below (-my-3), so the line itself stays one text line tall.
const BUTTON = 'inline-flex max-md:-my-3 max-md:min-h-11 items-center rounded-full font-semibold text-[var(--ink)] underline outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] disabled:opacity-60';

/** How the line reads for the three forms; pure so the forms can be tested without the network. */
function unsubscribeForm(offer: Unsubscribe): 'one-click' | 'link' | 'mailto' {
  if (offer.oneClick) return 'one-click';
  return offer.http !== '' ? 'link' : 'mailto';
}

/** `inline` sits it on the sender's line (a dot before it), else it is a line of its own. */
export function UnsubscribeLine({ message, sender, offer, inline = false }: { message: string; sender: string; offer: Unsubscribe; inline?: boolean }) {
  const navigate = useNavigate();
  const form = unsubscribeForm(offer);
  const [step, setStep] = useState<'idle' | 'asking' | 'working' | 'done'>('idle');

  const confirm = async () => {
    setStep('working');
    try {
      const result = await unsubscribe(message);
      if ('draft' in result) {
        await navigate({ to: '/mail/compose/$draftId', params: { draftId: result.draft } });
        setStep('idle');
        return;
      }
      setStep('done');
    } catch {
      toastError(form === 'mailto' ? 'That draft could not be made.' : `${sender}’s list did not take you off. Try its own page instead.`);
      setStep('idle');
    }
  };

  const archive = () => {
    const thread = useMailStore.getState().detail?.thread.id;
    if (thread) void useMailStore.getState().archive(thread);
  };

  return (
    <span data-testid="unsubscribe-line" className="inline-flex flex-wrap items-center gap-x-3 gap-y-1 text-[13px] text-[var(--ink-2)]">
      {inline ? <span aria-hidden="true">·</span> : null}
      {step === 'done' ? (
        <>
          <span role="status">Unsubscribed</span>
          <button type="button" className={BUTTON} onClick={archive}>
            Archive
          </button>
        </>
      ) : step === 'idle' && form === 'link' ? (
        <a href={offer.http} target="_blank" rel="noopener noreferrer" className={BUTTON}>
          Unsubscribe on {sender}’s page
        </a>
      ) : step === 'idle' ? (
        <button type="button" className={BUTTON} onClick={() => setStep('asking')}>
          Unsubscribe
        </button>
      ) : (
        <>
          <span>{form === 'mailto' ? `Write to ${sender}’s list to unsubscribe?` : `Unsubscribe from ${sender}’s list?`}</span>
          <button type="button" className={BUTTON} disabled={step === 'working'} onClick={() => void confirm()}>
            {form === 'mailto' ? 'Write the mail' : 'Unsubscribe'}
          </button>
          <button type="button" className="inline-flex max-md:min-h-11 items-center rounded-full underline outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]" disabled={step === 'working'} onClick={() => setStep('idle')}>
            Cancel
          </button>
        </>
      )}
    </span>
  );
}
