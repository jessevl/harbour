/**
 * @file richFormat.ts
 * @description The compose editor's colour, size and alignment commands: the text colour and the highlight of the selection (or of what is typed next), small, normal or large text, and the alignment of the selected lines (the start of the line, centre, right; lines in a list keep the list's). `null` and '' mean "Automatic", "Normal" and the start of the line, which take the mark or the alignment off. What each is now at the cursor is read for the toolbar.
 * Used by: ComposeToolbar and its menus.
 */
import { Editor, Element, Transforms } from 'slate';
import type { Align, TextSize } from '@/lib/richText';

export type ColourKind = 'color' | 'bg';

/** The colour of the text at the cursor, '' when it is automatic. */
export function activeColour(editor: Editor, kind: ColourKind): string {
  return Editor.marks(editor)?.[kind] ?? '';
}

/** Colours the selection (or the next words typed); null is Automatic. */
export function setColour(editor: Editor, kind: ColourKind, hex: string | null): void {
  if (hex) Editor.addMark(editor, kind, hex);
  else Editor.removeMark(editor, kind);
}

export function activeSize(editor: Editor): TextSize {
  return Editor.marks(editor)?.size ?? '';
}

/** Makes the selection (or the next words typed) small, normal ('') or large. */
export function setSize(editor: Editor, size: TextSize): void {
  if (size) Editor.addMark(editor, 'size', size);
  else Editor.removeMark(editor, 'size');
}

const isLine = (n: unknown): n is Extract<Element, { type: 'paragraph' | 'heading' }> => Element.isElement(n) && (n.type === 'paragraph' || n.type === 'heading');

/** The alignment of the line the cursor is in (of the first of the selected lines). */
export function activeAlign(editor: Editor): Align {
  const { selection } = editor;
  if (!selection) return '';
  const [entry] = Editor.nodes(editor, { at: Editor.unhangRange(editor, selection), match: isLine });
  return entry?.[0].align ?? '';
}

/** Aligns the selected lines; '' takes the alignment off. */
export function setAlign(editor: Editor, align: Align): void {
  if (align) Transforms.setNodes(editor, { align }, { match: isLine });
  else Transforms.unsetNodes(editor, 'align', { match: isLine });
}
