/**
 * @file replyLead.test.ts
 * @description The quick reply goes first in the draft's text and HTML, escaped; an empty one changes nothing.
 */
import { describe, expect, it } from 'vitest';
import { withLead } from './replyLead';

describe('withLead', () => {
  const body = { text: '\nOn Mon, Koos wrote:\n> Who drives?', html: '<p><br></p><p>On Mon, Koos wrote:</p><blockquote>Who drives?</blockquote>' };
  it('puts the reply first', () => {
    const out = withLead(body, ' Yes, I can drive <3 ');
    expect(out.text.startsWith('Yes, I can drive <3\n\nOn Mon')).toBe(true);
    expect(out.html.startsWith('<p>Yes, I can drive &lt;3</p><p><br></p>')).toBe(true);
  });
  it('leaves the body alone without a reply', () => {
    expect(withLead(body, '  ')).toBe(body);
  });
});
