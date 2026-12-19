/**
 * @file recipientText.test.ts
 * @description Reading To, Cc and Bcc text: "Name <address>", bare addresses, "Name address", lists split by commas, semicolons and new lines (not inside quotes or angle brackets), the same address once, and what is not an address kept as written and refused by Send.
 */
import { describe, expect, it } from 'vitest';
import { invalidRecipients, isInvalidRecipient, invalidRecipient, looksLikeRecipients, readRecipients } from './recipientText';

describe('readRecipients', () => {
  it('reads a name with its address in angle brackets', () => {
    expect(readRecipients('Wil <wil@x.nl>').people).toEqual([{ name: 'Wil', address: 'wil@x.nl', card: '', home: '', members: [] }]);
  });

  it('reads a pasted list split by commas, semicolons and new lines, a quoted comma staying in the name', () => {
    const r = readRecipients('"de Vries, Wil" <wil@x.nl>, silke@x.nl; Ben Coach ben@club.example\nmailto:koos@x.nl');
    expect(r.people.map((p) => [p.name, p.address])).toEqual([
      ['de Vries, Wil', 'wil@x.nl'],
      ['silke@x.nl', 'silke@x.nl'],
      ['Ben Coach', 'ben@club.example'],
      ['koos@x.nl', 'koos@x.nl'],
    ]);
    expect(r.invalid).toEqual([]);
  });

  it('keeps what is not an address as written, and an address once', () => {
    const r = readRecipients('wil@x.nl, Wil <WIL@x.nl>, wil@x, Silke');
    expect(r.people).toHaveLength(1);
    expect(r.invalid).toEqual(['wil@x', 'Silke']);
  });

  it('takes a paste as recipients only when it looks like some', () => {
    expect(looksLikeRecipients('Wil')).toBe(false);
    expect(looksLikeRecipients('wil@x.nl')).toBe(true);
    expect(looksLikeRecipients('Wil, Silke')).toBe(true);
  });
});

describe('invalid recipients', () => {
  it('marks a chip whose address is not one, never a home', () => {
    expect(isInvalidRecipient(invalidRecipient('wil@x'))).toBe(true);
    expect(isInvalidRecipient({ name: 'The de Vries home', address: '', card: '', home: 'urn:uuid:1', members: [] })).toBe(false);
  });

  it('lists them across To, Cc and Bcc', () => {
    const ok = { name: 'Wil', address: 'wil@x.nl', card: '', home: '', members: [] };
    expect(invalidRecipients({ to: [ok, invalidRecipient('Silke')], cc: [], bcc: [invalidRecipient('ben@')] })).toEqual(['Silke', 'ben@']);
  });
});
