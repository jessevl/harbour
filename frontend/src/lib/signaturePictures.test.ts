/**
 * @file signaturePictures.test.ts
 * @description The two forms of a signature's picture: data URI in the stored HTML, `cid:sigpicN` in the editor, and back; a reference with no picture behind it is left out.
 * Used by: vitest.
 */
import { describe, expect, it } from 'vitest';
import { signatureFromEditor, signatureToEditor } from './signaturePictures';

const URI = 'data:image/png;base64,iVBORw0KGgo=';

describe('signature pictures', () => {
  it('go to cid references for the editor and come back as data URIs', () => {
    const stored = `<p>Jelle</p><p><img src="${URI}" alt="logo" width="200" style="max-width:100%;height:auto"></p>`;
    const { html, pictures } = signatureToEditor(stored);
    expect(html).toBe('<p>Jelle</p><p><img src="cid:sigpic1" alt="logo" width="200" style="max-width:100%;height:auto"></p>');
    expect(pictures.get('sigpic1')).toBe(URI);
    expect(signatureFromEditor(html, pictures)).toBe(stored);
  });

  it('leave out a picture nothing backs', () => {
    expect(signatureFromEditor('<p>a</p><p><img src="cid:gone" alt="x"></p>', new Map())).toBe('<p>a</p>');
  });
});
