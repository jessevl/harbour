/**
 * @file cardPlace.ts
 * @description Where an event's card sits (the anchored card of a click on a block, as Google Calendar, Fantastical and Outlook show one): beside the block on the side with room (the right unless the card would leave the grid, then the left; when neither has room, the side with more room, over the block), its top level with the block's top, and kept inside the grid area (below the day header and the all-day row, above the Family band) so it never covers the toolbar or the week's labels. A card taller than the area scrolls inside it.
 * Used by: EventCard.
 */
export interface Box {
  left: number;
  top: number;
  right: number;
  bottom: number;
}

export interface CardPlace {
  left: number;
  top: number;
  /** The most height the card may take; its content scrolls beyond. */
  maxHeight: number;
  side: 'right' | 'left';
}

export const CARD_WIDTH = 360;
/** Air between the card and the block, and between the card and the area's edges. */
export const CARD_GAP = 8;

export function cardPlace(block: Box, area: Box, height: number, width = CARD_WIDTH): CardPlace {
  const roomRight = area.right - CARD_GAP - (block.right + CARD_GAP);
  const roomLeft = block.left - CARD_GAP - (area.left + CARD_GAP);
  const side = roomRight >= width || (roomLeft < width && roomRight >= roomLeft) ? 'right' : 'left';
  const beside = side === 'right' ? block.right + CARD_GAP : block.left - CARD_GAP - width;
  // Without room on either side the card overlaps the block, flush with the area's edge on the side with more room.
  const room = side === 'right' ? roomRight : roomLeft;
  const left = room >= width ? beside : side === 'right' ? area.right - CARD_GAP - width : area.left + CARD_GAP;
  const top0 = area.top + CARD_GAP;
  const available = Math.max(120, area.bottom - CARD_GAP - top0);
  const shown = Math.min(height, available);
  // Level with the block's top (its visible part when it is scrolled partly out), moved up when the card would run past the area's foot.
  const level = Math.max(block.top, top0);
  const top = Math.min(level, area.bottom - CARD_GAP - shown);
  return { left: Math.max(area.left + CARD_GAP, left), top: Math.max(top, top0), maxHeight: available, side };
}
