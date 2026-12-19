/**
 * @file senderPicture.ts
 * @description Which picture a sender's avatar may show: the picture on their Family-book card first (the household's own data, always), else the logo of their organisation when the person keeps Sender logos on; nothing for a person without a card picture, who keeps the coloured initial. The key names the picture once per session (one fetch per card or per domain, however many rows show it).
 * Used by: ui/SenderAvatar, stores/senderPictures.
 */
import type { Participant } from '@/api/mailTypes';

export type SenderPicture = { kind: 'photo'; path: string; key: string } | { kind: 'logo'; domain: string; key: string };

export function senderPicture(person: Pick<Participant, 'org' | 'photo'>, logos: boolean): SenderPicture | null {
  const photo = person.photo ?? '';
  if (photo !== '') return { kind: 'photo', path: photo, key: `photo:${photo}` };
  const org = person.org ?? '';
  if (logos && org !== '') return { kind: 'logo', domain: org, key: `logo:${org}` };
  return null;
}
