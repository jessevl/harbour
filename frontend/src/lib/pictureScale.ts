/**
 * @file pictureScale.ts
 * @description Making a picture fit a mail before it is uploaded (a phone photo is 8 MB; the mail should carry a few hundred KB): the longest side is at most 2000 px, a photo becomes a JPEG at quality 0.85 (transparency on white), a PNG under about 1.5 MB (a screenshot) stays a PNG, and a picture that is already small enough is left as it is. `fitWithin` and `pictureFormat` are the pure rules (tested); `scalePicture` does the drawing with the browser's canvas. A picture the browser cannot decode throws `PictureUnreadable`.
 * Used by: the compose store (pictures written into the text), the signature editor.
 */

export const MAX_SIDE = 2000;
const PNG_KEEP_BYTES = 1.5 * 1024 * 1024;
const JPEG_QUALITY = 0.85;

export class PictureUnreadable extends Error {
  constructor() {
    super('That file could not be read as a picture.');
  }
}

/** The size a picture is drawn at: the same ratio, the longest side at most `max`. */
export function fitWithin(width: number, height: number, max = MAX_SIDE): { width: number; height: number } {
  const longest = Math.max(width, height);
  if (longest <= max) return { width, height };
  const k = max / longest;
  return { width: Math.max(1, Math.round(width * k)), height: Math.max(1, Math.round(height * k)) };
}

/** What to write a picture as: a PNG stays one while it is a screenshot (up to 1.5 MB), a GIF is never redrawn (it may move), everything else is a JPEG. */
export function pictureFormat(type: string, bytes: number): 'png' | 'jpeg' | 'keep' {
  if (type === 'image/gif') return 'keep';
  if (type === 'image/png' && bytes <= PNG_KEEP_BYTES) return 'png';
  return 'jpeg';
}

function blobOf(canvas: HTMLCanvasElement, type: string, quality?: number): Promise<Blob | null> {
  return new Promise((resolve) => canvas.toBlob(resolve, type, quality));
}

/** The width a picture file has, or 0 when the browser cannot read it. */
export async function pictureWidth(file: Blob): Promise<number> {
  try {
    const bitmap = await createImageBitmap(file);
    const width = bitmap.width;
    bitmap.close();
    return width;
  } catch {
    return 0;
  }
}

/** The size a picture is put in the text at: the usual one (`usual` px wide), unless the picture is narrower than that, when it keeps its own size instead of being stretched. */
export function sizeToInsert<S extends string>(width: number, usualPx: number, usual: S): S | 'natural' {
  return width > 0 && width < usualPx ? 'natural' : usual;
}

/** The picture ready to upload: scaled down, and smaller than the original or else the original. `allowPng` false always writes a JPEG (the signature's picture, which must stay small). */
export async function scalePicture(file: File, max = MAX_SIDE, allowPng = true): Promise<File> {
  const format = allowPng ? pictureFormat(file.type, file.size) : file.type === 'image/gif' ? 'keep' : 'jpeg';
  if (format === 'keep') return file;
  let bitmap: ImageBitmap;
  try {
    bitmap = await createImageBitmap(file);
  } catch {
    throw new PictureUnreadable();
  }
  try {
    const { width, height } = fitWithin(bitmap.width, bitmap.height, max);
    const small = width === bitmap.width && height === bitmap.height;
    // Nothing to shrink in a PNG or a JPEG that is already small: it goes as it is.
    if (small && (format === 'png' || file.size <= 400 * 1024) && (file.type === 'image/png' || file.type === 'image/jpeg')) return file;
    const canvas = document.createElement('canvas');
    canvas.width = width;
    canvas.height = height;
    const ctx = canvas.getContext('2d');
    if (!ctx) throw new PictureUnreadable();
    if (format === 'jpeg') {
      // A JPEG has no transparency: it would turn black.
      ctx.fillStyle = '#fff'; // the picture's own pixels, not UI chrome
      ctx.fillRect(0, 0, width, height);
    }
    ctx.drawImage(bitmap, 0, 0, width, height);
    let out = await blobOf(canvas, format === 'png' ? 'image/png' : 'image/jpeg', JPEG_QUALITY);
    // A screenshot that is still big as a PNG is a photograph after all.
    if (format === 'png' && out && out.size > PNG_KEEP_BYTES) out = await blobOf(canvas, 'image/jpeg', JPEG_QUALITY);
    if (!out) throw new PictureUnreadable();
    if (small && out.size >= file.size) return file;
    const png = out.type === 'image/png';
    const base = file.name.replace(/\.[^.]*$/, '') || 'picture';
    return new File([out], `${base}.${png ? 'png' : 'jpg'}`, { type: out.type });
  } finally {
    bitmap.close();
  }
}
