/**
 * @file parts.tsx
 * @description The small pieces the contacts screens share: the kicker over a group, the bordered list with hairlines between its rows, a card's avatar (a household person's own hue; anyone else gets one of the ten hues from their id, never coral), a stack of overlapping avatars for a home, and the tag. Colours are Frameer's hue tokens.
 * Used by: the contacts list, the home and person cards, the duplicates page and the New contact page.
 */
import type { ReactNode } from 'react';
import type { Hue, Person } from '@/api/types';
import type { Card } from '@/api/davTypes';
import { hueVar } from '@/lib/hue';
import { hueOfCard, initialOf } from './cardHue';
import { PersonAvatar } from '@/ui/PersonAvatar';

export function CardAvatar({ card, people, size = 28 }: { card: Card; people: readonly Person[]; size?: number }) {
  return <PersonAvatar initial={initialOf(card)} hue={hueOfCard(card, people)} size={size} />;
}

/** The avatars of a home's members, overlapping. */
export function AvatarStack({ cards, people, size = 26 }: { cards: readonly Card[]; people: readonly Person[]; size?: number }) {
  return (
    <span className="inline-flex flex-shrink-0 items-center" aria-hidden="true">
      {cards.slice(0, 3).map((card, index) => (
        <span key={card.id} className="rounded-full shadow-[0_0_0_2px_var(--paper)]" style={{ marginLeft: index === 0 ? 0 : -size / 3.5 }}>
          <CardAvatar card={card} people={people} size={size} />
        </span>
      ))}
    </span>
  );
}

export function Kicker({ children, className = '' }: { children: ReactNode; className?: string }) {
  return <h3 className={`text-[11px] font-semibold uppercase tracking-[0.08em] text-[var(--ink-2)] ${className}`}>{children}</h3>;
}

/** A bordered list: rows with hairlines between them, on the stage's card surface. */
export function BorderedList({ children, label }: { children: ReactNode; label?: string }) {
  return (
    <ul aria-label={label} className="overflow-clip rounded-[var(--radius-list)] border border-[var(--line)] bg-[var(--paper)] [&>li+li]:border-t [&>li+li]:border-[var(--line)]">
      {children}
    </ul>
  );
}

export function Tag({ children, hue, className = '' }: { children: ReactNode; hue?: Hue; className?: string }) {
  const style = hue ? { background: hueVar(hue, 'fill'), color: hueVar(hue, 'ink') } : undefined;
  return (
    <span style={style} className={`inline-flex h-6 items-center gap-1.5 rounded-full px-2.5 text-xs font-medium ${hue ? '' : 'bg-[var(--paper-3)] text-[var(--ink)]'} ${className}`}>
      {children}
    </span>
  );
}
