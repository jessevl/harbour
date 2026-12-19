/**
 * @file mailto.test.ts
 * @description Reading a `mailto:` link (RFC 6068): the addresses before `?` and in `to`, `cc` and `bcc`, the subject and the body with their escapes, a plus kept as a plus, other headers left out, a part that is not an address kept as a marked recipient; the body put in place of the new draft's cursor line above the signature; and whether the browser can be asked.
 */
import { describe, expect, it } from 'vitest';
import { canHandleMailto, parseMailto, withMailtoBody } from './mailto';

const addresses = (list: readonly { address: string }[]) => list.map((r) => r.address);

describe('parseMailto', () => {
  it('reads the addresses, Cc, Bcc, subject and body', () => {
    const m = parseMailto('mailto:wil@example.org,silke@example.org?cc=mila%40example.org&bcc=jelle@example.org&subject=Play%20date%3F&body=Hi%20Wil%2C%0D%0ASaturday%3F');
    expect(addresses(m.to)).toEqual(['wil@example.org', 'silke@example.org']);
    expect(addresses(m.cc)).toEqual(['mila@example.org']);
    expect(addresses(m.bcc)).toEqual(['jelle@example.org']);
    expect(m.subject).toBe('Play date?');
    expect(m.body).toBe('Hi Wil,\nSaturday?');
  });

  it('adds `to` headers to the path, once each, and reads names', () => {
    const m = parseMailto('mailto:wil@example.org?to=Silke%20de%20Vries%20%3Csilke%40example.org%3E&to=WIL@example.org');
    expect(m.to.map((r) => [r.name, r.address])).toEqual([
      ['wil@example.org', 'wil@example.org'],
      ['Silke de Vries', 'silke@example.org'],
    ]);
  });

  it('keeps a plus as a plus, leaves other headers out and takes a bare address list', () => {
    expect(parseMailto('mailto:?subject=1+1&in-reply-to=%3Cx%40y%3E').subject).toBe('1+1');
    expect(addresses(parseMailto('wil@example.org').to)).toEqual(['wil@example.org']);
    expect(parseMailto('mailto:').to).toEqual([]);
  });

  it('keeps what is not an address as a marked recipient, and survives a broken escape', () => {
    const m = parseMailto('mailto:not-an-address?subject=50%');
    expect(m.to).toHaveLength(1);
    expect(m.to[0]?.address).toBe('not-an-address');
    expect(m.subject).toBe('50%');
  });
});

describe('withMailtoBody', () => {
  const draft = '<p><br></p><p><br></p><p>-- </p><p>Jelle</p>';

  it('puts the text where the cursor line was, above the signature', () => {
    expect(withMailtoBody(draft, 'Hi Wil\nSee you')).toBe('<p>Hi Wil</p><p>See you</p><p><br></p><p>-- </p><p>Jelle</p>');
  });

  it('leaves the draft alone with no text', () => {
    expect(withMailtoBody(draft, '  ')).toBe(draft);
  });
});

describe('canHandleMailto', () => {
  it('needs registerProtocolHandler', () => {
    expect(canHandleMailto({ registerProtocolHandler: () => undefined })).toBe(true);
    expect(canHandleMailto({})).toBe(false);
    expect(canHandleMailto(undefined)).toBe(false);
  });
});
