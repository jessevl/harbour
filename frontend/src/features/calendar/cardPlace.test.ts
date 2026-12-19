/**
 * @file cardPlace.test.ts
 * @description The event card sits beside its block on the side with room, level with the block's top, inside the grid area; a tall card is held to the area and a block with no room beside it is overlapped from the edge with more room.
 */
import { describe, expect, it } from 'vitest';
import { CARD_GAP, CARD_WIDTH, cardPlace } from './cardPlace';

const area = { left: 300, top: 200, right: 1420, bottom: 850 };
const block = (left: number, top: number, width = 140, height = 60) => ({ left, top, right: left + width, bottom: top + height });

describe('cardPlace', () => {
  it('goes to the right of a block that has room there, level with its top', () => {
    const place = cardPlace(block(400, 400), area, 420);
    expect(place).toMatchObject({ side: 'right', left: 400 + 140 + CARD_GAP, top: 400 });
  });

  it('goes to the left of a block near the right edge, so no column the card does not sit on is covered', () => {
    const place = cardPlace(block(1200, 400), area, 420);
    expect(place.side).toBe('left');
    expect(place.left + CARD_WIDTH).toBe(1200 - CARD_GAP);
  });

  it('moves up when the card would run under the area\'s foot and stays below its top', () => {
    const place = cardPlace(block(400, 700), area, 420);
    expect(place.top).toBe(850 - CARD_GAP - 420);
    expect(cardPlace(block(400, 100), area, 420).top).toBe(200 + CARD_GAP);
  });

  it('holds a card taller than the area to the area and lets it scroll', () => {
    const place = cardPlace(block(400, 400), area, 2000);
    expect(place.maxHeight).toBe(850 - 200 - 2 * CARD_GAP);
    expect(place.top).toBe(200 + CARD_GAP);
  });

  it('overlaps a block that spans the area (a day view) from the edge with more room, inside the area', () => {
    const place = cardPlace(block(320, 400, 1080), area, 420);
    expect(place.left + CARD_WIDTH).toBeLessThanOrEqual(area.right - CARD_GAP);
    expect(place.left).toBeGreaterThanOrEqual(area.left + CARD_GAP);
  });
});
