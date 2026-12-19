/**
 * @file WroteCard.tsx
 * @description "Wil wrote" beside a reply: the newest message of the thread from someone else, in Literata, so the answer is written with the question in sight. It reads the thread, not the mail body, and shows the message's snippet.
 * Used by: the compose view.
 */
import { useEffect, useState } from 'react';
import { getThread } from '@/api/mailApi';
import { displayName } from '@/lib/mailSelect';

export function WroteCard({ thread }: { thread: string }) {
  const [wrote, setWrote] = useState<{ who: string; text: string } | null>(null);
  useEffect(() => {
    let live = true;
    getThread(thread).then(
      (detail) => {
        const message = [...detail.messages].reverse().find((m) => !m.from.me);
        if (live && message) setWrote({ who: displayName(message.from).split(' ')[0] ?? '', text: message.snippet });
      },
      () => undefined,
    );
    return () => {
      live = false;
    };
  }, [thread]);
  if (!wrote) return null;
  return (
    <aside aria-label={`${wrote.who} wrote`} data-testid="wrote" className="m-4 mt-0 flex flex-col gap-1.5 rounded-[var(--radius-list)] border border-[var(--line)] bg-[var(--paper-2)] px-3.5 py-3">
      <h2 className="text-[11px] font-semibold uppercase tracking-[0.08em] text-[var(--ink-2)]">{wrote.who} wrote</h2>
      <p className="text-sm leading-[1.55] text-[var(--ink-2)] [font-family:var(--font-reading)]">“{wrote.text}”</p>
    </aside>
  );
}
