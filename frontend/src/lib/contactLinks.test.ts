/**
 * @file contactLinks.test.ts
 * @description mailtoHref and telHref cannot be made to carry extra headers or schemes.
 */
import { describe, expect, it } from 'vitest';
import { mailtoHref, telHref } from './contactLinks';

describe('mailtoHref', () => {
  it('keeps a plain address and joins several with commas', () => {
    expect(mailtoHref('a@b.c')).toBe('mailto:a@b.c');
    expect(mailtoHref(['a@b.c', 'd@e.f'])).toBe('mailto:a@b.c,d@e.f');
  });
  it('encodes ? & # so no bcc or body can be injected', () => {
    const href = mailtoHref('a@b.c?bcc=x@evil.example&body=hi');
    expect(href).not.toContain('?');
    expect(href).not.toContain('&');
    expect(href).toBe('mailto:a@b.c%3Fbcc%3Dx@evil.example%26body%3Dhi');
  });
  it('encodes a comma inside one address so it stays one recipient', () => {
    expect(mailtoHref(['a@b.c,x@evil.example'])).toBe('mailto:a@b.c%2Cx@evil.example');
  });
  it('adds only the subject we give, encoded', () => {
    expect(mailtoHref('a@b.c', 'Hi & bye')).toBe('mailto:a@b.c?subject=Hi%20%26%20bye');
    expect(mailtoHref('a@b.c?bcc=x', 's').split('?')).toHaveLength(2);
  });
});

describe('telHref', () => {
  it('keeps dialling characters only', () => {
    expect(telHref('+31 6 12-34 56 78')).toBe('tel:+31612345678');
    expect(telHref('1;phone-context=evil.example')).toBe('tel:1');
  });
});
