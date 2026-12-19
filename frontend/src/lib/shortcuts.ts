/**
 * @file shortcuts.ts
 * @description Harbour's keyboard shortcuts: the keymap (id, scope, keys, label), which stays here, and the registry Frameer's `createShortcuts` builds from it (`resolve`, the handlers that features add through `useShortcut`, and the one `keydown` listener the shell calls). The rows of the shortcut list and the sheet come from the same keymap, so they cannot drift from what fires.
 *
 * Scopes: `global` (always on), `mail` (the mail page is open), `mail.thread` (a thread is open), `calendar` (the calendar page is open). A scope is active when a feature has registered a handler for its ids; there is no other switch, so a key does nothing on a page that does not handle it.
 *
 * Nothing fires (Frameer's rules): while typing (Ctrl/Cmd+K, marked `inFields`, is the one exception, in a plain field); with Alt held, or with Ctrl or Cmd held unless the key is a `mod` chord (Ctrl/Cmd+A); when the event is `defaultPrevented`; inside a dialog, menu, grid, listbox or slider; on an event block; for Shift+arrows. A pending `g` takes the next key, so `g e` jumps and never archives.
 *
 * Used by: the shell (the one listener), the mail, calendar and compose features (`useShortcut`), the command palette and the shortcuts settings page.
 */
import { createShortcuts, MOD_KEY, shortcutRows, type Shortcut, type ShortcutRow } from '@frameer/lib/shortcuts';
import { GO_TARGETS } from '@/lib/goTargets';

export type ShortcutScope = 'global' | 'mail' | 'mail.thread' | 'calendar';

export const KEYMAP: readonly Shortcut<ShortcutScope>[] = [
  { id: 'help', scope: 'global', keys: ['?'], label: 'This list' },
  { id: 'palette', scope: 'global', keys: ['k'], mod: true, inFields: true, show: [MOD_KEY + '+K'], label: 'Search and commands' },
  { id: 'compose.new', scope: 'global', keys: ['c'], label: 'Write a mail' },
  ...GO_TARGETS.map((t): Shortcut<ShortcutScope> => ({ id: `go.${t.key}`, scope: 'global', keys: ['g', t.key], label: `Go to ${t.label}` })),
  { id: 'mail.next', scope: 'mail', keys: ['j'], label: 'Mail: next thread' },
  { id: 'mail.prev', scope: 'mail', keys: ['k'], label: 'Mail: previous thread' },
  { id: 'mail.archive', scope: 'mail.thread', keys: ['e'], label: 'Mail: archive the open thread' },
  { id: 'mail.mute', scope: 'mail.thread', keys: ['m'], label: 'Mail: mute or unmute the open thread' },
  { id: 'mail.reply', scope: 'mail.thread', keys: ['r'], label: 'Mail: reply to the sender' },
  { id: 'mail.replyAll', scope: 'mail.thread', keys: ['a'], label: 'Mail: reply to all' },
  { id: 'mail.forward', scope: 'mail.thread', keys: ['f'], label: 'Mail: forward the open thread' },
  { id: 'mail.select', scope: 'mail', keys: ['x'], label: 'Mail: select or unselect the open thread' },
  { id: 'mail.selectRange', scope: 'mail', keys: ['X'], show: ['Shift+X'], label: 'Mail: select every thread from the last one selected to the open one' },
  { id: 'mail.selectAll', scope: 'mail', keys: ['a'], mod: true, show: [MOD_KEY + '+A'], label: 'Mail: select every thread on the page' },
  { id: 'mail.clearSelection', scope: 'mail', keys: ['Escape'], show: ['Esc'], label: 'Mail: clear the selection' },
  { id: 'mail.snooze', scope: 'mail', keys: ['b'], label: 'Mail: snooze the open thread or the selection' },
  { id: 'mail.move', scope: 'mail.thread', keys: ['v'], label: 'Mail: move the open thread to a folder' },
  { id: 'mail.remind', scope: 'mail.thread', keys: ['h'], label: 'Mail: remind me about the open thread if nobody replies' },
  { id: 'mail.undo', scope: 'mail', keys: ['z'], label: 'Mail: undo the last action (archive, move, snooze, mute, block)' },
  { id: 'mail.undoMod', scope: 'mail', keys: ['z'], mod: true, show: [MOD_KEY + '+Z'], label: 'Mail: undo, as Z does' },
  { id: 'mail.search', scope: 'mail', keys: ['/'], label: 'Mail: go to search' },
  { id: 'calendar.today', scope: 'calendar', keys: ['t'], label: 'Calendar: go to today' },
  { id: 'calendar.new', scope: 'calendar', keys: ['n'], label: 'Calendar: new event' },
  { id: 'calendar.copy', scope: 'calendar', keys: ['c'], mod: true, show: [MOD_KEY + '+C'], label: 'Calendar: copy the selected event' },
  { id: 'calendar.paste', scope: 'calendar', keys: ['v'], mod: true, show: [MOD_KEY + '+V'], label: 'Calendar: paste the copied event at the selected slot or day' },
  { id: 'calendar.undo', scope: 'calendar', keys: ['z'], label: 'Calendar: undo the last thing the toast offered to undo (added, pasted, deleted)' },
  { id: 'calendar.undoMod', scope: 'calendar', keys: ['z'], mod: true, show: [MOD_KEY + '+Z'], label: 'Calendar: undo, as Z does' },
  { id: 'calendar.mode', scope: 'calendar', keys: ['v'], label: 'Calendar: cycle Everything, Mine and Work' },
  { id: 'calendar.prev', scope: 'calendar', keys: ['ArrowLeft'], show: ['←'], label: 'Calendar: previous day, week or month' },
  { id: 'calendar.next', scope: 'calendar', keys: ['ArrowRight'], show: ['→'], label: 'Calendar: next day, week or month' },
];

export const shortcuts = createShortcuts(KEYMAP);

/** How a feature handles a key from the keymap: `useShortcut('mail.archive', handler)`. Pass `null` while the key does not apply. Never add a `keydown` listener for a key. */
export const useShortcut = shortcuts.useShortcut;

/** The shortcut list's rows: the keymap, then the two chords a form or the shell handles itself. */
export const SHORTCUT_ROWS: readonly ShortcutRow[] = [
  ...shortcutRows(KEYMAP),
  { keys: [`${MOD_KEY}+\\`], label: 'Show or hide the pane' },
  { keys: [`${MOD_KEY}+Enter`], label: 'Mail: send the mail you are writing' },
];
