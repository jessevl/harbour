/**
 * @file attachmentPreview.test.ts
 * @description The kind of an attachment and the preview's keys.
 */
import { describe, expect, it } from 'vitest';
import { attachmentKind, previewKey } from './attachmentPreview';

describe('attachmentKind', () => {
  it('previews raster pictures and opens PDFs in a tab', () => {
    expect(attachmentKind({ type: 'image/png' })).toBe('image');
    expect(attachmentKind({ type: 'IMAGE/JPEG; name=x' })).toBe('image');
    expect(attachmentKind({ type: 'application/pdf' })).toBe('pdf');
  });
  it('downloads SVG and everything else', () => {
    for (const type of ['image/svg+xml', 'text/html', 'application/zip', '']) expect(attachmentKind({ type })).toBe('download');
  });
});

describe('previewKey', () => {
  it('steps with the arrows and stops at the ends', () => {
    expect(previewKey('ArrowRight', 0, 3)).toBe(1);
    expect(previewKey('ArrowRight', 2, 3)).toBe(2);
    expect(previewKey('ArrowLeft', 1, 3)).toBe(0);
    expect(previewKey('ArrowLeft', 0, 3)).toBe(0);
    expect(previewKey('Home', 2, 3)).toBe(0);
    expect(previewKey('End', 0, 3)).toBe(2);
  });
  it('leaves other keys alone', () => {
    expect(previewKey('Escape', 0, 3)).toBeNull();
    expect(previewKey('a', 0, 3)).toBeNull();
  });
});
