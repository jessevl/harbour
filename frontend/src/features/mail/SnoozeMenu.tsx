/**
 * @file SnoozeMenu.tsx
 * @description Snooze: the bar's Snooze menu (the open thread's, or the selection's), opened by B, with the ready times of lib/snooze.ts (Later today 18:00 or Tonight 20:00, Tomorrow 07:30, Saturday 09:00, Monday 07:30) and "Pick a time…" with Frameer's date and time fields; also the same picker in a dialog, for the row menu's "Pick a time…". A picked time is at least a minute ahead and at most a year away; outside that it is said, not sent. The mail moves to the provider's snooze folder and comes back to the Inbox at that time.
 * Used by: MailBar and MailSelectionPill (the menu) and useThreadMenu (the dialog).
 */
import { useEffect, useRef, useState } from 'react';
import { Modal } from '@frameer/components';
import { DateTimeField, fromMinutes, type DateTimeValue } from '@frameer/components/ui/date';
import { LineIcon } from '@frameer/icons/LineIcon';
import { nowIn } from '@/lib/calendarDates';
import { pickedTime } from '@/lib/compose';
import { snoozeChoices } from '@/lib/snooze';
import { useHouseholdStore } from '@/stores/householdStore';
import { useShortcut } from '@/lib/shortcuts';
import { useMenuFocus } from '@/ui/useMenuFocus';
import { menuPortal, useMenuAt } from './useMenuAt';
import { snoozeUntil } from './snoozeAt';

const ITEM = 'flex h-9 w-full items-center gap-2 rounded-md px-3 text-left text-[13.5px] text-[var(--ink)] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]';
const PRIMARY = 'h-9 rounded-full bg-[var(--coral-strong)] px-4 text-[13px] font-semibold text-white outline-none hover:opacity-90 focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]';

const useZone = (): string => useHouseholdStore((s) => s.household?.timeZone ?? 'Europe/Amsterdam');

/** The date and time fields with the button that snoozes (or, with `action`, does what the caller says: the Remind menu's "Remind me then"); `onDone` runs once the time is accepted. */
export function PickATime({ tz, onPick, onDone, action = 'Snooze until then' }: { tz: string; onPick: (at: string) => void; onDone: () => void; action?: string }) {
  const [picked, setPicked] = useState<DateTimeValue | null>(null);
  const [problem, setProblem] = useState('');
  const now = nowIn(tz);
  return (
    <div className="flex flex-col gap-1.5 px-2 pb-2 pt-1">
      <DateTimeField label="Pick a time" value={picked} today={now.date} min={{ date: now.date, time: fromMinutes(now.minutes) }} onChange={(value) => { setPicked(value); setProblem(''); }} labelClassName="normal-case tracking-normal text-xs font-normal" />
      {problem ? <p role="alert" className="text-xs text-[var(--ink)]">{problem}</p> : null}
      <button
        type="button"
        onClick={() => {
          const at = picked ? pickedTime(`${picked.date}T${picked.time}`, new Date(), tz) : null;
          if (!at) {
            setProblem('Pick a time at least a minute ahead, and within a year.');
            return;
          }
          onPick(at);
          onDone();
        }}
        className={PRIMARY}
      >
        {action}
      </button>
    </div>
  );
}

/** "Pick a time…" of the row menu, as a dialog. */
export function SnoozeDialog({ thread, onClose }: { thread: string; onClose: () => void }) {
  const tz = useZone();
  return (
    <Modal isOpen onClose={onClose} title="Snooze until…" size="sm">
      <PickATime tz={tz} onPick={(at) => snoozeUntil(thread, at, tz)} onDone={onClose} />
    </Modal>
  );
}

/**
 * The bar's Snooze button and its menu (B opens it). `onPick` gets the chosen instant and the zone (the thread bar snoozes one thread, the selection pill several); `onWake` adds "Wake now" for a snoozed thread (or a selection that all waits). Snoozing takes the thread out of the list, and the page opens the next one (mailLeave).
 */
export function SnoozeMenu({ snoozed, onPick, onWake, toolClass }: { snoozed: boolean; onPick: (at: string, tz: string) => void; onWake?: () => void; toolClass: string }) {
  const tz = useZone();
  const [open, setOpen] = useState(false);
  const [picking, setPicking] = useState(false);
  const box = useRef<HTMLSpanElement>(null);
  useShortcut('mail.snooze', () => setOpen(true));
  const { menu, at } = useMenuAt(open, box);
  useMenuFocus({ open, onOpen: () => setOpen(true), onClose: () => { setOpen(false); setPicking(false); }, box, menu });

  useEffect(() => {
    if (!open) return;
    const onDown = (event: MouseEvent) => {
      // The pickers float in a portal; a press inside one is not a press outside the menu.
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
  const choices = open ? snoozeChoices(new Date(), tz) : [];
  return (
    <span ref={box} className="relative">
      <button type="button" aria-haspopup="menu" aria-expanded={open} aria-label="Snooze" title={snoozed ? 'Snoozed: change or wake' : 'Snooze (B)'} data-on={snoozed ? '' : undefined} onClick={() => (open ? close() : setOpen(true))} className={`${toolClass} data-[on]:bg-[var(--paper-3)] data-[on]:text-[var(--ink)] data-[on]:shadow-[inset_0_0_0_1px_var(--line-2)]`}>
        <LineIcon name="recent" size={18} inherit />
      </button>
      {open ? (
        menuPortal(
        <div ref={menu} style={at} role="menu" aria-label="Snooze" className="fixed z-50 w-[236px] rounded-[var(--radius-list)] border border-[var(--line-2)] bg-[var(--paper)] p-1 shadow-[var(--shadow-pill)]" data-testid="snooze-menu">
          {choices.map((choice) => (
            <button
              key={choice.id}
              type="button"
              role="menuitem"
              onClick={() => {
                onPick(choice.at, tz);
                close();
              }}
              className={ITEM}
            >
              {choice.label}
            </button>
          ))}
          {picking ? (
            <PickATime
              tz={tz}
              onPick={(at) => onPick(at, tz)}
              onDone={() => {
                close();
              }}
            />
          ) : (
            <button type="button" role="menuitem" onClick={() => setPicking(true)} className={ITEM}>
              Pick a time…
            </button>
          )}
          {snoozed && onWake ? (
            <button
              type="button"
              role="menuitem"
              onClick={() => {
                onWake();
                close();
              }}
              className={ITEM}
            >
              Wake now
            </button>
          ) : null}
        </div>)
      ) : null}
    </span>
  );
}
