/**
 * @file senderPictureApi.ts
 * @description The pictures of a sender: the logo of an organisation (GET /api/mail/logo/{domain}) and the picture of the sender's card in the Family book (GET /api/contacts/cards/{id}/photo), fetched with the person's token as blobs, since an <img> cannot send it. An answer that is not an image is refused here, so nothing else is ever drawn.
 * Used by: stores/senderPictures (the per-session map of sender pictures).
 */
import { pb } from './client';

const CARD_PHOTO = /^\/api\/contacts\/cards\/[A-Za-z0-9_-]+\/photo$/;

async function imageBlob(path: string): Promise<Blob> {
  const res = await fetch(pb.buildURL(path), { headers: pb.authStore.token ? { Authorization: pb.authStore.token } : {} });
  if (!res.ok) throw new Error(`No picture (${res.status}).`);
  const blob = await res.blob();
  if (!blob.type.startsWith('image/')) throw new Error('That is not a picture.');
  return blob;
}

/** The logo of an organisation domain; rejects when it has none. */
export function senderLogoBlob(domain: string): Promise<Blob> {
  return imageBlob(`/api/mail/logo/${encodeURIComponent(domain)}`);
}

/** The picture of a card, from the path a participant's `photo` names; rejects for any other path. */
export function cardPhotoBlob(path: string): Promise<Blob> {
  if (!CARD_PHOTO.test(path)) return Promise.reject(new Error('Not a card picture.'));
  return imageBlob(path);
}
