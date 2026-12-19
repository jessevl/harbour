/**
 * @file threadMenu.ts
 * @description The right-click menu of a thread row, as a pure list so it is tested without a screen, every item with a line icon: Open, Select (a phone's), the three ways to answer, read or unread and the star, Archive (or Back to Inbox for a thread outside it), Snooze with its ready times, a folder to move to, where it shows (the Inbox or Updates), "Move to Home mailbox" where it is allowed, "Make an event from this mail…", Print, Mute or Unmute, Spam, "Block {sender}…" (asked first; not in Sent or Drafts, nor for a thread only the person wrote) and Delete. Keys are hinted only where the mail page binds them (R, A, F, E, M). Items a person may not use are left out, not disabled: in Sent, Drafts and Spam there is no Spam, in Trash no Delete, and "Show in" is for Inbox threads only. Snooze offers Wake now for a thread that waits.
 * Used by: ThreadRow.
 */
import type { ContextMenuItem } from '@frameer/components';
import { CHIPS, type ChipFilter, type MailFolder, type ThreadRow } from '@/api/mailTypes';
import { chipLabel, moveTargets } from '@/lib/mailSelect';
import { canReturnToInbox, type Place } from '@/lib/mailSelection';
import { remindChoices } from '@/lib/reminders';
import { snoozeChoices } from '@/lib/snooze';
import { blockTarget } from '@/lib/mailBlock';
import type { MoveTarget } from '@/stores/mailStore';

export interface ThreadMenuActions {
  open: () => void;
  reply: (kind: 'reply' | 'reply-all' | 'forward') => void;
  flags: (change: { flagged?: boolean; seen?: boolean }) => void;
  archive: () => void;
  /** Snooze until an instant (ISO, with an offset). */
  snooze: (at: string) => void;
  /** Opens the date and time picker. */
  pickSnooze: () => void;
  /** Wakes a snoozed thread now. */
  wake: () => void;
  /** Mutes or unmutes, as the thread is not or is muted now. */
  mute: () => void;
  move: (target: MoveTarget) => void;
  chip: (chip: ChipFilter) => void;
  moveHome: () => void;
  makeEvent: () => void;
  /** Opens the print view of the thread. */
  print: () => void;
  /** Asks, then blocks the sender (a rule to Spam) and moves the thread there. */
  block: () => void;
  /** Looks for a reply at an instant and says it in `words`; with `remind` in the context, Sent threads offer it ("Remind me if no reply"). */
  remind?: (at: string, words: string) => void;
  /** Starts selecting with this thread (a phone's way in, since it has no checkbox on hover). */
  select?: () => void;
}

export interface ThreadMenuContext {
  /** The thread's account's folders once they are loaded; the folder list is empty until then. */
  folders: readonly MailFolder[] | undefined;
  actions: ThreadMenuActions;
  /** "Move to Home mailbox" is offered (see canMoveHome). */
  canHome?: boolean;
  /** The ready Snooze times, from lib/snooze at the moment the menu opens; none leaves the item out. */
  snooze?: { now: Date; tz: string };
  /** The ready times of "Remind me if no reply" (lib/reminders) for a Sent thread; none leaves the item out. */
  remind?: { now: Date; tz: string };
  /** Where the list is: Spam and Delete are left out where they make no sense. Unknown (a search hit) offers both. */
  place?: Place;
}

export function threadMenu(row: ThreadRow, { folders, actions, snooze, remind, canHome, place }: ThreadMenuContext): ContextMenuItem[] {
  const current: ChipFilter = row.chip === 'updates' ? 'updates' : 'inbox';
  const targets = folders ? moveTargets(folders, row.account) : [];
  const items: ContextMenuItem[] = [
    { id: 'open', label: 'Open', line: 'open', onClick: actions.open },
    ...(actions.select ? [{ id: 'select', line: 'select' as const, label: 'Select', onClick: actions.select }] : []),
    { id: 'reply', label: 'Reply', line: 'reply', hint: 'R', divider: true, onClick: () => actions.reply('reply') },
    { id: 'reply-all', label: 'Reply all', line: 'replyall', hint: 'A', onClick: () => actions.reply('reply-all') },
    { id: 'forward', label: 'Forward', line: 'forward', hint: 'F', onClick: () => actions.reply('forward') },
    { id: 'read', label: row.unread ? 'Mark as read' : 'Mark as unread', line: row.unread ? ('markread' as const) : ('markunread' as const), divider: true, onClick: () => actions.flags({ seen: row.unread }) },
    { id: 'star', label: row.flagged ? 'Remove star' : 'Star', line: 'star', onClick: () => actions.flags({ flagged: !row.flagged }) },
    ...(row.inbox
      ? [{ id: 'archive', label: 'Archive', line: 'archive' as const, hint: 'E', divider: true, onClick: actions.archive }]
      : canReturnToInbox(row, place, folders)
        ? [{ id: 'inbox', label: 'Back to Inbox', line: 'inbox' as const, divider: true, onClick: () => actions.move({ to: 'inbox' }) }]
        : []),
    ...(snooze && (row.inbox || row.snoozedUntil) ? [snoozeItem(row, snooze, actions)] : []),
    ...(remind && actions.remind && place === 'sent' ? [remindItem(remind, actions.remind)] : []),
    {
      id: 'move',
      label: 'Move to folder…',
      line: 'moveto',
      onClick: () => undefined,
      children: targets.map((folder) => ({ id: `move-${folder.id}`, label: folder.name, line: 'folder', onClick: () => actions.move({ folder: folder.id, name: folder.name }) })),
    },
  ];
  // A folder list still loading has nothing to offer yet: the item is left out until it is there.
  if (targets.length === 0) items.pop();
  if (row.inbox) {
    CHIPS.forEach((chip, i) => items.push({ id: `chip-${chip}`, label: chipLabel(chip), line: 'tag', checked: current === chip, ...(i === 0 ? { heading: 'Show in', divider: true } : {}), onClick: () => actions.chip(chip) }));
  }
  items.push({ id: 'mute', label: row.muted ? 'Unmute' : 'Mute', line: 'mute', hint: 'M', divider: true, onClick: actions.mute });
  if (canHome) items.push({ id: 'home', label: 'Move to Home mailbox', line: 'home', divider: true, onClick: actions.moveHome });
  items.push(
    { id: 'make-event', label: 'Make an event from this mail…', line: 'calendar', divider: true, onClick: actions.makeEvent },
    { id: 'print', label: 'Print', line: 'print', onClick: actions.print },
  );
  const outbox = place === 'sent' || place === 'drafts';
  const sender = outbox ? null : blockTarget(row);
  const ends: ContextMenuItem[] = [
    ...(outbox || place === 'spam' ? [] : [{ id: 'spam', label: 'Spam', line: 'spam' as const, onClick: () => actions.move({ to: 'spam' }) }]),
    ...(sender ? [{ id: 'block', label: `Block ${sender.name}…`, line: 'shield' as const, onClick: actions.block }] : []),
    ...(place === 'trash' ? [] : [{ id: 'delete', label: 'Delete', line: 'trash' as const, variant: 'danger' as const, onClick: () => actions.move({ to: 'trash' }) }]),
  ];
  return [...items, ...ends.map((item, i) => (i === 0 ? { ...item, divider: true } : item))];
}

/** Snooze with its ready times and "Pick a time…" below it; a thread that waits already can be woken from it. */
function snoozeItem(row: ThreadRow, { now, tz }: { now: Date; tz: string }, actions: ThreadMenuActions): ContextMenuItem {
  return {
    id: 'snooze',
    label: 'Snooze',
    line: 'snooze',
    onClick: () => undefined,
    children: [
      ...snoozeChoices(now, tz).map((choice): ContextMenuItem => ({ id: `snooze-${choice.id}`, label: choice.label, line: 'snooze', onClick: () => actions.snooze(choice.at) })),
      { id: 'snooze-pick', label: 'Pick a time…', line: 'calendar', onClick: actions.pickSnooze },
      ...(row.snoozedUntil ? [{ id: 'snooze-wake', label: 'Wake now', line: 'bell' as const, onClick: actions.wake }] : []),
    ],
  };
}

/** "Remind me if no reply": a day, three days or a week; a time picked by hand is on the thread's bar. */
function remindItem({ now, tz }: { now: Date; tz: string }, remind: (at: string, words: string) => void): ContextMenuItem {
  return {
    id: 'remind',
    label: 'Remind me if no reply',
    line: 'bell',
    onClick: () => undefined,
    children: remindChoices(now, tz).map((choice): ContextMenuItem => ({ id: `remind-${choice.id}`, label: `In ${choice.label}`, line: 'bell', onClick: () => remind(choice.at, choice.words) })),
  };
}
