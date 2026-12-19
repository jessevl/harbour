/**
 * @file richPicture.test.ts
 * @description Pictures in the compose editor's text, on a headless Slate editor: a picture goes where the cursor is (a line is split there, an empty line is replaced), is never the last block, takes Small, Medium and Full width, is removed by Backspace and Delete (selected or next to the cursor), Undo brings it back, and it is written as an inline picture in the HTML and as "[picture: name]" in the text; files from a paste are sorted into pictures and the rest.
 * Used by: vitest.
 */
import { createEditor, Editor, Transforms, type Descendant } from 'slate';
import { HistoryEditor, withHistory } from 'slate-history';
import { withReact } from 'slate-react';
import { describe, expect, it } from 'vitest';
import { bodyOf } from '@/lib/richOut';
import { imageFiles, insertPicture, isPicture, otherFiles, pictureKey, removePicture, setPictureSize } from './richPicture';
import { isBlock, withRich } from './richEditor';

function editorWith(lines: string[], at?: { line: number; offset: number }) {
  const editor = withRich(withHistory(withReact(createEditor())));
  editor.children = lines.map((text): Descendant => ({ type: 'paragraph', children: [{ text }] }));
  const where = at ?? { line: lines.length - 1, offset: (lines[lines.length - 1] ?? '').length };
  Transforms.select(editor, { path: [where.line, 0], offset: where.offset });
  return editor;
}

const kinds = (editor: Editor) => editor.children.map((n) => (isPicture(n) ? 'image' : 'type' in n ? n.type : '?'));
const texts = (editor: Editor) => editor.children.map((n) => (isPicture(n) ? '[img]' : Editor.string(editor, [editor.children.indexOf(n)])));
const pic = { cid: 'att1', alt: 'plan.png' };

describe('insertPicture', () => {
  it('goes after the line the cursor ends, with a line to go on in', () => {
    const editor = editorWith(['Look:']);
    insertPicture(editor, pic);
    expect(texts(editor)).toEqual(['Look:', '[img]', '']);
    expect(editor.selection?.anchor.path).toEqual([2, 0]);
  });

  it('splits the line at the cursor', () => {
    const editor = editorWith(['Hello world'], { line: 0, offset: 6 });
    insertPicture(editor, pic);
    expect(texts(editor)).toEqual(['Hello ', '[img]', 'world']);
  });

  it('replaces an empty line', () => {
    const editor = editorWith(['A', '', 'B'], { line: 1, offset: 0 });
    insertPicture(editor, pic);
    expect(texts(editor)).toEqual(['A', '[img]', 'B']);
  });

  it('at the start of a line puts the picture above it, without an empty line before', () => {
    const editor = editorWith(['Caption'], { line: 0, offset: 0 });
    insertPicture(editor, pic);
    expect(texts(editor)).toEqual(['[img]', 'Caption']);
  });

  it('goes after a list or a quote when the cursor is inside one', () => {
    const editor = withRich(withHistory(withReact(createEditor())));
    editor.children = [{ type: 'bulleted-list', children: [{ type: 'list-item', children: [{ text: 'Bread' }] }] }];
    Transforms.select(editor, { path: [0, 0, 0], offset: 5 });
    insertPicture(editor, pic);
    expect(kinds(editor)).toEqual(['bulleted-list', 'image', 'paragraph']);
  });

  it('is one Undo step', () => {
    const editor = editorWith(['Look:']);
    insertPicture(editor, pic);
    editor.undo();
    expect(texts(editor)).toEqual(['Look:']);
  });
});

describe('a picture in the body', () => {
  it('sizes and writes out as an inline picture, and as a line of text', () => {
    const editor = editorWith(['Look:']);
    insertPicture(editor, pic);
    setPictureSize(editor, [1], 'small');
    const body = bodyOf(editor.children.filter(isBlock));
    expect(body.html).toBe('<p>Look:</p><p><img src="cid:att1" alt="plan.png" width="200" style="max-width:100%;height:auto"></p><p><br></p>');
    expect(body.text).toBe('Look:\n[picture: plan.png]');
  });
});

describe('removing a picture', () => {
  const withPicture = () => {
    const editor = editorWith(['AB', 'C'], { line: 0, offset: 1 });
    insertPicture(editor, pic);
    return editor; // A, [img], B, C
  };

  it('Backspace removes the selected one', () => {
    const editor = withPicture();
    Transforms.select(editor, { path: [1, 0], offset: 0 });
    expect(pictureKey(editor, { key: 'Backspace', metaKey: false, ctrlKey: false, altKey: false })).toBe(true);
    expect(texts(editor)).toEqual(['A', 'B', 'C']);
  });

  it('Backspace at the start of the line after it, and Delete at the end of the line before it, remove it', () => {
    let editor = withPicture();
    Transforms.select(editor, Editor.start(editor, [2]));
    expect(pictureKey(editor, { key: 'Backspace', metaKey: false, ctrlKey: false, altKey: false })).toBe(true);
    expect(texts(editor)).toEqual(['A', 'B', 'C']);
    editor = withPicture();
    Transforms.select(editor, Editor.end(editor, [0]));
    expect(pictureKey(editor, { key: 'Delete', metaKey: false, ctrlKey: false, altKey: false })).toBe(true);
    expect(texts(editor)).toEqual(['A', 'B', 'C']);
  });

  it('leaves other Backspaces alone, and Undo brings the picture back', () => {
    const editor = withPicture();
    Transforms.select(editor, Editor.end(editor, [3]));
    expect(pictureKey(editor, { key: 'Backspace', metaKey: false, ctrlKey: false, altKey: false })).toBe(false);
    // A later keystroke in a real editor, so it is its own step in the history.
    HistoryEditor.withoutMerging(editor, () => removePicture(editor, [1]));
    expect(texts(editor)).toEqual(['A', 'B', 'C']);
    editor.undo();
    expect(texts(editor)).toEqual(['A', '[img]', 'B', 'C']);
  });
});

describe('files that come with a paste or a drop', () => {
  it('pictures become pictures, the rest attachments', () => {
    const files = [new File(['x'], 'a.png', { type: 'image/png' }), new File(['x'], 'b.pdf', { type: 'application/pdf' }), new File(['x'], 'c.jpg', { type: 'image/jpeg' })];
    expect(imageFiles(files).map((f) => f.name)).toEqual(['a.png', 'c.jpg']);
    expect(otherFiles(files).map((f) => f.name)).toEqual(['b.pdf']);
  });
});
