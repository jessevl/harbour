/**
 * @file RailDropMonth.tsx
 * @description The month that unfolds beside the rail when a mail is held over the Calendar button for 400 ms: Frameer's `CalendarGrid`, each day a drop target. Dropping on a day opens the calendar at that day with a new all-day event from the mail; the hint says which day ("Make an event on Wed 11 Nov"). It closes when the drag ends. Mail and the calendar are never on screen together, so this is how a mail reaches a day.
 * Used by: the rail.
 */
import { useState, type DragEvent } from 'react';
import { CalendarGrid } from '@frameer/components';
import { dayLabel } from '@/lib/calendarDates';
import type { DragPayload } from '@/lib/dnd/payload';
import { useDragStore } from '@/stores/dragStore';

const TARGET = 'rail-month';

/** The day of the grid cell under a drag event, if any. */
function dayOf(event: DragEvent<HTMLElement>): string | null {
  return event.target instanceof Element ? (event.target.closest<HTMLElement>('[data-day]')?.dataset.day ?? null) : null;
}

interface Props {
  /** The Calendar button's box: the month sits at its right. */
  anchor: { top: number; right: number };
  today: string;
  onDrop: (day: string, payload: DragPayload) => void;
}

export function RailDropMonth({ anchor, today, onDrop }: Props) {
  const [over, setOver] = useState<string | null>(null);
  const store = useDragStore.getState;

  const onDragOver = (event: DragEvent<HTMLElement>) => {
    if (!store().payload) return;
    event.preventDefault();
    event.stopPropagation();
    event.dataTransfer.dropEffect = 'move';
    const day = dayOf(event);
    setOver(day);
    store().setTarget(day ? { id: TARGET, hint: `Make an event on ${dayLabel(day)}`, refused: false } : null);
  };

  return (
    <div
      data-testid="rail-month"
      role="group"
      aria-label="Drop the mail on a day"
      style={{ top: anchor.top, left: anchor.right + 10 }}
      className="fixed z-[310] rounded-[var(--radius-list)] border border-[var(--line-2)] bg-[var(--paper)] p-3 shadow-[var(--shadow-pill)]"
      onDragEnter={onDragOver}
      onDragOver={onDragOver}
      onDragLeave={(event) => {
        if (!event.currentTarget.contains(event.relatedTarget as Node | null)) {
          setOver(null);
          if (store().target?.id === TARGET) store().setTarget(null);
        }
      }}
      onDrop={(event) => {
        event.preventDefault();
        event.stopPropagation();
        const day = dayOf(event);
        const payload = store().payload;
        store().end();
        if (day && payload) onDrop(day, payload);
      }}
    >
      <CalendarGrid value={null} onChange={() => undefined} today={today} range={over ? { from: over, to: over } : undefined} />
    </div>
  );
}
