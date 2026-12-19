/**
 * @file pickers.ts
 * @description Test helpers that drive Frameer's date and time fields the way a person does: open the day field, go to the year and month, press the day; type a time and leave the field. The pickers have no native input to `fireEvent.change`.
 * Used by: the Vitest specs of Care, settings and people.
 */
import { fireEvent, screen, within } from '@testing-library/react';
import { formatDayLong } from '@frameer/components/ui/date';

/** Picks `iso` in the day field named `label` (its button's name starts with the label). */
export function pickDay(label: string, iso: string): void {
  fireEvent.click(screen.getByRole('button', { name: new RegExp(`^${label}`) }));
  const dialog = screen.getByRole('dialog', { name: label });
  const cell = () => within(dialog).queryByRole('button', { name: formatDayLong(iso) });
  if (!cell()) {
    const title = within(dialog).getAllByRole('button').find((b) => b.hasAttribute('aria-expanded'));
    if (title) fireEvent.click(title);
    const year = within(dialog).queryByRole('button', { name: iso.slice(0, 4) });
    if (year) fireEvent.click(year);
  }
  for (let i = 0; i < 36 && !cell(); i += 1) {
    fireEvent.click(within(dialog).getByRole('button', { name: i < 12 ? 'Previous month' : 'Next month' }));
  }
  const target = cell();
  if (!target) throw new Error(`The day ${iso} is not in the picker of ${label}`);
  fireEvent.click(target);
}

/** Types `time` into the time field named `label` and leaves it, which commits it. */
export function typeTime(label: string, time: string): void {
  const input = screen.getByLabelText(label);
  fireEvent.change(input, { target: { value: time } });
  fireEvent.blur(input);
}
