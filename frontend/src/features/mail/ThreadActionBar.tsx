/**
 * @file ThreadActionBar.tsx
 * @description The bottom bar of an open thread on a phone: Archive (Back to Inbox for a thread outside the Inbox), Snooze (for a thread in the Inbox or one that waits), Move, Star, Reply and More, in the place of the tab bar, which it hides while a thread is open. Reply answers the sender; Reply all and Forward are in More. Snooze is a sheet of the ready times, "Pick a time…" and, for a thread that waits, Wake now (the thread's menu, without the rest of it). Move is a sheet of where the thread can go (the Inbox or Updates, the account’s folders, Spam, Trash, as the place allows); More is a sheet with the thread's whole menu, the one a right click opens on a desktop (Mute or Unmute and Block sender among it). Each button is a 56 px tall target with its word under the icon. Archive is optimistic with an Undo toast, as everywhere; an action that takes the thread out of the list goes back to the list (the page, through mailLeave).
 * Used by: the mail page on a phone.
 */
import { useEffect, useState } from 'react';
import { useContextMenu, type ContextMenuItem } from '@frameer/components';
import { LineIcon, type LineName } from '@frameer/icons/LineIcon';
import type { ThreadRow } from '@/api/mailTypes';
import { canReturnToInbox, type Place } from '@/lib/mailSelection';
import { useToday } from '@/lib/useToday';
import { usePhoneBar } from '@/ui/usePhoneBar';
import { useHouseholdStore } from '@/stores/householdStore';
import { useMailAccountsStore } from '@/stores/mailAccountsStore';
import { useMailStore } from '@/stores/mailStore';
import { useStartDraft } from './replyStart';
import { SnoozeDialog } from './SnoozeMenu';
import { snoozeUntil } from './snoozeAt';
import { threadMenu } from './threadMenu';
import { useThreadMenu } from './useThreadMenu';

function Action({ line, label, onClick, pressed, haspopup }: { line: LineName; label: string; onClick: (target: HTMLElement) => void; pressed?: boolean; haspopup?: boolean }) {
  return (
    <button type="button" className="fr-tab" aria-pressed={pressed} aria-haspopup={haspopup ? 'menu' : undefined} onClick={(event) => onClick(event.currentTarget)}>
      <LineIcon name={line} size={22} inherit />
      <span>{label}</span>
    </button>
  );
}

export function ThreadActionBar({ thread, href, place }: { thread: ThreadRow; href: string; place?: Place }) {
  const start = useStartDraft();
  const today = useToday();
  // This bar is the phone's.
  const more = useThreadMenu(thread, href, today, true, place);
  const folders = useMailAccountsStore((s) => s.folders[thread.account]);
  const store = useMailStore.getState;
  const tz = useHouseholdStore((s) => s.household?.timeZone ?? 'Europe/Amsterdam');
  const [picking, setPicking] = useState(false);

  // Snooze: the ready times of the thread's menu and "Pick a time…", without the rest of it.
  const snooze = useContextMenu(
    () => {
      const all = threadMenu(thread, {
        folders: undefined,
        snooze: { now: new Date(), tz },
        actions: {
          open: () => undefined,
          reply: () => undefined,
          flags: () => undefined,
          archive: () => undefined,
          snooze: (at) => snoozeUntil(thread.id, at, tz),
          pickSnooze: () => setPicking(true),
          wake: () => void store().unsnooze(thread.id),
          mute: () => undefined,
          move: () => undefined,
          chip: () => undefined,
          moveHome: () => undefined,
          makeEvent: () => undefined,
          print: () => undefined,
          block: () => undefined,
        },
      });
      return all.find((item) => item.id === 'snooze')?.children ?? [];
    },
    { label: 'Snooze this thread' },
  );

  // Move: the destinations of the thread's menu, without the rest of it.
  const move = useContextMenu(
    () => {
      const all = threadMenu(thread, {
        folders,
        place,
        actions: {
          open: () => undefined,
          reply: () => undefined,
          flags: () => undefined,
          archive: () => undefined,
          snooze: () => undefined,
          pickSnooze: () => undefined,
          wake: () => undefined,
          mute: () => undefined,
          move: (target) => void store().move(thread.id, target),
          chip: (chip) => void store().moveChip(thread.id, chip, false),
          moveHome: () => undefined,
          makeEvent: () => undefined,
          print: () => undefined,
          block: () => undefined,
        },
      });
      const out: ContextMenuItem[] = [];
      for (const item of all) {
        if (item.id === 'move') out.push(...(item.children ?? []).map((child, i) => (i === 0 ? { ...child, heading: 'To a folder', divider: true } : child)));
        else if (item.id.startsWith('chip-') || item.id === 'spam' || item.id === 'delete') out.push(item);
      }
      return out;
    },
    { label: 'Move this thread' },
  );
  useEffect(() => {
    if (move.isOpen && !folders) void useMailAccountsStore.getState().loadFolders(thread.account);
  }, [move.isOpen, folders, thread.account]);

  usePhoneBar('thread');
  return (
    <>
      <div aria-hidden="true" data-testid="thread-bar-fade" className="pointer-events-none fixed inset-x-0 bottom-0 z-[39]" style={{ height: 'calc(112px + env(safe-area-inset-bottom, 0px))', background: 'linear-gradient(to top, var(--canvas) calc(50px + env(safe-area-inset-bottom, 0px)), transparent)' }} />
      <div role="toolbar" aria-label="This thread" className="fr-tabs" data-testid="thread-actions">
        {thread.inbox ? (
          <Action
            line="archive"
            label="Archive"
            onClick={() => void store().archive(thread.id)}
          />
        ) : canReturnToInbox(thread, place, folders) ? (
          <Action
            line="inbox"
            label="Inbox"
            onClick={() => void store().move(thread.id, { to: 'inbox' })}
          />
        ) : null}
        {thread.inbox || thread.snoozedUntil ? <Action line="snooze" label="Snooze" haspopup pressed={thread.snoozedUntil !== ''} onClick={(target) => snooze.open(target)} /> : null}
        <Action line="moveto" label="Move" haspopup onClick={(target) => move.open(target)} />
        <Action line="star" label={thread.flagged ? 'Starred' : 'Star'} pressed={thread.flagged} onClick={() => void store().setFlags(thread.id, { flagged: !thread.flagged })} />
        <Action line="reply" label="Reply" onClick={() => void start('reply')} />
        <Action line="more" label="More" haspopup onClick={(target) => more.open(target)} />
      </div>
      {snooze.menu}
      {picking ? <SnoozeDialog thread={thread.id} onClose={() => setPicking(false)} /> : null}
      {move.menu}
      {more.menu}
    </>
  );
}
