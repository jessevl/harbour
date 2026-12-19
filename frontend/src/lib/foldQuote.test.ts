/**
 * @file foldQuote.test.ts
 * @description A reply's HTML splits at the blank line before "On … wrote:", and a body with no quote does not split.
 */
import { describe, expect, it } from 'vitest';
import { splitQuote } from './foldQuote';

describe('splitQuote', () => {
  it('keeps the cursor line and the signature above the fold and the quote below it', () => {
    const html = '<p><br></p><p><br></p><p>--</p><p>Jelle</p><p><br></p><p>On Mon, Wil wrote:</p><blockquote><p>Hi</p></blockquote>';
    expect(splitQuote(html)).toEqual({ head: '<p><br></p><p><br></p><p>--</p><p>Jelle</p>', quote: '<p><br></p><p>On Mon, Wil wrote:</p><blockquote><p>Hi</p></blockquote>' });
  });
  it('gives the same body back when the two halves are put together', () => {
    const html = '<p>Yes!</p><p><br></p><p>On Mon, Wil wrote:</p><blockquote><p>Hi</p></blockquote>';
    const parts = splitQuote(html);
    expect((parts?.head ?? '') + (parts?.quote ?? '')).toBe(html);
  });
  it('is null when there is no quote', () => {
    expect(splitQuote('<p>Hello</p>')).toBeNull();
  });
});
