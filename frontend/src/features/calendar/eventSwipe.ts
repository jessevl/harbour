/**
 * @file eventSwipe.ts
 * @description The swipes of a row in the phone's day list, taken from the event's own menu (eventMenu) so a swipe can never do what the menu does not offer: left deletes (a repeating event takes "This event"), with Undo in the toast (an event with guests still asks whether to tell them), right on a drop-off or pick-up takes it ("Take it") or, when it is already yours, gives it to someone (opens the menu). A read-only event, context and a kid's handoff have a menu without those items and so no swipe.
 * Used by: PhoneCalendar.
 */
import type { ContextMenuItem } from '@frameer/components';
import type { SwipeAction } from '@/ui/SwipeRow';

export interface EventSwipes {
  start?: SwipeAction;
  end?: SwipeAction;
}

export function eventSwipes(items: readonly ContextMenuItem[], openMenu: () => void): EventSwipes {
  const swipes: EventSwipes = {};
  const remove = items.find((i) => i.id === 'delete');
  const removeNow = remove?.children?.find((c) => c.id === 'delete-occurrence') ?? remove;
  if (removeNow) swipes.end = { label: 'Delete', icon: 'trash', onAct: removeNow.onClick };
  const take = items.find((i) => i.id === 'me');
  if (take) swipes.start = { label: 'Take it', icon: 'handoff', onAct: take.onClick };
  else if (items.some((i) => i.id === 'who')) swipes.start = { label: 'Give', icon: 'handoff', onAct: openMenu };
  return swipes;
}
