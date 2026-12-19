/**
 * @file AllDayChip.tsx
 * @description One all-day item as a chip: an event in its colour (a person's, gray for an event for several or an open one, as every view draws it), with a dot per person for an event for two or more and the car icon of one that needs the car (the clash mark when another needs it then); a birthday or a public holiday is a quiet paper-3 chip that does not open (a holiday's note is its tooltip). An event opens on a press and has its menu on a right click, the Menu key or a long press; one this person may change is dragged to another day (the chip of any of its days carries the whole event) and has an edge on its last day's chip that changes the last day, and Alt and the arrow keys do the same (chipEdit).
 * Used by: the all-day row of the week and day (AllDayRow) and the phone's day list.
 */
import { useId } from 'react';
import { useContextMenu, type ContextMenuItem } from '@frameer/components';
import type { Instance } from '@/api/davTypes';
import type { Person } from '@/api/types';
import { hueVar } from '@/lib/hue';
import { CarMark } from './CarMark';
import type { ChipEdit } from './chipEdit';
import { DayResizeHandle } from './DayResizeHandle';
import { PersonDots } from './PersonDots';

export interface AllDayItem {
  key: string;
  label: string;
  /** Opens the event; birthdays have none. */
  onOpen?: () => void;
  /** The event's right-click menu (eventMenu); without it the browser's own menu shows. */
  menu?: (() => ContextMenuItem[]) | undefined;
  /** The event's colour; a birthday has none and stays paper-3. */
  hue?: Instance['hue'] | undefined;
  /** The people of an event for two or more, as dots. */
  dots?: readonly Person[] | undefined;
  /** Needs the car, and whether another event needs it then. */
  car?: boolean | undefined;
  clash?: boolean | undefined;
  /** A quiet item's note (a public holiday that is not a day off for everyone): its tooltip, and read after the label. */
  note?: string | undefined;
  /** Moving the event to another day, and its last day: for an event this person may change. */
  edit?: ChipEdit | undefined;
  /** The day of the cell the chip is in, for the edge that changes the last day. */
  day?: string | undefined;
}

const QUIET = 'bg-[var(--paper-3)] text-[var(--ink)]';

export function AllDayChip({ item, className = '' }: { item: AllDayItem; className?: string }) {
  const hint = useId();
  const context = useContextMenu(() => item.menu?.() ?? [], { label: `Actions for ${item.label}` });
  const coloured = item.hue !== undefined;
  const style = item.hue ? { background: hueVar(item.hue, 'fill'), color: hueVar(item.hue, 'ink') } : undefined;
  const body = (
    <>
      <span className="min-w-0 truncate" style={{ flexShrink: 1, minWidth: '4ch' }}>
        {item.label}
        {item.note ? <span className="sr-only">, {item.note}</span> : null}
      </span>
      {item.car ? <CarMark size={12} clash={item.clash ?? false} /> : null}
      {item.dots && item.hue ? <PersonDots people={item.dots} size={13} ring={hueVar(item.hue, 'fill')} srText /> : null}
    </>
  );
  const look = `flex min-w-0 items-center gap-1 rounded-lg px-2 py-1 text-left ${coloured ? '' : QUIET} ${className}`;
  if (!item.onOpen) {
    return (
      <div className={look} style={style} title={item.note || undefined}>
        {body}
      </div>
    );
  }
  const edit = item.edit;
  return (
    <div className="group relative">
      <button
        type="button"
        onClick={item.onOpen}
        data-key={item.key}
        {...context.triggerProps}
        {...(edit ? { ...edit.props, 'aria-describedby': hint } : {})}
        onKeyDown={(event) => {
          if (edit?.props.onKeyDown) edit.props.onKeyDown(event);
          if (!event.defaultPrevented) context.triggerProps.onKeyDown?.(event);
        }}
        className={`${look} w-full outline-none hover:opacity-90 focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] ${edit?.dimmed ? 'opacity-40' : ''} ${context.isOpen ? 'ring-2 ring-[var(--coral-line)]' : ''}`}
        style={style}
      >
        {body}
      </button>
      {edit ? (
        <span id={hint} className="sr-only">
          {edit.hint}
        </span>
      ) : null}
      {edit?.resize && item.day ? <DayResizeHandle day={item.day} summary={item.label} onResizing={edit.resize.onResizing} onResized={edit.resize.onResized} /> : null}
      {context.menu}
    </div>
  );
}
