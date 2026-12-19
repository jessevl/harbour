/**
 * @file richPicture.ts
 * @description Pictures and horizontal lines in the compose editor's text: each is a block of its own and a void unit (one thing to select, never text inside it). `insertPicture` and `insertRule` put one where the cursor is (a line is split there), `setPictureSize` makes a picture Small, Medium or Full width, `removePicture` takes either out, `pictureKey` makes Backspace and Delete remove a selected one (or the one next to the cursor), `imageFiles` and `otherFiles` sort what a paste, a drop or the file picker brings, and `keepLineAfterPicture` is the normaliser's rule that a picture or line is never the last block (there is always a line to go on writing in). Undo takes a picture back as one step.
 * Used by: richEditor (the normaliser, paste), ComposeEditor, ComposeToolbar, PictureElement.
 */
import { Editor, Element, Node, Path, Point, Range, Transforms } from 'slate';
import type { ImageElement, PictureSize, RichBlock, RuleElement } from '@/lib/richText';

export const isPicture = (n: unknown): n is ImageElement => Element.isElement(n) && n.type === 'image';
const isRule = (n: unknown): n is RuleElement => Element.isElement(n) && n.type === 'rule';

/** A picture or a horizontal line: a block of its own that is one unit, with no text in it. */
export const isVoidBlock = (n: unknown): n is ImageElement | RuleElement => isPicture(n) || isRule(n);

/** The picture files among those a paste, a drop or the picker brought. */
export const imageFiles = (files: readonly File[]): File[] => files.filter((f) => f.type.startsWith('image/'));

/** The files that are not pictures: they become attachments, as before. */
export const otherFiles = (files: readonly File[]): File[] => files.filter((f) => !f.type.startsWith('image/'));

const isLine = (n: unknown): boolean => Element.isElement(n) && (n.type === 'paragraph' || n.type === 'heading');

/** Puts the cursor in the line after the picture at `path`, making that line when there is none. */
function lineAfter(editor: Editor, path: Path): void {
  const next = Path.next(path);
  if (!Node.has(editor, next) || !isLine(Node.get(editor, next))) Transforms.insertNodes(editor, { type: 'paragraph', children: [{ text: '' }] }, { at: next });
  Transforms.select(editor, Editor.start(editor, next));
}

/** Puts a picture where the cursor is: a line is split there with the picture between the halves, and the cursor lands in the line after it. */
export function insertPicture(editor: Editor, pic: { cid: string; alt: string }, size: PictureSize = 'medium'): void {
  insertVoidBlock(editor, { type: 'image', cid: pic.cid, alt: pic.alt, size, children: [{ text: '' }] });
}

/** Puts a horizontal line where the cursor is, the same way. */
export function insertRule(editor: Editor): void {
  insertVoidBlock(editor, { type: 'rule', children: [{ text: '' }] });
}

function insertVoidBlock(editor: Editor, node: RichBlock): void {
  Editor.withoutNormalizing(editor, () => {
    // A picture or a line goes after the chosen words; it never replaces them.
    if (editor.selection && Range.isExpanded(editor.selection)) Transforms.collapse(editor, { edge: 'end' });
    const at = editor.selection?.anchor ?? Editor.end(editor, []);
    const line = Editor.above(editor, { at, match: isLine });
    const top = Editor.above(editor, { at, match: (n) => Element.isElement(n) && Editor.isBlock(editor, n), mode: 'highest' });
    if (line && top && line[1].length === top[1].length) {
      // A line of the text itself, not one inside a list or a quote.
      const linePath = line[1];
      if (Node.string(line[0]) === '') {
        Transforms.insertNodes(editor, node, { at: Path.next(linePath) });
        Transforms.removeNodes(editor, { at: linePath });
        lineAfter(editor, linePath);
        return;
      }
      Transforms.splitNodes(editor, { at, match: isLine, always: true });
      const picture = Path.next(linePath);
      Transforms.insertNodes(editor, node, { at: picture });
      const after = Path.next(picture);
      if (Node.string(Node.get(editor, after)) === '') Transforms.setNodes(editor, { type: 'paragraph' }, { at: after });
      if (Node.string(Node.get(editor, linePath)) === '') {
        Transforms.removeNodes(editor, { at: linePath });
        lineAfter(editor, linePath);
      } else lineAfter(editor, picture);
      return;
    }
    // Inside a list or a quote: after the whole block.
    const picture = top ? Path.next(top[1]) : [editor.children.length];
    Transforms.insertNodes(editor, node, { at: picture });
    lineAfter(editor, picture);
  });
}

export function setPictureSize(editor: Editor, path: Path, size: PictureSize): void {
  Transforms.setNodes(editor, { size }, { at: path });
}

export function removePicture(editor: Editor, path: Path): void {
  Editor.withoutNormalizing(editor, () => {
    Transforms.removeNodes(editor, { at: path });
    if (editor.children.length === 0) Transforms.insertNodes(editor, { type: 'paragraph', children: [{ text: '' }] }, { at: [0] });
    // What took its place (the line after it), else the one before.
    const target = Node.has(editor, path) ? path : Path.previous(path);
    Transforms.select(editor, Editor.start(editor, target));
  });
}

/** The picture or line the cursor is on (selected as one unit), with its path. */
function selectedVoid(editor: Editor): [ImageElement | RuleElement, Path] | null {
  const { selection } = editor;
  if (!selection || !Range.isCollapsed(selection)) return null;
  const entry = Editor.above(editor, { match: isVoidBlock });
  return entry && isVoidBlock(entry[0]) ? [entry[0], entry[1]] : null;
}

/** Backspace and Delete: remove the selected picture, or the one just before (Backspace at the start of a line) or after (Delete at the end of a line) the cursor. True when a picture went. */
export function pictureKey(editor: Editor, event: { key: string; metaKey: boolean; ctrlKey: boolean; altKey: boolean }): boolean {
  if ((event.key !== 'Backspace' && event.key !== 'Delete') || event.metaKey || event.ctrlKey || event.altKey) return false;
  const picked = selectedVoid(editor);
  if (picked) {
    removePicture(editor, picked[1]);
    return true;
  }
  const { selection } = editor;
  if (!selection || !Range.isCollapsed(selection)) return false;
  const line = Editor.above(editor, { match: isLine });
  if (!line) return false;
  const back = event.key === 'Backspace';
  const edge = back ? Editor.start(editor, line[1]) : Editor.end(editor, line[1]);
  if (!Point.equals(selection.anchor, edge)) return false;
  const neighbour = back ? (Path.hasPrevious(line[1]) ? Path.previous(line[1]) : null) : Path.next(line[1]);
  if (!neighbour || !Node.has(editor, neighbour) || !isVoidBlock(Node.get(editor, neighbour))) return false;
  Editor.withoutNormalizing(editor, () => {
    Transforms.removeNodes(editor, { at: neighbour });
    // The line the cursor is on may have moved up by one.
    if (back) Transforms.select(editor, Editor.start(editor, neighbour));
  });
  return true;
}

/** The normaliser's rule: a picture or a line is never the last block, so there is always a line after it. True when it changed something. */
export function keepLineAfterPicture(editor: Editor): boolean {
  const last = editor.children[editor.children.length - 1];
  if (!isVoidBlock(last)) return false;
  Transforms.insertNodes(editor, { type: 'paragraph', children: [{ text: '' }] }, { at: [editor.children.length] });
  return true;
}

/** The index of the `--` line that opens the signature block a picture at top-level index `at` belongs to, or -1 when it is not in a signature. */
function signatureStart(editor: Editor, at: number): number {
  for (let i = at - 1; i >= 0; i--) {
    const node = editor.children[i];
    if (Element.isElement(node) && node.type === 'paragraph' && Node.string(node).trim() === '--') return i;
  }
  return -1;
}

/** Whether the picture at `path` is the one of the signature block (below the `--` line): a mail's own pictures are not. */
export function isSignaturePicture(editor: Editor, path: Path): boolean {
  return path.length === 1 && signatureStart(editor, path[0] ?? 0) >= 0;
}

/**
 * A press on the signature's picture does not take the cursor to the picture (its S, M and L tools would open and typing would go nowhere):
 * the cursor goes to the end of the person's own text, above the signature. True when it was such a press.
 */
export function leaveSignaturePicture(editor: Editor, path: Path): boolean {
  if (!isSignaturePicture(editor, path)) return false;
  const start = signatureStart(editor, path[0] ?? 0);
  Transforms.select(editor, Editor.end(editor, [Math.max(0, start - 1)]));
  return true;
}
