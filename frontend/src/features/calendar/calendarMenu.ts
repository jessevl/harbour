/**
 * @file calendarMenu.ts
 * @description The right-click menu of a calendar row in the calendar's pane (a person's calendar), as a pure function from the person and what is true of them to the items, each with a line icon: Show only this, Hide or Show, a Colour row of the ten hues and the calendar's Default reminder (a submenu to choose how long before an event with a time and an all-day event it rings, or none, saved on the calendar and given to new events; for a calendar the person may change) and the person's settings. The colour row is a swatch choice and saves through the same call as Settings › Profile (patchPerson), which the server allows for yourself and for admins, so it is left out for anyone else. Coral is not offered: it marks actions, never a calendar.
 * Used by: CalendarPane (through useContextMenu).
 */
import type { ContextMenuItem } from '@frameer/components';
import { HUES, type Hue, type Person } from '@/api';
import { DAY_CHOICES, TIMED_CHOICES } from '@/lib/reminderEdit';
import { choiceItem } from '@/ui/menuChoices';

/** The calendar's default reminder and what picking one does: for events with a time and for all-day events, a duration such as -PT15M or empty for none. */
export interface DefaultReminders {
  timed: string;
  day: string;
  set: (kind: 'timed' | 'day', trigger: string) => void;
}

export interface CalendarMenuActions {
  showOnly: () => void;
  toggleShown: () => void;
  setHue: (hue: Hue) => void;
  settings: () => void;
}

/** The Default reminder submenu: None and the choices for events with a time, then for all-day events, the current one checked. */
function reminderItem(reminders: DefaultReminders): ContextMenuItem {
  const group = (kind: 'timed' | 'day', heading: string, choices: readonly { value: string; label: string }[], current: string): ContextMenuItem[] =>
    [{ value: '', label: 'None' }, ...choices].map((choice, i) => ({
      id: `reminder-${kind}-${choice.value || 'none'}`,
      label: choice.label,
      checked: choice.value === current,
      ...(i === 0 ? { heading } : {}),
      onClick: () => reminders.set(kind, choice.value),
    }));
  return {
    id: 'reminder',
    label: 'Default reminder',
    line: 'bell',
    divider: true,
    onClick: () => undefined,
    children: [...group('timed', 'Events with a time', TIMED_CHOICES, reminders.timed), ...group('day', 'All-day events', DAY_CHOICES, reminders.day)],
  };
}

/** The menu of the Everyone row: the family calendar's Default reminder, for adults. */
export function familyMenu(reminders: DefaultReminders): ContextMenuItem[] {
  return [{ ...reminderItem(reminders), divider: false }];
}

/** Show only this · Hide (or Show) · Colour (when it may be changed) · Default reminder (for your own calendar) · Settings. */
export function calendarMenu(person: Pick<Person, 'hue'>, shown: boolean, canRecolour: boolean, actions: CalendarMenuActions, reminders?: DefaultReminders): ContextMenuItem[] {
  const items: ContextMenuItem[] = [
    { id: 'only', label: 'Show only this', line: 'focus', onClick: actions.showOnly },
    { id: 'toggle', label: shown ? 'Hide' : 'Show', line: 'hide', onClick: actions.toggleShown },
  ];
  if (canRecolour) {
    items.push(
      choiceItem(
        'colour',
        'Colour',
        'palette',
        {
          kind: 'swatch',
          multiple: false,
          options: HUES.map((hue) => ({ id: hue, label: hue.charAt(0).toUpperCase() + hue.slice(1), hue, on: hue === person.hue })),
          onToggle: (id) => {
            const hue = HUES.find((h) => h === id);
            if (hue && hue !== person.hue) actions.setHue(hue);
          },
        },
        true,
      ),
    );
  }
  if (reminders) items.push(reminderItem(reminders));
  items.push({ id: 'settings', label: 'Settings', line: 'settings', onClick: actions.settings, divider: true });
  return items;
}
