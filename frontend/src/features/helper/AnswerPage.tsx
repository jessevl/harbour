/**
 * @file AnswerPage.tsx
 * @description The page behind the Yes and I can't links of an e-mailed ask, for a helper who never installs anything. It shows who asks and what, in large type, with two buttons; `?a=yes` or `?a=no` only marks the one the link was for (nothing is answered by opening a link). An answer is sent once: afterwards, and on any later visit, the link is spent and the page says so. A link that is unknown, used or past its day gets the same calm page, because the server does not tell which. Public: no sign-in, and nothing about the household beyond the question.
 * Used by: routes/answer.$token.tsx.
 */
import { useEffect, useState, type ReactNode } from 'react';
import { HarbourMark } from '@/brand/HarbourMark';
import { getAnswerQuestion, isAnswered, postAnswer } from '@/api/helperApi';
import type { AnswerQuestion } from '@/api/helperTypes';
import { requestErrorMessage } from '@/stores/authStore';

type Lookup = { status: 'loading' } | { status: 'asked'; question: AnswerQuestion } | { status: 'gone' } | { status: 'failed'; message: string } | { status: 'sent'; answer: 'yes' | 'no'; from: string };

const BIG = 'inline-flex h-14 flex-1 items-center justify-center rounded-full px-5 text-[17px] font-semibold outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] disabled:opacity-50';
const CORAL = `${BIG} bg-[var(--coral-strong)] text-[var(--color-button-primary-text)] hover:opacity-90`;
const LINE = `${BIG} border border-[var(--line-2)] bg-[var(--paper)] text-[var(--ink)] hover:bg-[var(--hover)]`;

function Frame({ children }: { children: ReactNode }) {
  return (
    <main className="mx-auto flex min-h-dvh w-full max-w-[520px] flex-col gap-4 px-[18px] pb-8 pt-6" data-testid="answer-page">
      <header className="flex items-center gap-2.5">
        <HarbourMark size={32} variant="flat" />
        <p className="text-[15px] text-[var(--ink-2)]">Harbour</p>
      </header>
      {children}
    </main>
  );
}

export function AnswerPage({ token, suggested }: { token: string; suggested?: 'yes' | 'no' }) {
  const [lookup, setLookup] = useState<Lookup>({ status: 'loading' });
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    let live = true;
    getAnswerQuestion(token)
      .then((question) => {
        if (!live) return;
        // A question already answered or withdrawn is as spent as a used link.
        setLookup(question && question.state === 'asked' ? { status: 'asked', question } : { status: 'gone' });
      })
      .catch((failure: unknown) => live && setLookup({ status: 'failed', message: requestErrorMessage(failure, 'Harbour did not answer.') }));
    return () => {
      live = false;
    };
  }, [token]);

  const send = async (answer: 'yes' | 'no', from: string) => {
    setBusy(true);
    setError('');
    try {
      await postAnswer(token, answer);
      setLookup({ status: 'sent', answer, from });
    } catch (failure) {
      if (isAnswered(failure)) setLookup({ status: 'gone' });
      else {
        setError(requestErrorMessage(failure, 'That did not work. Try once more.'));
        setBusy(false);
      }
    }
  };

  if (lookup.status === 'loading') {
    return (
      <Frame>
        <p role="status" className="text-lg text-[var(--ink-2)]">
          Opening your question…
        </p>
      </Frame>
    );
  }
  if (lookup.status === 'failed') {
    return (
      <Frame>
        <h1 className="text-[28px] font-bold text-[var(--ink)]">Harbour did not answer</h1>
        <p role="alert" className="text-lg text-[var(--ink-2)]">
          {lookup.message}
        </p>
      </Frame>
    );
  }
  if (lookup.status === 'gone') {
    return (
      <Frame>
        <h1 className="text-[28px] font-bold leading-tight text-[var(--ink)]">This question is already answered</h1>
        <p className="text-lg text-[var(--ink-2)]">Someone has answered it, or the day has passed. There is nothing more to do. If it is still open for you, ask the family to send it again.</p>
      </Frame>
    );
  }
  if (lookup.status === 'sent') {
    return (
      <Frame>
        <h1 className="text-[28px] font-bold leading-tight text-[var(--ink)]">{lookup.answer === 'yes' ? 'Thank you' : 'Thank you for telling us'}</h1>
        <p role="status" className="text-lg text-[var(--ink-2)]">
          {lookup.answer === 'yes' ? `${lookup.from || 'The family'} has your Yes.` : `${lookup.from || 'The family'} knows you can’t.`} You can close this page.
        </p>
      </Frame>
    );
  }

  const { question } = lookup;
  const from = question.from || 'The family';
  return (
    <Frame>
      <section aria-label={`${from} asks`} className="flex flex-col gap-3 rounded-[var(--radius-card)] border-[1.5px] border-dashed border-[var(--coral-line)] bg-[var(--paper)] p-4 shadow-[var(--shadow-pill)]">
        <h1 className="text-[11px] font-semibold uppercase tracking-[0.08em] text-[var(--ink-2)]">{`${from} asks`}</h1>
        <p className="text-xl font-semibold leading-[1.35] text-[var(--ink)]">{question.text}</p>
        {error ? (
          <p role="alert" className="text-lg text-[var(--ink)]">
            {error}
          </p>
        ) : null}
        <div className="flex gap-2">
          <button type="button" disabled={busy} onClick={() => void send('yes', question.from)} className={suggested === 'no' ? LINE : CORAL}>
            Yes
          </button>
          <button type="button" disabled={busy} onClick={() => void send('no', question.from)} className={suggested === 'no' ? CORAL : LINE}>
            I can’t
          </button>
        </div>
      </section>
      <p className="text-[16px] text-[var(--ink-2)]">You do not need to sign in. Your answer goes to {from} and the question is closed.</p>
    </Frame>
  );
}
