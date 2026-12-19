/**
 * @file senderPictures.ts
 * @description The pictures of senders as the avatars show them: a blob URL per card picture or organisation domain, fetched once per session, at most two at a time (a logo the server has not seen yet takes a few seconds to look up, and the app's own requests must not wait behind a row of them). A picture that does not exist is remembered as none, so no row asks again; nothing is kept after the page closes.
 * Used by: ui/SenderAvatar.
 */
import { cardPhotoBlob, senderLogoBlob } from '@/api/senderPictureApi';
import type { SenderPicture } from '@/lib/senderPicture';

const MAX_IN_FLIGHT = 2;

const pending = new Map<string, Promise<string | null>>();
const settled = new Map<string, string | null>();
const queue: (() => void)[] = [];
let inFlight = 0;

function next(): void {
  while (inFlight < MAX_IN_FLIGHT && queue.length > 0) {
    const run = queue.shift();
    if (run) {
      inFlight++;
      run();
    }
  }
}

function fetchBlob(picture: SenderPicture): Promise<Blob> {
  return picture.kind === 'photo' ? cardPhotoBlob(picture.path) : senderLogoBlob(picture.domain);
}

/** The picture's URL when it is already known this session: a URL, null for none, undefined when not asked yet. */
export function knownSenderPicture(picture: SenderPicture): string | null | undefined {
  return settled.get(picture.key);
}

/** The URL to show a sender's picture from, or null when there is none. Never rejects. */
export function senderPictureUrl(picture: SenderPicture): Promise<string | null> {
  const known = pending.get(picture.key);
  if (known) return known;
  const url = new Promise<string | null>((resolve) => {
    queue.push(() => {
      fetchBlob(picture)
        .then((blob) => URL.createObjectURL(blob))
        .catch(() => null)
        .then((found) => {
          settled.set(picture.key, found);
          resolve(found);
          inFlight--;
          next();
        });
    });
    next();
  });
  pending.set(picture.key, url);
  return url;
}
