/**
 * @file AllDayRow.tsx
 * @description The all-day row of a week: a label cell ("All day") and one cell per day holding that day's context bands first (all-day context such as closed days, and the helpers who are away), then its all-day events in their colour, with the dots and the car mark (AllDayChip), and birthdays as quiet paper-3 chips. The columns follow the grid the time grid uses, so the cells line up with the days below. The row is also the quick add: a press on the empty part of a cell and a release makes one day, a drag across cells makes those days, shown as a dashed coral ghost with the days in words ("Wed 11 – Fri 13 Nov"); the page opens the popover at the ghost. Only a mouse or pen starts it (a finger scrolls), and the keyboard way stays New event. The chips of events this person may change take a drop on a cell (they move to that day) and, on the last day, have an edge that changes it (a dashed outline shows the days while it is dragged).
 * Used by: the week and day views.
 */
import { useEffect, useRef, useState, type PointerEvent as ReactPointerEvent } from 'react';
import { spanBetween, spanLabel, type DaySpan } from '@/lib/daySpan';
import { AllDayChip, type AllDayItem } from './AllDayChip';
import type { DayDrop } from './chipEdit';
import { ContextBand, type BandItem } from './ContextBand';

interface Props {
  days: readonly string[];
  items: ReadonlyMap<string, readonly AllDayItem[]>;
  /** Context bands per day, above the events. */
  bands?: ReadonlyMap<string, readonly BandItem[]> | undefined;
  /** CSS grid columns shared with the day headers and the hours. */
  columns: string;
  /** The label sits in from the edge (the phone's grid runs edge to edge). */
  inset?: boolean;
  /** The days being added, once chosen: drawn as the ghost until the page drops them. */
  ghost?: DaySpan | null | undefined;
  /** The quick add chose its days (or, with null, a new press clears the last ones). Without it the cells do nothing. */
  onPick?: ((span: DaySpan | null) => void) | undefined;
  /** The cells take an all-day chip dropped on them (moving the event to that day). */
  drop?: DayDrop | undefined;
  /** The days an all-day event's last day is being dragged to, drawn as a dashed outline. */
  resizeGhost?: DaySpan | null | undefined;
}

export function AllDayRow({ days, items, bands, columns, inset = false, ghost, onPick, drop, resizeGhost }: Props) {
  const [drag, setDrag] = useState<{ from: string; to: string } | null>(null);
  // The window listeners read the drag from here, so they do not depend on each move.
  const current = useRef<{ from: string; to: string } | null>(null);
  const change = (next: { from: string; to: string } | null) => {
    current.current = next;
    setDrag(next);
  };
  const dragging = drag !== null;

  // The release can come anywhere on the page, so it is heard on the window while the drag lasts.
  useEffect(() => {
    if (!dragging) return;
    const end = (event: Event) => {
      const done = current.current;
      current.current = null;
      setDrag(null);
      if (done && event.type === 'pointerup') onPick?.(spanBetween(done.from, done.to));
    };
    window.addEventListener('pointerup', end);
    window.addEventListener('pointercancel', end);
    return () => {
      window.removeEventListener('pointerup', end);
      window.removeEventListener('pointercancel', end);
    };
  }, [dragging, onPick]);

  const down = (event: ReactPointerEvent<HTMLDivElement>, day: string) => {
    // Only the empty part of a cell starts it, and only with a mouse or pen: a finger scrolls.
    if (!onPick || event.button !== 0 || event.target !== event.currentTarget || event.pointerType === 'touch') return;
    onPick(null);
    change({ from: day, to: day });
  };
  const move = (event: ReactPointerEvent<HTMLDivElement>) => {
    if (!drag || !(event.target instanceof Element)) return;
    const over = event.target.closest<HTMLElement>('[data-allday-day]')?.dataset.alldayDay;
    if (over && over !== drag.to) change({ ...drag, to: over });
  };

  const shown = drag ? spanBetween(drag.from, drag.to) : (ghost ?? null);
  const first = shown ? days.indexOf(shown.day) : -1;
  const last = shown ? days.indexOf(shown.endDay) : -1;
  const sizing = resizeGhost ? { first: days.indexOf(resizeGhost.day), last: days.indexOf(resizeGhost.endDay) } : null;

  return (
    <div role="group" aria-label="All day" data-days-row="" className="grid border-t border-[var(--line)]" style={{ gridTemplateColumns: columns }} onPointerMove={move}>
      <span className={`pt-[9px] text-[11.5px] text-[var(--ink-2)] ${inset ? 'pl-1.5 leading-tight' : ''}`} style={{ gridColumn: 1, gridRow: 1 }}>
        All day
      </span>
      {days.map((day, i) => (
        <div
          key={day}
          data-allday-day={day}
          onPointerDown={(event) => down(event, day)}
          {...drop?.cellProps(day)}
          className={`min-h-9 min-w-0 select-none border-l border-[var(--line)] px-1 py-[5px] ${onPick ? 'cursor-crosshair' : ''} ${drop?.over === day ? 'bg-[var(--coral-soft)] shadow-[inset_0_0_0_2px_var(--coral)]' : ''}`}
          style={{ gridColumn: i + 2, gridRow: 1 }}
        >
          {(bands?.get(day) ?? []).map((band) => (
            <ContextBand key={band.key} band={band} className="mb-0.5" />
          ))}
          {(items.get(day) ?? []).map((item) => (
            <AllDayChip key={item.key} item={{ ...item, day }} className="mb-0.5 text-xs" />
          ))}
        </div>
      ))}
      {resizeGhost && sizing && sizing.first >= 0 && sizing.last >= 0 ? (
        <div
          data-testid="resize-ghost"
          aria-hidden="true"
          className="pointer-events-none z-10 m-1 flex items-end justify-end rounded-[10px] border-2 border-dashed border-[var(--coral)] bg-[var(--coral-soft)] px-2 py-0.5"
          style={{ gridColumn: `${sizing.first + 2} / ${sizing.last + 3}`, gridRow: 1 }}
        >
          <span className="truncate text-xs font-semibold tabular-nums text-[var(--coral-ink)]">until {spanLabel({ day: resizeGhost.endDay, endDay: resizeGhost.endDay })}</span>
        </div>
      ) : null}
      {shown && first >= 0 && last >= 0 ? (
        <div
          data-testid="drag-ghost"
          aria-hidden="true"
          className="pointer-events-none z-10 m-1 flex items-start rounded-[10px] border-2 border-dashed border-[var(--coral)] bg-[var(--coral-soft)] px-2 py-1"
          style={{ gridColumn: `${first + 2} / ${last + 3}`, gridRow: 1 }}
        >
          <span className="truncate text-xs font-semibold tabular-nums text-[var(--coral-ink)]">{spanLabel(shown)}</span>
        </div>
      ) : null}
    </div>
  );
}
