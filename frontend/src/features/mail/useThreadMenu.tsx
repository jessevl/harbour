/**
 * @file useThreadMenu.tsx
 * @description The menu of one thread row: threadMenu's list with its actions wired to the mail store (flags, Archive, Snooze and Wake now, Move, Show under, Mute, Move to Home mailbox, Spam, Block sender (asked first) and Delete as the list's place allows), to compose (Reply, Reply all and Forward go to the thread first and answer it there, since a reply is made from its newest message and shows at the thread's foot) and to the calendar ("Make an event from this mail…" reads the thread's newest message and opens the calendar's new-event panel with a draft that carries it as its source, so the event says where it came from; nothing is created until the person presses Create). The account's folders are loaded when the menu first opens.
 * Nothing here subscribes to a store or to the screen's width while the menu is closed: a list has fifty rows, and six subscriptions and a matchMedia hook on each would be costly. The menu reads the stores when it is built, and follows them only while it is open (the folders arrive after it opens). `phone`, `today` and `place` come from the list.
 * `openPick` opens only one part of it (Snooze's times, Move's folders, Remind's days) under a quick action's button or a swiped row, from the same menu, so a row carries no second one.
 * Used by: ThreadRow.
 */
import { useEffect, useReducer, useRef, useState } from 'react';
import { useNavigate } from '@tanstack/react-router';
import { useContextMenu, type ContextMenuResult, type FloatingAnchor } from '@frameer/components';
import { getThread } from '@/api/mailApi';
import type { ThreadRow } from '@/api/mailTypes';
import { useHouseholdStore } from '@/stores/householdStore';
import { useAuthStore } from '@/stores/authStore';
import { useMailAccountsStore } from '@/stores/mailAccountsStore';
import { useMailSelectionStore } from '@/stores/mailSelectionStore';
import { useMailStore } from '@/stores/mailStore';
import { useNavigationStore } from '@/stores/navigationStore';
import { canMoveHome, subjectOf } from '@/lib/mailSelect';
import type { Place } from '@/lib/mailSelection';
import { replyFromRow } from './replyStart';
import { SnoozeDialog } from './SnoozeMenu';
import { useMailReminders } from '@/stores/mailRemindersStore';
import { snoozeUntil } from './snoozeAt';
import { threadMenu } from './threadMenu';
import { askToBlock } from './askToBlock';
import { eventTitle, mailEventFor } from '@/lib/mailEvent';

export type ThreadMenuPart = 'snooze' | 'move' | 'remind';

export function useThreadMenu(row: ThreadRow, href: string, today: string, phone: boolean, place?: Place): ContextMenuResult & { openPick: (part: ThreadMenuPart, anchor: FloatingAnchor) => void } {
  const navigate = useNavigate();
  // The part a quick action opened; null is the whole menu (a right click, the … button). Forgotten once the menu closes.
  const only = useRef<ThreadMenuPart | null>(null);
  const [picking, setPicking] = useState(false);
  // Only the open menu follows the accounts' stores; this makes it draw again when the folders arrive.
  const [, follow] = useReducer((n: number) => n + 1, 0);

  const makeEvent = async () => {
    const detail = await getThread(row.id);
    const newest = detail.messages[detail.messages.length - 1];
    if (!newest) return;
    // The calendar store stays out of the mail chunk until this is used.
    const { useCalendarStore } = await import('@/stores/calendarStore');
    useCalendarStore.getState().select(null);
    // A mail in the person's own account makes an event for them; the Home mailbox's is for nobody until chosen.
    const forWho = mailEventFor(useMailAccountsStore.getState().accounts.find((a) => a.id === row.account), useAuthStore.getState().me?.id);
    useCalendarStore.getState().setDraft({ title: eventTitle(row.subject), day: today, from: 9 * 60, to: 10 * 60, for: forWho, location: '', rrule: '', calendar: 'family', source: newest.messageId });
    useNavigationStore.getState().setSidePanelOpen(true);
    await navigate({ to: '/calendar' });
  };

  const menu = useContextMenu(
    () => {
      const accounts = useMailAccountsStore.getState();
      const tz = useHouseholdStore.getState().household?.timeZone ?? 'Europe/Amsterdam';
      const items = threadMenu(row, {
        folders: accounts.folders[row.account],
        canHome: canMoveHome(row, accounts.accounts),
        snooze: { now: new Date(), tz },
        remind: { now: new Date(), tz },
        place,
        actions: {
          open: () => void navigate({ to: href }),
          reply: (kind) => void replyFromRow(navigate, phone, row.id, href, kind),
          flags: (change) => void useMailStore.getState().setFlags(row.id, change),
          archive: () => void useMailStore.getState().archive(row.id),
          snooze: (at) => snoozeUntil(row.id, at, tz),
          pickSnooze: () => setPicking(true),
          wake: () => void useMailStore.getState().unsnooze(row.id),
          remind: (at, words) => void useMailReminders.getState().remind(row.id, at, words),
          mute: () => void useMailStore.getState().setMuted(row.id, !row.muted),
          move: (target) => void useMailStore.getState().move(row.id, target),
          chip: (chip) => void useMailStore.getState().moveChip(row.id, chip, false),
          moveHome: () => void useMailStore.getState().moveHome(row.id),
          makeEvent: () => void makeEvent(),
          print: () => void navigate({ to: '/mail/print/$threadId', params: { threadId: row.id } }),
          block: () => askToBlock(row),
          select: phone ? () => useMailSelectionStore.getState().startSelecting(row.id) : undefined,
        },
      });
      const part = only.current;
      return part ? (items.find((item) => item.id === part)?.children ?? []) : items;
    },
    { label: `Actions for ${subjectOf(row.subject)}` },
  );

  const { isOpen } = menu;
  useEffect(() => {
    if (!isOpen) {
      only.current = null;
      return;
    }
    if (!useMailAccountsStore.getState().folders[row.account]) void useMailAccountsStore.getState().loadFolders(row.account);
    return useMailAccountsStore.subscribe(follow);
  }, [isOpen, row.account]);
  const openPick = (part: ThreadMenuPart, anchor: FloatingAnchor) => {
    only.current = part;
    // Move's folders may still be loading: the whole menu opens instead, and follows them in.
    if (!menu.open(anchor)) {
      only.current = null;
      menu.open(anchor);
    }
  };
  return { ...menu, openPick, menu: <>{menu.menu}{picking ? <SnoozeDialog thread={row.id} onClose={() => setPicking(false)} /> : null}</> };
}

