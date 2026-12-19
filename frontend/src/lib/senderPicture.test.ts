/**
 * @file senderPicture.test.ts
 * @description Tests which picture a sender's avatar may show: the card's picture first, the organisation's logo only with the switch on, nothing for a person.
 */
import { describe, expect, it } from 'vitest';
import { senderPicture } from './senderPicture';

describe('senderPicture', () => {
  it('shows an organisation’s logo only while Sender logos is on', () => {
    expect(senderPicture({ org: 'bol.com' }, true)).toEqual({ kind: 'logo', domain: 'bol.com', key: 'logo:bol.com' });
    expect(senderPicture({ org: 'bol.com' }, false)).toBeNull();
  });
  it('prefers the picture on the sender’s card, whatever the switch says', () => {
    const photo = '/api/contacts/cards/abc/photo';
    expect(senderPicture({ org: 'bol.com', photo }, true)).toEqual({ kind: 'photo', path: photo, key: `photo:${photo}` });
    expect(senderPicture({ photo }, false)?.kind).toBe('photo');
  });
  it('keeps the coloured initial for a person without a card picture, and for cached rows that name no picture', () => {
    expect(senderPicture({ org: '', photo: '' }, true)).toBeNull();
    expect(senderPicture({}, true)).toBeNull();
  });
});
