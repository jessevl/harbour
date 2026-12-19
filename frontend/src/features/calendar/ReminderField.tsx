/**
 * @file ReminderField.tsx
 * @description The value of the Reminders row of the event panels: each reminder is a choice (at the time, 5 minutes to a week before; for an all-day event a time of day on the day or the days before) with a Remove button, and "Add a reminder" brings one more. A reminder another app set that the choices do not hold is shown in words in the choice; one that is an absolute time or counted from the end is shown in words and kept, never rewritten. With `inherit` the event has none of its own yet and the row says what the calendar will give it.
 * Used by: the event panel and the new event panel.
 */
import { ChromeIcon, Select } from '@frameer/components';
import type { Reminder } from '@/api/davTypes';
import { choicesFor, isEditable, triggerWords, withReminder, withTrigger, withoutReminder } from '@/lib/reminderEdit';

interface Props {
  value: readonly Reminder[];
  onChange: (reminders: Reminder[]) => void;
  allDay: boolean;
  /** The calendar's default for this kind of event: offered first when a reminder is added. */
  preferred?: string;
  /** Says what the calendar will add while the person has made no choice (new events). */
  inherit?: string;
}

const LINK = 'inline-flex h-8 items-center gap-1.5 self-start rounded-full px-2 text-[13px] text-[var(--ink-2)] outline-none hover:bg-[var(--hover)] hover:text-[var(--ink)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] max-md:h-11';

export function ReminderField({ value, onChange, allDay, preferred, inherit }: Props) {
  const choices = choicesFor(allDay);
  return (
    <div data-testid="reminder-field" className="flex min-w-0 flex-col gap-1.5">
      {inherit !== undefined ? <span data-testid="reminder-default">Calendar default: {inherit}</span> : null}
      {value.map((reminder, index) => (
        <div key={`${reminder.id}-${index}`} className="flex min-w-0 items-center gap-1.5">
          {isEditable(reminder) ? (
            <Select
              aria-label={`Reminder ${index + 1}`}
              value={reminder.trigger}
              onChange={(trigger) => onChange(withTrigger(value, index, trigger))}
              options={choices.some((c) => c.value === reminder.trigger) ? [...choices] : [{ value: reminder.trigger, label: triggerWords(reminder.trigger, reminder.related, allDay) }, ...choices]}
            />
          ) : (
            <span title="Set by another calendar app; Harbour keeps it as it is">{triggerWords(reminder.trigger, reminder.related, allDay)}</span>
          )}
          <button type="button" aria-label={`Remove reminder ${index + 1}`} onClick={() => onChange(withoutReminder(value, index))} className="inline-flex h-8 w-8 items-center justify-center rounded-full text-[var(--ink-2)] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] max-md:h-11 max-md:w-11">
            <ChromeIcon name="close" size={14} />
          </button>
        </div>
      ))}
      <button type="button" onClick={() => onChange(withReminder(value, allDay, preferred))} className={LINK}>
        <ChromeIcon name="plus" size={14} />
        Add a reminder
      </button>
    </div>
  );
}
