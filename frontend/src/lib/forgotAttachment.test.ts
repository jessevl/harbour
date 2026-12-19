/**
 * @file forgotAttachment.test.ts
 * @description The attachment reminder's reading of a mail: English and Dutch words that mention a file count in the person's own text, and not in the quoted original, a forwarded message or the signature; near misses ("attack", "bijlagenummer") never count; a file attached or on its way means nothing is asked.
 */
import { describe, expect, it } from 'vitest';
import { attachmentMention, forgotAttachment, ownWords } from './forgotAttachment';

describe('attachmentMention', () => {
  it.each([
    ['I attached the form.', 'attached'],
    ['See the attachment for the rota.', 'attachment'],
    ['Attachments: the photos', 'Attachments'],
    ["I'll attach the letter.", 'attach'],
    ['Please find enclosed the invoice.', 'enclosed'],
    ['In de bijlage vind je het rooster.', 'bijlage'],
    ['Ik stuur het als bijlage mee.', 'bijlage'],
    ['Bijgevoegd het formulier.', 'Bijgevoegd'],
    ['Zie de bijlagen.', 'bijlagen'],
    ['Het rooster is bijgesloten.', 'bijgesloten'],
    ['Bijgaand de foto’s.', 'Bijgaand'],
  ])('finds a mention in %j', (text, word) => {
    expect(attachmentMention(text)).toBe(word);
  });

  it.each(['Saturday works!', 'The attack on the castle was fun.', 'Het bijlagenummer staat op de factuur.', 'Unattachedness is a word.', ''])('finds none in %j', (text) => {
    expect(attachmentMention(text)).toBe('');
  });

  it('reads only what the person wrote, not the quoted original', () => {
    const reply = 'Thanks, Saturday works.\n\nOn Mon 9 Nov 2026 07:02, Wil wrote:\n> I attached the rota.\n> > See the attachment';
    expect(attachmentMention(reply)).toBe('');
    expect(attachmentMention('Op 09-11-2026 07:02 schreef Wil:\n> zie bijlage')).toBe('');
  });

  it('stops at the signature and at a forwarded message', () => {
    expect(attachmentMention('See you then.\n-- \nJelle · attachments welcome')).toBe('');
    expect(attachmentMention('For you.\n\n---------- Forwarded message ----------\nFrom: Wil <wil@example.org>\nI attached the form.')).toBe('');
    expect(ownWords('Hi\n-- \nJelle')).toBe('Hi');
  });
});

describe('forgotAttachment', () => {
  it('asks when the text mentions a file and none is there', () => {
    expect(forgotAttachment('The form is attached.', 0)).toBe('Your mail says “attached”, but nothing is attached.');
  });

  it('asks nothing when a file is attached or on its way, or when nothing is mentioned', () => {
    expect(forgotAttachment('The form is attached.', 1)).toBeNull();
    expect(forgotAttachment('Saturday works.', 0)).toBeNull();
  });
});
