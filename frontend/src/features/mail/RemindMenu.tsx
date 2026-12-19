/**
 * @file RemindMenu.tsx
 * @description "Remind me if no reply" on a sent thread's bar: a bell with a menu of 1 day, 3 days, 1 week and "Pick a time…" (the picker of Snooze), and "Cancel the reminder" once one is set (the button then shows pressed and its title says when). If nobody else has written in the thread by then, it comes back to the top of the Inbox as "No reply yet"; otherwise nothing happens. Needs a connection: the reminder is kept on the server.
 * Used by: the thread bar (MailBar's ThreadButtons), for a thread whose newest message is the person's own.
 */
import { useEffect, useRef, useState } from 'react';
import { LineIcon } from '@frameer/icons/LineIcon';
import { remindChoices } from '@/lib/reminders';
import { laterWords } from '@/lib/compose';
import { nowIn } from '@/lib/calendarDates';
import { useHouseholdStore } from '@/stores/householdStore';
import { reminderOf, useMailReminders } from '@/stores/mailRemindersStore';
import { useMenuFocus } from '@/ui/useMenuFocus';
import { menuPortal, useMenuAt } from './useMenuAt';
import { PickATime } from './SnoozeMenu';
import { REMIND_OPEN_EVENT } from './remindOpen';
import { useShortcut } from '@/lib/shortcuts';

const ITEM = 'flex h-9 w-full items-center gap-2 rounded-md px-3 text-left text-[13.5px] text-[var(--ink)] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]';

export function RemindMenu({ thread, toolClass }: { thread: string; toolClass: string }) {
  const tz = useHouseholdStore((s) => s.household?.timeZone ?? 'Europe/Amsterdam');
  const mine = useMailReminders((s) => reminderOf(s.reminders, thread));
  const [open, setOpen] = useState(false);
  const [picking, setPicking] = useState(false);
  const box = useRef<HTMLSpanElement>(null);
  useShortcut('mail.remind', () => setOpen(true));
  const { menu, at } = useMenuAt(open, box);
  useMenuFocus({ open, onOpen: () => setOpen(true), onClose: () => { setOpen(false); setPicking(false); }, box, menu });
  useEffect(() => {
    void useMailReminders.getState().load();
  }, [thread]);
  useEffect(() => {
    const onOpen = (event: Event) => {
      if (event instanceof CustomEvent && event.detail === thread) setOpen(true);
    };
    window.addEventListener(REMIND_OPEN_EVENT, onOpen);
    return () => window.removeEventListener(REMIND_OPEN_EVENT, onOpen);
  }, [thread]);

  useEffect(() => {
    if (!open) return;
    const onDown = (event: MouseEvent) => {
      if (event.target instanceof Element && event.target.closest('[data-floating-panel]')) return;
      if (box.current && event.target instanceof Node && !box.current.contains(event.target) && !menu.current?.contains(event.target)) setOpen(false);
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
  }, [open, menu]);

  const close = () => {
    setOpen(false);
    setPicking(false);
  };
  const today = nowIn(tz).date;
  const set = (at: string, words = laterWords(at, today)) => void useMailReminders.getState().remind(thread, at, words);
  const choices = open ? remindChoices(new Date(), tz) : [];
  const title = mine ? `Reminder ${laterWords(mine.due, today)} if nobody replies` : 'Remind me if no reply (a bell: you are told if nobody answers by the time you pick)';
  return (
    <span ref={box} className="relative">
      <button type="button" aria-haspopup="menu" aria-expanded={open} aria-label="Remind me if no reply" title={title} data-on={mine ? '' : undefined} data-testid="remind-button" onClick={() => (open ? close() : setOpen(true))} className={`${toolClass} data-[on]:bg-[var(--paper-3)] data-[on]:text-[var(--ink)] data-[on]:shadow-[inset_0_0_0_1px_var(--line-2)]`}>
        <LineIcon name="bell" size={18} inherit />
      </button>
      {open ? (
        menuPortal(
        <div ref={menu} style={at} role="menu" aria-label="Remind me if no reply" className="fixed z-50 w-[236px] rounded-[var(--radius-list)] border border-[var(--line-2)] bg-[var(--paper)] p-1 shadow-[var(--shadow-pill)]" data-testid="remind-menu">
          <p className="px-3 pb-1 pt-1.5 text-xs text-[var(--ink-2)]">Remind me if no one has replied in</p>
          {choices.map((choice) => (
            <button
              key={choice.id}
              type="button"
              role="menuitem"
              onClick={() => {
                set(choice.at, choice.words);
                close();
              }}
              className={ITEM}
            >
              {choice.label}
            </button>
          ))}
          {picking ? (
            <PickATime tz={tz} onPick={(at) => set(at)} onDone={close} action="Remind me then" />
          ) : (
            <button type="button" role="menuitem" onClick={() => setPicking(true)} className={ITEM}>
              Pick a time…
            </button>
          )}
          {mine ? (
            <button
              type="button"
              role="menuitem"
              onClick={() => {
                void useMailReminders.getState().cancel(thread);
                close();
              }}
              className={ITEM}
            >
              Cancel the reminder
            </button>
          ) : null}
        </div>)
      ) : null}
    </span>
  );
}
