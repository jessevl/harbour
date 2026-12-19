/**
 * @file draftPictures.ts
 * @description The pictures written into a mail, as the editor shows them: a blob URL per picture of a draft. A picture just added is shown from its own bytes at once; one the draft already held (reopened, or quoted from the mail being answered) is fetched with the person's token the first time and kept for the session. Keys are the draft and the picture's id; nothing is kept after the page closes.
 * Used by: the compose store (adding a picture), the picture element of the editor.
 */
import { draftPictureBlob } from '@/api/composeApi';

const urls = new Map<string, Promise<string>>();

const key = (draft: string, cid: string): string => `${draft}/${cid}`;

/** Remembers the bytes of a picture that was just added, so it shows without a second fetch. */
export function rememberPicture(draft: string, cid: string, blob: Blob): void {
  urls.set(key(draft, cid), Promise.resolve(URL.createObjectURL(blob)));
}

/** The URL to show a picture of a draft from; rejects when it cannot be fetched (the element says so). */
export function pictureUrl(draft: string, cid: string): Promise<string> {
  const k = key(draft, cid);
  let url = urls.get(k);
  if (!url) {
    url = draftPictureBlob(draft, cid).then((blob) => URL.createObjectURL(blob));
    urls.set(k, url);
    // A failed fetch is tried again next time it is asked for.
    url.catch(() => urls.delete(k));
  }
  return url;
}
