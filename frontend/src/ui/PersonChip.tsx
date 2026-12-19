/**
 * @file PersonChip.tsx
 * @description A person as a small chip: their avatar (initial on their hue, never coral) and name, with an optional note after it ("· free"). A pressed state shows selection with the coral ring, for the For rows, which wrap onto a second line when the household is large. Decorative unless it is a button.
 * Used by: the calendar's blocks and lanes, the event panel, the drag popover and the typed-entry chips.
 */
import type { Person } from '@/api/types';
import { PersonAvatar } from './PersonAvatar';

interface Props {
  person: Person;
  /** Avatar size in pixels. */
  size?: number;
  /** Shown after the name, quieter ("free"). */
  note?: string;
  /** Leave the name out: the avatar alone, labelled for assistive technology. */
  avatarOnly?: boolean;
  className?: string;
}

export function PersonChip({ person, size = 16, note, avatarOnly = false, className = '' }: Props) {
  if (avatarOnly) return <PersonAvatar initial={person.initial} hue={person.hue} size={size} label={person.name} />;
  return (
    <span className={`inline-flex min-w-0 items-center gap-[5px] ${className}`}>
      <PersonAvatar initial={person.initial} hue={person.hue} size={size} />
      <span className="truncate">{person.name}</span>
      {note ? <span className="flex-shrink-0 text-[12px] text-[var(--ink-2)]">· {note}</span> : null}
    </span>
  );
}

/** A row of people to pick from: each avatar is a toggle with the coral ring when on (the drag popover's "For"). */
export function PersonToggles({ people, selected, onToggle, label = 'For' }: { people: readonly Person[]; selected: readonly string[]; onToggle: (id: string) => void; label?: string }) {
  return (
    <div role="group" aria-label={label} className="inline-flex min-w-0 flex-wrap gap-1">
      {people.map((person) => {
        const on = selected.includes(person.id);
        return (
          <button
            key={person.id}
            type="button"
            aria-pressed={on}
            aria-label={person.name}
            onClick={() => onToggle(person.id)}
            // On a phone the hit area is 44 px (the avatar stays small inside it).
            className="inline-flex items-center justify-center rounded-full outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] max-md:h-11 max-md:w-11"
          >
            <span className={`rounded-full ${on ? 'shadow-[0_0_0_2px_var(--paper),0_0_0_4px_var(--coral)]' : 'opacity-60 hover:opacity-100'}`}>
              <PersonAvatar initial={person.initial} hue={person.hue} size={26} />
            </span>
          </button>
        );
      })}
    </div>
  );
}
