/**
 * @file grabOffset.ts
 * @description Where the block being dragged was grabbed, in px below its top. A block grabbed by its middle should land with its middle under the pointer, so the grid subtracts this from the pointer position. Module state, because a drag starts in a block and ends in a column.
 *
 * Used by: the block-edit hook and the touch lift.
 */
let offset = 0;

export function setGrabOffset(px: number): void {
  offset = px;
}

export function grabOffset(): number {
  return offset;
}
