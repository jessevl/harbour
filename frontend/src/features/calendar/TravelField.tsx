/**
 * @file TravelField.tsx
 * @description The Travel time choice of the event panels: None, 15, 30, 45 minutes, 1 h, 1 h 30, and the words "Leave 08:10" under it when there is travel. Travel is drawn as a hatched lead-in before the event and counted as busy. A value that is not one of the choices (set by a phone) is listed too, so it is never lost.
 * Used by: the event panel and the new-event panel.
 */
import { Select } from '@frameer/components';
import { leaveWords, TRAVEL_CHOICES, travelLabel } from '@/lib/travel';

interface Props {
  value: number;
  /** The start's clock "HH:MM"; empty when there is none, so no leave time is said. */
  start: string;
  onChange: (minutes: number) => void;
  disabled?: boolean;
}

export function TravelField({ value, start, onChange, disabled = false }: Props) {
  const choices: number[] = TRAVEL_CHOICES.includes(value as (typeof TRAVEL_CHOICES)[number]) ? [...TRAVEL_CHOICES] : [...TRAVEL_CHOICES, value].sort((a, b) => a - b);
  const leave = leaveWords(start, value);
  return (
    <div className="flex min-w-0 flex-col gap-1" data-testid="travel-row">
      <div className="w-40">
        <Select value={value} disabled={disabled} onChange={(next) => onChange(Number(next))} options={choices.map((minutes) => ({ value: String(minutes), label: travelLabel(minutes) }))} aria-label="Travel time" fullWidth />
      </div>
      {leave ? <span data-testid="leave-words" className="text-[12.5px] text-[var(--ink-2)]">{leave}</span> : null}
    </div>
  );
}
