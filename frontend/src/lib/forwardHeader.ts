/**
 * @file forwardHeader.ts
 * @description Tells the block that opens a forwarded message ("---------- Forwarded message ----------" with its From, Date, Subject and To lines) from other paragraphs, so the editor can draw it small and in the sans face, tight, like a mail client's header block.
 * Used by: the compose editor's paragraph view (ui/rich/richViews).
 */
const MARKER = /^-{3,} ?Forwarded message ?-{3,}/;

export function isForwardHeader(text: string): boolean {
  return MARKER.test(text.trimStart());
}
