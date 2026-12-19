/**
 * @file eventMenu.ts
 * @description The right-click menus of an event and of a drop-off or pick-up, as pure lists; every item has a line icon. A writable event: Open, For (one row of avatars, several on together, the menu stays open: the adults and the kids, and anyone else it is already for, as the panels list them), Needs the car (on a repeating event both sit under the quiet heading "This event only", since the menu changes that occurrence; the panel asks the scope), Copy (kept for Paste), Duplicate, Write to the guests (when it has any) and Delete (a repeating event asks which). A handoff of the care plan: Open, Who does it (one row of avatars: the adults and "Ask {helper}", one choice), I'll do it, the care day, the usual week and Delete this day. An event a person may not change, or that is context, offers Open only; items that may not be used are left out, never disabled (a kid's menu is short).
 * Used by: useEventMenus (the calendar page), which gives it to the time grid, the lanes and the phone's day list.
 */
import type { ContextMenuItem } from '@frameer/components';
import type { Instance } from '@/api/davTypes';
import type { Person } from '@/api/types';
import { forChoices } from '@/lib/eventPeople';
import { handoffPeople } from '@/lib/handoffEvent';
import { choiceItem, personOption } from '@/ui/menuChoices';

export type DeleteScope = 'occurrence' | 'following' | 'series';

export interface EventMenuActions {
  open: () => void;
  setFor: (ids: string[]) => void;
  setCar: (on: boolean) => void;
  writeGuests: () => void;
  /** Copies the event (same time, no guests); the copy opens selected. */
  duplicate: () => void;
  /** Keeps the event to paste (Ctrl/Cmd+V) at another slot or day. */
  copy: () => void;
  remove: (scope: DeleteScope) => void;
  /** A person does the handoff (an adult), or is asked to (a helper). */
  assign: (person: Person) => void;
  openCareDay: () => void;
  changeUsualWeek: () => void;
}

export interface EventMenuContext {
  people: readonly Person[];
  me: string;
  /** The event's guests are written to by mail; zero hides the item. */
  guests: number;
  repeating: boolean;
  /** The caller is an adult: only adults change the care plan. */
  adult: boolean;
  actions: EventMenuActions;
}

/** The heading over For and Needs the car on a repeating event: the menu's changes go to that occurrence. */
export const THIS_EVENT_ONLY = 'This event only';

const OPEN = (actions: EventMenuActions): ContextMenuItem => ({ id: 'open', label: 'Open', line: 'open', onClick: actions.open });

/** Whether the menu is the handoff's: an event the care plan wrote, a drop-off or pick-up. */
export function isHandoff(instance: Instance): boolean {
  return instance.handoff !== undefined && instance.plan != null;
}

function handoffMenu(instance: Instance, { people, me, adult, actions }: EventMenuContext): ContextMenuItem[] {
  const doers = handoffPeople(people);
  const mine = doers.find((p) => p.id === me);
  const items: ContextMenuItem[] = [
    OPEN(actions),
    choiceItem(
      'who',
      'Who does it',
      'handoff',
      {
        kind: 'avatar',
        multiple: false,
        options: doers.map((person) => personOption(person, instance.for.length === 1 && instance.for[0] === person.id, person.role === 'contact' ? `Ask ${person.name}` : person.name)),
        onToggle: (id) => {
          const person = doers.find((p) => p.id === id);
          if (person) actions.assign(person);
        },
      },
      true,
    ),
  ];
  if (mine && !(instance.for.length === 1 && instance.for[0] === me)) items.push({ id: 'me', label: 'I’ll do it', line: 'checkin', onClick: () => actions.assign(mine) });
  items.push({ id: 'care-day', label: 'Open the care day', line: 'calendar', divider: true, onClick: actions.openCareDay });
  if (adult) items.push({ id: 'usual-week', label: 'Change the usual week', line: 'hours', onClick: actions.changeUsualWeek });
  items.push({ id: 'delete', label: 'Delete this day', line: 'trash', variant: 'danger', divider: true, onClick: () => actions.remove('occurrence') });
  return items;
}

export function eventMenu(instance: Instance, context: EventMenuContext): ContextMenuItem[] {
  const { people, guests, repeating, actions } = context;
  if (instance.readOnly) return [OPEN(actions)];
  if (isHandoff(instance)) return handoffMenu(instance, context);
  const forItem: ContextMenuItem = {
    ...choiceItem(
      'for',
      'For',
      'people',
      {
        kind: 'avatar',
        multiple: true,
        options: forChoices(people, instance.for).map((person) => personOption(person, instance.for.includes(person.id))),
        onToggle: (id) => actions.setFor(instance.for.includes(id) ? instance.for.filter((f) => f !== id) : [...instance.for, id]),
      },
      true,
    ),
    // The menu changes one occurrence of a repeating event; it says so rather than ask (the panel asks).
    ...(repeating ? { heading: THIS_EVENT_ONLY } : {}),
  };
  const items: ContextMenuItem[] = [
    OPEN(actions),
    forItem,
    { id: 'car', label: 'Needs the car', line: 'car', checked: instance.car, checkbox: true, keepOpen: true, onClick: () => actions.setCar(!instance.car) },
  ];
  // An event the care plan wrote is changed through the care plan, not copied.
  if (instance.plan == null) items.push({ id: 'copy', label: 'Copy', line: 'copyto', divider: true, onClick: actions.copy }, { id: 'duplicate', label: 'Duplicate', line: 'copy', onClick: actions.duplicate });
  if (guests > 0) items.push({ id: 'guests', label: 'Write to the guests', line: 'write', divider: instance.plan != null, onClick: actions.writeGuests });
  items.push(
    repeating
      ? {
          id: 'delete',
          label: 'Delete',
          line: 'trash',
          variant: 'danger',
          divider: true,
          onClick: () => undefined,
          children: [
            { id: 'delete-occurrence', label: 'This event', line: 'trash', onClick: () => actions.remove('occurrence') },
            { id: 'delete-following', label: 'This and following events', line: 'trash', onClick: () => actions.remove('following') },
            { id: 'delete-series', label: 'All events', line: 'trash', onClick: () => actions.remove('series') },
          ],
        }
      : { id: 'delete', label: 'Delete', line: 'trash', variant: 'danger', divider: true, onClick: () => actions.remove('series') },
  );
  return items;
}
