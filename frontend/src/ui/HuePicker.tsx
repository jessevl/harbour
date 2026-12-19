/**
 * @file HuePicker.tsx
 * @description Choose a person's colour from the ten hues, as a radio group of round swatches with the hue's name on each. Coral is not offered: it marks actions, never people (AGENTS.md).
 * Used by: the Account settings page.
 */
import { HUES, type Hue } from '@/api';
import { hueVar } from '@/lib/hue';

export function HuePicker({ value, onChange, label }: { value: Hue; onChange: (hue: Hue) => void; label: string }) {
  return (
    <div role="radiogroup" aria-label={label} className="flex flex-wrap gap-2">
      {HUES.map((hue) => {
        const on = hue === value;
        return (
          <button
            key={hue}
            type="button"
            role="radio"
            aria-checked={on}
            aria-label={hue}
            title={hue}
            onClick={() => onChange(hue)}
            className="h-8 w-8 rounded-full focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] focus-visible:outline-none"
            style={{ background: hueVar(hue, 'fill'), boxShadow: on ? `0 0 0 2px var(--paper), 0 0 0 4px ${hueVar(hue, 'stroke')}` : `inset 0 0 0 1.5px ${hueVar(hue, 'stroke')}` }}
          />
        );
      })}
    </div>
  );
}
