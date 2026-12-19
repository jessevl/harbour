/**
 * @file signaturePictures.ts
 * @description A signature's picture lives in its HTML as a data URI (the server stores one value). The signature editor holds pictures as `cid:sigpicN` references like a mail does, with their data URIs on the side; these two functions go between the two forms, and `shrinkForSignature` makes a picture small enough (at most 200 KB, the server's limit) by scaling it down in steps. The Go twin of the data URI rule is backend/internal/sanitize/compose_signature.go.
 * Used by: the signature editor.
 */
import { scalePicture } from './pictureScale';

export const SIGNATURE_PICTURE_MAX = 200 * 1024;

const DATA_SRC = /src=(["'])(data:image\/(?:png|jpeg|gif|webp);base64,[A-Za-z0-9+/=\s]+)\1/g;

/** The signature's HTML as the editor opens it: each picture a `cid:sigpicN`, with its data URI by that id. */
export function signatureToEditor(html: string): { html: string; pictures: Map<string, string> } {
  const pictures = new Map<string, string>();
  const out = html.replace(DATA_SRC, (_all, _quote: string, uri: string) => {
    const id = `sigpic${pictures.size + 1}`;
    pictures.set(id, uri);
    return `src="cid:${id}"`;
  });
  return { html: out, pictures };
}

/** The editor's HTML as the signature is saved: each `cid:sigpicN` is its data URI again; one with no picture behind it is left out. */
export function signatureFromEditor(html: string, pictures: ReadonlyMap<string, string>): string {
  const swapped = html.replace(/src="cid:([^"]*)"/g, (_all, id: string) => (pictures.has(id) ? `src="${pictures.get(id) ?? ''}"` : 'src="x:"'));
  return swapped.replace(/<p><img src="x:"[^>]*><\/p>/g, '');
}

/** A picture as a file of at most 200 KB: 600, then 400, then 300 px on the longest side, always a JPEG (a GIF is kept and refused when it is too big). Null when it cannot be made that small. */
export async function shrinkForSignature(file: File): Promise<File | null> {
  for (const side of [600, 400, 300]) {
    const scaled = await scalePicture(file, side, false);
    if (scaled.size <= SIGNATURE_PICTURE_MAX) return scaled;
  }
  return null;
}

/** A file as a data URI. */
export function dataUri(file: Blob): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => resolve(typeof reader.result === 'string' ? reader.result : '');
    reader.onerror = () => reject(new Error('The picture could not be read.'));
    reader.readAsDataURL(file);
  });
}
