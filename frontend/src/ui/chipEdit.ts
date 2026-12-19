/**
 * @file chipEdit.ts
 * @description What a chip (an all-day chip, a Month chip, a Lanes chip) needs to be moved to another day and, for an all-day event, to have its last day changed: the attributes of its button (draggable, the drag and key handlers) and the words that describe the keys; and what a cell of days needs to take a drop. The calendar's day-drag hook makes them; the chips only spread them.
 * Used by: the all-day chip and row, the day resize edge, and the calendar's Month and Lanes views.
 */
import type { ButtonHTMLAttributes, DragEvent } from 'react';

export interface ChipEdit {
  /** The chip is the one being carried (dimmed). */
  dimmed: boolean;
  /** Spread onto the chip's button. */
  props: Pick<ButtonHTMLAttributes<HTMLButtonElement>, 'draggable' | 'onDragStart' | 'onDragEnd' | 'onKeyDown' | 'onBlur'> & { 'data-key': string };
  /** The keys, in words, for the chip's description. */
  hint: string;
  /** The edge that changes an all-day event's last day, on the chip of its last day. */
  resize?: {
    /** `days` is how far the last day moves while the edge is dragged, or null when the drag is over. */
    onResizing: (days: number | null) => void;
    /** `viaKey`: a press of the edge's arrow keys, gathered with the ones after it into one write. */
    onResized: (days: number, viaKey?: boolean) => void;
  };
}

/** A set of day cells that take a dropped chip. */
export interface DayDrop {
  cellProps: (day: string) => { onDragOver: (event: DragEvent<HTMLElement>) => void; onDrop: (event: DragEvent<HTMLElement>) => void };
  /** The day the carried chip is over, to ring its cell. */
  over: string | null;
}
