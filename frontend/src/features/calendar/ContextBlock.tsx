/**
 * @file ContextBlock.tsx
 * @description A context item in the day and week grid: another person's work meeting, time seen only as busy, a block of the care plan. It is a quiet gray block with a dashed edge, its title and times, and nothing to press: it cannot be opened, dragged or resized, and a drag on it makes a new slot in the column below, because it is there to plan around.
 * Used by: the time grid.
 */
import { clock, timeSpan } from '@/lib/calendarDates';
import type { Placed } from './layout';

export function ContextBlock({ placed }: { placed: Placed }) {
  const { instance, top, height, column, columns } = placed;
  return (
    <div
      role="group"
      aria-label={`${instance.summary}, ${timeSpan(instance.start, instance.end)}`}
      data-testid="context-block"
      data-key={instance.key}
      data-kind="context"
      className="pointer-events-none absolute flex flex-col overflow-hidden rounded-[10px] border border-dashed border-[var(--line-2)] bg-[var(--paper-3)] px-2 py-[4px] text-[var(--ink)]"
      style={{ top: top + 1, height: height - 3, left: `calc(${(column / columns) * 100}% + 4px)`, width: `calc(${100 / columns}% - ${column === columns - 1 ? 8 : 4}px)` }}
    >
      <span className="truncate text-[11.5px] font-medium leading-4">{instance.summary}</span>
      {height >= 36 ? <span className="truncate text-[11px] leading-4 tabular-nums">{columns > 1 ? clock(instance.start) : timeSpan(instance.start, instance.end)}</span> : null}
    </div>
  );
}
