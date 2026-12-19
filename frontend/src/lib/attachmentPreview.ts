/**
 * @file attachmentPreview.ts
 * @description What opening an attachment does: a picture opens in the preview, a PDF in a new tab, everything else downloads. The kind is read from the type the mail wrote, only to pick the screen; the server decides what may be shown (it sniffs the bytes and serves anything else as a download). `previewKey` is the preview's keyboard: arrows step through the mail's pictures without wrapping, Escape is the dialog's own.
 * Used by: MessageBody, AttachmentPreview.
 */
import type { Attachment } from '@/api/mailTypes';

export type AttachmentKind = 'image' | 'pdf' | 'download';

/** Raster pictures a browser shows; SVG is a download on purpose (it can carry script). */
const IMAGE_TYPES = new Set(['image/png', 'image/jpeg', 'image/gif', 'image/webp', 'image/avif']);

export function attachmentKind(a: Pick<Attachment, 'type'>): AttachmentKind {
  const type = a.type.toLowerCase().split(';')[0]?.trim() ?? '';
  if (IMAGE_TYPES.has(type)) return 'image';
  if (type === 'application/pdf') return 'pdf';
  return 'download';
}

/** The index the preview moves to for a key, or `null` when the key is not one of its own. */
export function previewKey(key: string, index: number, count: number): number | null {
  if (key === 'ArrowRight') return Math.min(index + 1, count - 1);
  if (key === 'ArrowLeft') return Math.max(index - 1, 0);
  if (key === 'Home') return 0;
  if (key === 'End') return count - 1;
  return null;
}
