/**
 * @file SendButton.tsx
 * @description Send with its Send later menu: the coral Send button and, joined to it, a menu headed "Send later" with "In 1 hour", "This afternoon 14:00" (before 13:00) or "This evening 19:00" (before 18:00), "Tomorrow 07:30", "Monday 07:30" and a picked time, then "Remind me if no reply" (1 day, 3 days, 1 week or a picked time): the choice shows as a chip of its own on a line above the bar (SendReminderChip, with a bell and a cross to take it back), and the menu gives the focus back to the editor after any choice so Cmd or Ctrl and Enter send, and once the mail is sent the server brings the thread back to the Inbox if nobody has written by then. It is forgotten with the compose view. Send later is at least a minute ahead and at most a year away (compose.md); a picked time outside that is said, not sent. Cmd or Ctrl and Enter send from the editor.
 * Used by: the compose view.
 */
import { memo, useEffect, useRef, useState } from 'react';
import { ChromeIcon } from '@frameer/components';
import { DateTimeField, fromMinutes, type DateTimeValue } from '@frameer/components/ui/date';
import { laterChoices, laterWords, pickedTime } from '@/lib/compose';
import { nowIn } from '@/lib/calendarDates';
import { remindChoices } from '@/lib/reminders';
import { useComposeStore } from '@/stores/composeStore';
import { chooseReminder, useSendReminder } from '@/stores/sendReminderStore';
import { LineIcon } from '@frameer/icons/LineIcon';
import { useMenuFocus } from '@/ui/useMenuFocus';

export interface Later {
  at: string;
  words: string;
}

const MENU_ITEM = 'flex h-9 w-full items-center rounded-md px-3 text-left text-[13.5px] text-[var(--ink)] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]';

/** What "Remind me if no reply" chose, as a line of its own above the bar (never on the bar, never over the text), with a cross to take it back. */
export function SendReminderChip() {
  const remind = useSendReminder((s) => s.pending);
  if (!remind) return null;
  return (
    <p className="mb-2 flex items-center gap-2 self-start rounded-full border border-[var(--line-2)] bg-[var(--paper-2)] py-0.5 pl-3 pr-1 text-[13px] text-[var(--ink)]" data-testid="send-reminder">
      <LineIcon name="bell" size={15} inherit />
      <span>{remind.kind === 'in' ? `Remind me in ${remind.label} if no reply` : `Remind me ${remind.words} if no reply`}</span>
      <button type="button" aria-label="Do not remind me" title="Do not remind me" onClick={() => chooseReminder(null, useComposeStore.getState().draft?.id)} className="flex h-7 w-7 items-center justify-center rounded-full text-[var(--ink-2)] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]">
        ×
      </button>
    </p>
  );
}

/** The editor takes the focus back after a choice in the menu, so Ctrl+Enter sends from where the person was writing. */
function focusEditor(): void {
  // After the menu has given its own focus back to its button.
  setTimeout(() => document.querySelector<HTMLElement>('[role="textbox"][aria-label="Message"], [aria-label="Message"][contenteditable="true"]')?.focus(), 0);
}

export const SendButton = memo(function SendButton({ tz, disabled, onSend }: { tz: string; disabled: boolean; onSend: (later?: Later) => void }) {
  const [open, setOpen] = useState(false);
  const [picking, setPicking] = useState(false);
  const [picked, setPicked] = useState<DateTimeValue | null>(null);
  const [problem, setProblem] = useState('');
  const [remindPicking, setRemindPicking] = useState(false);
  const [remindPicked, setRemindPicked] = useState<DateTimeValue | null>(null);
  const [remindProblem, setRemindProblem] = useState('');
  // A reminder chosen for this mail is not for the next one.
  useEffect(() => () => useSendReminder.getState().set(null), []);
  const box = useRef<HTMLSpanElement>(null);
  useMenuFocus({ open, onOpen: () => setOpen(true), onClose: () => { setOpen(false); setPicking(false); setRemindPicking(false); }, box });

  useEffect(() => {
    if (!open) return;
    const onDown = (event: MouseEvent) => {
      // The pickers float in a portal; a press inside one is not a press outside the menu.
      if (event.target instanceof Element && event.target.closest('[data-floating-panel]')) return;
      if (box.current && event.target instanceof Node && !box.current.contains(event.target)) setOpen(false);
    };
    const onKey = (event: globalThis.KeyboardEvent) => {
      if (event.key === 'Escape' && !document.querySelector('[data-floating-panel]')) setOpen(false);
    };
    document.addEventListener('mousedown', onDown);
    document.addEventListener('keydown', onKey);
    return () => {
      document.removeEventListener('mousedown', onDown);
      document.removeEventListener('keydown', onKey);
    };
  }, [open]);

  const now = nowIn(tz);
  const today = now.date;
  const choices = open ? laterChoices(new Date(), tz) : [];
  const schedule = (at: string) => {
    setOpen(false);
    setPicking(false);
    setPicked(null);
    focusEditor();
    onSend({ at, words: laterWords(at, today) });
  };

  const remindAt = (at: string) => {
    setOpen(false);
    setRemindPicking(false);
    setRemindPicked(null);
    chooseReminder({ kind: 'at', at, words: laterWords(at, today) }, useComposeStore.getState().draft?.id);
    focusEditor();
  };
  const remindIn = open ? remindChoices(new Date(), tz) : [];

  return (
    <span ref={box} className="relative inline-flex items-center">
      <button type="button" title="Send" disabled={disabled} onClick={() => onSend()} className="h-10 max-md:h-11 rounded-l-full bg-[var(--coral-strong)] pl-5 pr-3 text-sm font-semibold text-white outline-none hover:opacity-90 focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] disabled:opacity-60">
        Send
      </button>
      <button
        type="button"
        aria-label="Send later"
        title="Send later"
        aria-haspopup="menu"
        aria-expanded={open}
        disabled={disabled}
        onClick={() => setOpen((o) => !o)}
        className="flex h-10 max-md:h-11 max-md:min-w-11 max-md:justify-center items-center rounded-r-full border-l border-white/35 bg-[var(--coral-strong)] px-2.5 text-white outline-none hover:opacity-90 focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] disabled:opacity-60"
      >
        <ChromeIcon name="chevronDown" size={16} />
      </button>
      {open ? (
        <div role="menu" aria-label="Send later" className="absolute bottom-12 right-0 z-30 w-[236px] rounded-[var(--radius-list)] border border-[var(--line-2)] bg-[var(--paper)] p-1 shadow-[var(--shadow-pill)]">
          <p className="px-3 pb-1 pt-2 text-xs text-[var(--ink-2)]">Send later</p>
          {choices.map((choice) => (
            <button key={choice.id} type="button" role="menuitem" onClick={() => schedule(choice.at)} className={MENU_ITEM}>
              {choice.label}
            </button>
          ))}
          {picking ? (
            <div className="flex flex-col gap-1.5 px-2 pb-2 pt-1">
              <DateTimeField label="Pick a time" value={picked} today={today} min={{ date: now.date, time: fromMinutes(now.minutes) }} onChange={(value) => { setPicked(value); setProblem(''); }} labelClassName="normal-case tracking-normal text-xs font-normal" />
              {problem ? <p role="alert" className="text-xs text-[var(--ink)]">{problem}</p> : null}
              <button
                type="button"
                onClick={() => {
                  const at = picked ? pickedTime(`${picked.date}T${picked.time}`, new Date(), tz) : null;
                  if (at) schedule(at);
                  else setProblem('Pick a time at least a minute ahead, and within a year.');
                }}
                className="h-9 rounded-full bg-[var(--coral-strong)] text-[13px] font-semibold text-white outline-none hover:opacity-90 focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]"
              >
                Send then
              </button>
            </div>
          ) : (
            <button type="button" role="menuitem" onClick={() => setPicking(true)} className={MENU_ITEM}>
              Pick a time…
            </button>
          )}
          <p className="mt-1 border-t border-[var(--line)] px-3 pb-1 pt-2 text-xs text-[var(--ink-2)]">Remind me if no reply in</p>
          {remindIn.map((choice) => (
            <button key={choice.id} type="button" role="menuitem" onClick={() => { chooseReminder({ kind: 'in', id: choice.id, label: choice.label }, useComposeStore.getState().draft?.id); setOpen(false); focusEditor(); }} className={MENU_ITEM}>
              {choice.label}
            </button>
          ))}
          {remindPicking ? (
            <div className="flex flex-col gap-1.5 px-2 pb-2 pt-1">
              <DateTimeField label="Remind me at" value={remindPicked} today={today} min={{ date: now.date, time: fromMinutes(now.minutes) }} onChange={(value) => { setRemindPicked(value); setRemindProblem(''); }} labelClassName="normal-case tracking-normal text-xs font-normal" />
              {remindProblem ? <p role="alert" className="text-xs text-[var(--ink)]">{remindProblem}</p> : null}
              <button
                type="button"
                onClick={() => {
                  const at = remindPicked ? pickedTime(`${remindPicked.date}T${remindPicked.time}`, new Date(), tz) : null;
                  if (at) remindAt(at);
                  else setRemindProblem('Pick a time at least a minute ahead, and within a year.');
                }}
                className="h-9 rounded-full bg-[var(--coral-strong)] text-[13px] font-semibold text-white outline-none hover:opacity-90 focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]"
              >
                Remind me then
              </button>
            </div>
          ) : (
            <button type="button" role="menuitem" onClick={() => setRemindPicking(true)} className={MENU_ITEM}>
              Pick a reminder time…
            </button>
          )}
        </div>
      ) : null}
    </span>
  );
});
