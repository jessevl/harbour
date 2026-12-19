/**
 * @file GuestChangePrompt.tsx
 * @description The one question about a change to an event with guests: "Send the change to Koos?" with Send and Don't send. It is a small bar at the foot of the calendar (above the tab bar on the phone), not a toast with an Undo, because the answer matters as much as the change: a dialog would hide the week the change was just made on, and an anchored popover would have to follow a block that may be scrolled away. Ignoring it means Don't send after 15 seconds (nothing is ever mailed without a press), and it never covers the open card's actions.
 * Used by: the calendar page (desktop and phone).
 */
import { useEffect } from 'react';
import { toastInfo } from '@frameer/components';
import { queueGuestUpdate } from '@/sync/dav/operations';
import { useGuestChangeStore } from '@/stores/guestChangeStore';

/** How long the question waits before it counts as Don't send. */
const ASK_MS = 15000;

export function GuestChangePrompt() {
  const asking = useGuestChangeStore((s) => s.asking);
  const answer = useGuestChangeStore((s) => s.answer);
  const key = asking ? `${asking.id}|${asking.names}|${asking.title}` : '';

  // No answer is Don't send; a changed question (more changes made) gets its time again.
  useEffect(() => {
    if (!key) return undefined;
    const timer = setTimeout(() => answer(), ASK_MS);
    return () => clearTimeout(timer);
  }, [key, answer]);

  if (!asking) return null;
  const send = () => {
    const sent = answer();
    if (!sent) return;
    void queueGuestUpdate(sent.id, sent.emails);
    toastInfo(`Update sent to ${sent.names}`);
  };
  return (
    <div
      role="group"
      aria-label={`Send the change to ${asking.names}?`}
      data-testid="send-change"
      className="fixed bottom-[calc(var(--phone-bottom,84px)+68px)] left-1/2 z-50 flex w-[min(92vw,420px)] -translate-x-1/2 flex-wrap items-center gap-x-3 gap-y-2 rounded-[var(--radius-list)] border border-[var(--line)] bg-[var(--paper)] px-4 py-3 shadow-[var(--shadow-float)] md:bottom-6"
    >
      <p className="min-w-0 flex-1 basis-[200px] text-[14px] text-[var(--ink)]">
        Send the change to <b className="font-semibold">{asking.names}</b>?
        <span className="block truncate text-[12.5px] text-[var(--ink-2)]">{asking.title}</span>
      </p>
      <div className="flex items-center gap-2">
        <button type="button" onClick={() => answer()} className="h-9 rounded-full border border-[var(--line-2)] px-4 text-[13px] text-[var(--ink)] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]">
          Don't send
        </button>
        <button type="button" onClick={send} className="h-9 rounded-full bg-[var(--coral-strong)] px-4 text-[13px] font-semibold text-white outline-none hover:opacity-90 focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]">
          Send
        </button>
      </div>
    </div>
  );
}
