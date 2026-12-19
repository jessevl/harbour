/**
 * @file PersonDots.tsx
 * @description The people of an event for two or more, as small round avatars (initial on the person's hue), one per person and never capped, each overlapping the one before it with a ring in the colour of the surface behind them so the overlap reads. In a flex row the title gives way first (down to a few letters), and only then do the dots overlap more tightly, never dropping into "+N". Decorative: the block or chip around them names the people (`srText` adds that for a chip whose own text does not).
 * Used by: the calendar's blocks, Lanes chips, month chips and the phone's event list.
 */
import type { Person } from '@/api/types';
import { forWords } from '@/lib/eventPeople';
import { PersonAvatar } from './PersonAvatar';

interface Props {
  people: readonly Person[];
  /** Diameter of one dot in pixels. */
  size?: number;
  /** The colour of the surface behind the dots, used as the ring that separates one dot from the next. */
  ring?: string;
  /** Add visually hidden words ("for Tim and Jelle") to the surrounding button's name. */
  srText?: boolean;
  className?: string;
}

const MIN_VISIBLE = 3;

export function PersonDots({ people, size = 16, ring = 'var(--paper)', srText = false, className = '' }: Props) {
  if (people.length < 2) return null;
  const step = Math.round(size * 0.75);
  return (
    <>
      <span aria-hidden="true" data-testid="person-dots" className={`inline-flex items-center ${className}`} style={{ flexShrink: 0.05 }}>
        {people.map((person, index) => {
          const last = index === people.length - 1;
          return (
            // Every dot but the last may shrink to a sliver, so a crowded row overlaps tighter; the last stays whole.
            <span key={person.id} data-dot={person.id} className="relative flex flex-shrink-0" style={{ flex: last ? `0 0 ${size}px` : `0 1 ${step}px`, minWidth: last ? size : MIN_VISIBLE, height: size }}>
              <span className="flex flex-shrink-0 rounded-full" style={{ boxShadow: `0 0 0 1.5px ${ring}` }}>
                <PersonAvatar initial={person.initial} hue={person.hue} size={size} />
              </span>
            </span>
          );
        })}
      </span>
      {srText ? <span className="sr-only">{forWords(people.map((person) => person.name))}</span> : null}
    </>
  );
}
