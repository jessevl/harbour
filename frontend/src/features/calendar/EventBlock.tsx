/**
 * @file EventBlock.tsx
 * @description One timed event as a block in the day columns: the hue as fill and ink (a person's, or gray for an event for several), the title wrapping over as many lines as the height leaves (with an ellipsis on the last), the times and the place as far as they fit, and a bottom row with a dot per person for an event for two or more on the left and the car icon of an event that needs the car on the right (the clash mark when another event needs the car then). An event with a video call has a small Join icon after its title, which opens the call in a new tab (ui/VideoJoin). An open event (it still needs a person) is gray with a "Who?" line. Where an event came from is said in its panel, not on the block. A block too short for the bottom row keeps the dots and the car at the end of the title line, and one shorter than half an hour is one line. Selected blocks get the coral ring; A block this person may change can be dragged to another time or day and has a bottom edge that changes its end (ResizeHandle), with the new end on the block while it is dragged; a long press lifts it on a touch screen.
 * Used by: the time grid (day and week).
 */
import { useId, type CSSProperties } from 'react';
import { useContextMenu, type ContextMenuItem } from '@frameer/components';
import type { Person } from '@/api/types';
import { addDays, clock, timeSpan } from '@/lib/calendarDates';
import { partOnDay, timeOnDay } from '@/lib/calendarFilter';
import { dotPeople, forWords } from '@/lib/eventPeople';
import { hueVar } from '@/lib/hue';
import { videoLink } from '@/lib/videoLink';
import { CarMark } from '@/ui/CarMark';
import { PersonDots } from '@/ui/PersonDots';
import { JoinIcon } from '@/ui/VideoJoin';
import { blockLines, columnBox, textPx, titleWraps, type Placed } from './layout';
import { keysHint } from './blockKeys';
import { WHO } from './looks';
import { daySpan } from './moveMath';
import { ResizeHandle } from './ResizeHandle';
import type { BlockEdit } from './useBlockEdit';
import { useBlockPress } from './useTouchLift';

interface Props {
  placed: Placed;
  people: readonly Person[];
  selected: boolean;
  onOpen: (key: string) => void;
  /** Moving and resizing, for a block that may be changed. */
  edit?: BlockEdit | undefined;
  /** An open event still needs a person: gray, with "Who?". */
  open?: boolean;
  /** It needs the car while another event does. */
  clash?: boolean;
  /** The day of the column the block is in: an event over several days says "from 18:00", "All day" or "until 16:00" there. */
  day?: string | undefined;
  /** The width of the day's column in px, to tell whether the title will wrap. */
  columnPx?: number | undefined;
  /** The stretch the care handoff bars over the block leave its words (HandoffMarker's freeStretch): they start `under` px down and fill `room` px. */
  free?: { under: number; room: number } | undefined;
  /** The right-click menu's items (useEventMenus); without them the browser's own menu shows. */
  menu?: (() => ContextMenuItem[]) | undefined;
}

// The lines under the title are text only and let clicks through to the title button's stretched area: an `opacity`
// below 1 paints a line like a positioned element, above that area, so without this a click on the times did nothing.
const LINE = 'pointer-events-none flex min-w-0 items-center gap-[5px] truncate text-[11.5px] leading-4';
const STRETCH = 'after:absolute after:inset-0 focus-visible:after:rounded-[10px] focus-visible:after:ring-2 focus-visible:after:ring-[var(--coral)]';

export function EventBlock({ placed, people, selected, onOpen, edit, open: isOpen = false, clash = false, menu, day, columnPx = 140, free }: Props) {
  const { instance, top, height, column, columns } = placed;
  const under = free?.under ?? 0;
  const room = free?.room ?? height;
  const hue = isOpen ? 'gray' : instance.hue;
  const style: CSSProperties = {
    top: top + 1,
    height: height - 3,
    ...columnBox(column, columns, placed.reserve, placed.indent),
    // A later block of a cascade lies over the earlier one: it is opaque (the hue's fill) and has a 1 px line of the page's paper along its left edge.
    ...(columns > 1 ? { zIndex: column + 1, ...(column > 0 ? { boxShadow: '-1px 0 0 var(--paper)' } : {}) } : {}),
    background: hueVar(hue, 'fill'),
    color: hueVar(hue, 'ink'),
    ...(under > 0 ? { paddingTop: under + (height - under < 30 ? 0 : 3) } : {}),
  };
  const oneDay = day === undefined || partOnDay(instance, day) === 'one';
  const times = oneDay ? timeSpan(instance.start, instance.end) : timeOnDay(instance, day);
  const press = useBlockPress(edit?.onLift);
  // A long press on a touch screen lifts the block to move it, so here only the right click, the Menu key and Shift+F10 open the menu.
  const context = useContextMenu(() => menu?.() ?? [], { label: `Actions for ${instance.summary}` });
  const span = edit ? daySpan(instance) : null;
  const keys = useId();
  // The last day the block has a part on: it carries the end edge; the first part of one over midnight carries the start edge.
  const lastDay = span ? addDays(span.day, Math.max(1, Math.ceil(span.to / 1440)) - 1) : null;
  const open = () => {
    if (!press.consumeClick()) onOpen(instance.key);
  };
  const compact = height - under < 30;
  const dots = dotPeople(instance, people);
  const video = videoLink({ conference: instance.video });
  const ring = hueVar(hue, 'fill');
  const lines = blockLines(room, { bottom: dots.length > 0 || instance.car || isOpen, place: Boolean(instance.location), everyone: instance.for.length >= 4, wraps: titleWraps(instance.summary, textPx(columnPx, columns, dots.length > 0 || instance.car ? 20 : 0, placed.indent ? { column } : undefined)) });
  // Dots and car sit in a bottom row when the block is tall enough for one; else at the end of the title line.
  const inline = !lines.bottom && (dots.length > 0 || instance.car || isOpen);
  const marks = (size: number, dotSize: number) => (
    <>
      {isOpen ? <span className="text-[11.5px] font-semibold">{WHO}</span> : null}
      {instance.car ? <CarMark size={size} clash={clash} /> : null}
      {/* In a narrow block the people's dots give way to the title first; the car and Who? stay. */}
      {dots.length > 0 ? (
        <span className="flex @max-[84px]:hidden">
          <PersonDots people={dots} size={dotSize} ring={ring} />
        </span>
      ) : null}
    </>
  );

  return (
    <div
      role="group"
      aria-label={`${instance.summary}, ${times}${dots.length > 0 ? `, ${forWords(dots.map((person) => person.name))}` : ''}${isOpen ? `, ${WHO}` : ''}`}
      data-testid="event-block"
      data-key={instance.key}
      data-kind={isOpen ? 'open' : 'yours'}
      data-selected={selected ? '' : undefined}
      data-editable={edit ? '' : undefined}
      draggable={edit !== undefined && !edit.resizing}
      onDragStart={edit?.onDragStart}
      onDragEnd={edit?.onDragEnd}
      onPointerDown={press.onPointerDown}
      onPointerMove={press.onPointerMove}
      onPointerUp={press.onPointerUp}
      onPointerCancel={press.onPointerCancel}
      onContextMenu={(event) => (press.holding() ? press.onContextMenu(event) : context.triggerProps.onContextMenu(event))}
      aria-describedby={edit ? keys : undefined}
      onBlur={edit?.onBlur}
      onKeyDown={(event) => {
        if (!edit?.onKeyDown(event)) context.triggerProps.onKeyDown(event);
      }}
      className={`group @container absolute flex flex-col gap-0.5 overflow-hidden rounded-[10px] ${columns > 1 ? 'px-1' : 'px-2'} ${compact ? 'justify-center py-0' : 'py-[5px]'} ${edit?.dimmed ? 'opacity-40' : ''} [@media(pointer:coarse)]:select-none ${selected ? 'shadow-[0_0_0_2px_var(--coral)]' : context.isOpen ? 'shadow-[0_0_0_2px_var(--coral-line)]' : ''}`}
      style={style}
    >
      {compact ? (
        <div className="flex min-w-0 items-center gap-[5px]">
          <button type="button" onClick={open} className={`min-w-0 truncate text-left text-[11.5px] outline-none ${STRETCH}`} style={{ flexShrink: 1, minWidth: '4ch' }}>
            {instance.summary}
          </button>
          {video ? <JoinIcon link={video} size={12} /> : null}
          {marks(12, 14)}
        </div>
      ) : (
        <>
          <div className="flex min-w-0 items-start gap-[5px]">
            <button
              type="button"
              onClick={open}
              className={`min-w-0 text-left text-[12.5px] font-semibold leading-4 outline-none [overflow-wrap:normal] [hyphens:none] [word-break:normal] @max-[84px]:block! @max-[84px]:truncate ${STRETCH}`}
              style={{ flexShrink: 1, minWidth: '4ch', display: '-webkit-box', WebkitBoxOrient: 'vertical', WebkitLineClamp: lines.titleLines, overflow: 'hidden' }}
            >
              {instance.summary}
            </button>
            {video ? <JoinIcon link={video} size={13} className="mt-px" /> : null}
            {inline ? <span className="mt-px flex flex-shrink-0 items-center gap-[5px]">{marks(13, 16)}</span> : null}
          </div>
          {lines.time ? <span className={`${LINE} tabular-nums opacity-85 @max-[84px]:hidden`}>{columns > 1 && oneDay && !(placed.indent && column === 0) ? clock(instance.start) : times}</span> : null}
          {lines.place && instance.location ? <span className={`${LINE} opacity-85`}>{instance.location}</span> : null}
          {lines.everyone ? <span className={`${LINE} opacity-85`}>Everyone</span> : null}
          <div className="mt-auto flex flex-col gap-0.5">
            {lines.bottom ? (
              <div data-testid="block-bottom" className="flex min-w-0 items-center justify-between gap-[5px]">
                {/* In a narrow block the dots give way first; the car keeps its place at the right. */}
                <span className="flex min-w-0 flex-1 overflow-hidden">{isOpen ? <span className="text-[11.5px] font-semibold">{WHO}</span> : dots.length > 0 ? <PersonDots people={dots} size={16} ring={ring} /> : null}</span>
                {instance.car ? <CarMark size={14} clash={clash} /> : null}
              </div>
            ) : null}
          </div>
        </>
      )}
      {context.menu}
      {edit && span && span.to > 1440 && (day === undefined || day === span.day) ? <ResizeHandle edge="start" span={span} onResizing={edit.onResizing} onResized={edit.onResized} /> : null}
      {edit && span && (day === undefined || day === lastDay) ? <ResizeHandle edge="end" span={span} onResizing={edit.onResizing} onResized={edit.onResized} /> : null}
      {edit ? (
        <span id={keys} className="sr-only">
          {keysHint('time')}
        </span>
      ) : null}
      {edit?.resizing ? (
        <span data-testid="resize-live" className="pointer-events-none absolute bottom-3 right-1.5 z-10 rounded-full bg-[var(--paper)] px-1.5 text-[11px] font-semibold tabular-nums text-[var(--ink)] shadow-[inset_0_0_0_1px_var(--line-2)]">
          until {clock(instance.end)}
        </span>
      ) : null}
    </div>
  );
}
