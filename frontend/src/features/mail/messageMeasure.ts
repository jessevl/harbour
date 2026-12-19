/**
 * @file messageMeasure.ts
 * @description Reads what the server's measure script posts from a mail's frame: the page's height and the width a mail too wide to fit needs (0 when it fits), both clamped, or null for any other message.
 * Used by: MessageFrame.
 */

const MAX = 40000;
const MAX_WIDTH = 4000;

/** Reads the script's message: null unless it carries a height. */
export function readMeasure(data: unknown): { px: number; width: number } | null {
  const message = data as { harbourMailHeight?: unknown; harbourMailWidth?: unknown } | null;
  const px = message?.harbourMailHeight;
  if (typeof px !== 'number' || !Number.isFinite(px)) return null;
  const width = message?.harbourMailWidth;
  return {
    px: Math.min(Math.max(Math.round(px), 1), MAX),
    width: typeof width === 'number' && Number.isFinite(width) ? Math.min(Math.max(Math.round(width), 0), MAX_WIDTH) : 0,
  };
}
