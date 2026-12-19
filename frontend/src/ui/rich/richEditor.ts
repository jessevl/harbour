/**
 * @file richEditor.ts
 * @description The compose editor's behaviour in Slate: links are inline; a paste is read through the compose set (HTML, else plain text; a Slate fragment from elsewhere is never trusted as it is); Enter in an empty list item or quoted line leaves the list or quote (a nested item steps out one level first), and Backspace at its start does the same; "- ", "* ", "1. ", "> " and "## " at the start of a line start a list, a quote or the heading; Enter at the end of the heading starts a paragraph; list items only live in lists, are nested through a depth (never more than one deeper than the item before, at most four levels). The commands the toolbar and the shortcuts share (marks, heading, lists and their indent, quotes, links, clearing formatting, undo and redo, inserting a saved reply), and the shortcuts themselves: `formatKey` (Cmd or Ctrl with B, I, U, K, Z, Shift+Z, Shift+X, Shift+7, 8 and 9, [ and ], \\) and `listTab` (Tab and Shift+Tab inside a list).
 * Used by: ComposeEditor, ComposeToolbar.
 */
import { createEditor, Editor, Element, Node, Path, Point, Range, Text, Transforms, type BaseSelection, type NodeEntry } from 'slate';
import { HistoryEditor, withHistory } from 'slate-history';
import { ReactEditor, withReact } from 'slate-react';
import { bodyOf, nodesOfBody, nodesOfHtml, nodesOfText } from '@/lib/richOut';
import { keepLineAfterPicture } from './richPicture';
import { composeHref, MAX_LIST_LEVELS, type LinkElement, type RichBlock, type ListElement, type ListItemElement, type RichElement } from '@/lib/richText';

export type MarkKind = 'bold' | 'italic' | 'underline' | 'strike';
export type BlockKind = 'heading' | 'bulleted-list' | 'numbered-list' | 'quote';

const MARKS: MarkKind[] = ['bold', 'italic', 'underline', 'strike'];
/** Everything clearing the formatting takes off the text: the marks, the colour, the highlight and the size. */
const ALL_MARKS = [...MARKS, 'color', 'bg', 'size'] as const;

const isList = (n: unknown): n is ListElement => Element.isElement(n) && (n.type === 'bulleted-list' || n.type === 'numbered-list');
const isType = (type: RichElement['type']) => (n: unknown): boolean => Element.isElement(n) && n.type === type;

export function isMarkActive(editor: Editor, mark: MarkKind): boolean {
  return Editor.marks(editor)?.[mark] === true;
}

export function toggleMark(editor: Editor, mark: MarkKind): void {
  if (isMarkActive(editor, mark)) Editor.removeMark(editor, mark);
  else Editor.addMark(editor, mark, true);
}

export function isBlockActive(editor: Editor, kind: BlockKind): boolean {
  const { selection } = editor;
  if (!selection) return false;
  const [match] = Editor.nodes(editor, { at: Editor.unhangRange(editor, selection), match: isType(kind) });
  return match !== undefined;
}

/** Makes the selected lines the heading, or lines again when they already are one (lists and quotes are left as they are). */
export function toggleHeading(editor: Editor): void {
  const active = isBlockActive(editor, 'heading');
  Transforms.setNodes(editor, { type: active ? 'paragraph' : 'heading' }, { match: (n) => isType('paragraph')(n) || isType('heading')(n) });
}

/** Takes the marks, colours, size, alignment and links off the selection (or off what is typed next), and the heading off its lines. */
export function clearFormatting(editor: Editor): void {
  Editor.withoutNormalizing(editor, () => {
    const { selection } = editor;
    if (selection && Range.isExpanded(selection)) Transforms.unsetNodes(editor, [...ALL_MARKS], { match: Text.isText, split: true });
    else for (const mark of ALL_MARKS) Editor.removeMark(editor, mark);
    Transforms.unwrapNodes(editor, { match: isType('link'), split: true });
    Transforms.setNodes(editor, { type: 'paragraph' }, { match: isType('heading') });
    Transforms.unsetNodes(editor, 'align', { match: (n) => Element.isElement(n) && (n.type === 'paragraph' || n.type === 'heading') });
  });
}

/** Undo and Redo, when the editor keeps a history. */
export function undo(editor: Editor): void {
  if (HistoryEditor.isHistoryEditor(editor)) editor.undo();
}

export function redo(editor: Editor): void {
  if (HistoryEditor.isHistoryEditor(editor)) editor.redo();
}

export function canUndo(editor: Editor): boolean {
  return HistoryEditor.isHistoryEditor(editor) && editor.history.undos.length > 0;
}

export function canRedo(editor: Editor): boolean {
  return HistoryEditor.isHistoryEditor(editor) && editor.history.redos.length > 0;
}

const depthOf = (item: ListItemElement): number => item.depth ?? 0;

/** The list items the selection touches, with the item before each in its list. */
function selectedItems(editor: Editor): Array<{ item: ListItemElement; path: Path; before: ListItemElement | null }> {
  const { selection } = editor;
  if (!selection) return [];
  const out: Array<{ item: ListItemElement; path: Path; before: ListItemElement | null }> = [];
  for (const [node, path] of Editor.nodes(editor, { at: Editor.unhangRange(editor, selection), match: isType('list-item') })) {
    if (!Element.isElement(node) || node.type !== 'list-item') continue;
    const last = path[path.length - 1] ?? 0;
    const prev = last > 0 && Node.has(editor, Path.previous(path)) ? Node.get(editor, Path.previous(path)) : null;
    out.push({ item: node, path, before: Element.isElement(prev) && prev.type === 'list-item' ? prev : null });
  }
  return out;
}

/** Whether Indent more (1) or Indent less (-1) would move an item: more only under an item at the same depth or deeper, less only from depth 1. */
export function canIndent(editor: Editor, by: 1 | -1): boolean {
  return selectedItems(editor).some(({ item, before }) => (by === 1 ? before !== null && depthOf(item) < MAX_LIST_LEVELS - 1 && depthOf(item) <= depthOf(before) : depthOf(item) > 0));
}

/** Moves the selected list items one level in or out; false when none would move. */
export function indentItems(editor: Editor, by: 1 | -1): boolean {
  if (!canIndent(editor, by)) return false;
  Editor.withoutNormalizing(editor, () => {
    for (const { item, path } of selectedItems(editor)) Transforms.setNodes(editor, { depth: Math.max(0, Math.min(depthOf(item) + by, MAX_LIST_LEVELS - 1)) }, { at: path });
  });
  return true;
}

/** Turns the selected lines into a list of the kind, or back into lines when they already are one. */
export function toggleList(editor: Editor, kind: 'bulleted-list' | 'numbered-list'): void {
  const active = isBlockActive(editor, kind);
  Editor.withoutNormalizing(editor, () => {
    Transforms.unwrapNodes(editor, { match: isList, split: true });
    Transforms.setNodes(editor, { type: active ? 'paragraph' : 'list-item' }, { match: (n) => isType('paragraph')(n) || isType('heading')(n) || isType('list-item')(n) });
    if (!active) Transforms.wrapNodes(editor, { type: kind, children: [] }, { match: isType('list-item') });
  });
}

/** Quotes the selected lines, or takes the innermost quote around them away. */
export function toggleQuote(editor: Editor): void {
  if (isBlockActive(editor, 'quote')) Transforms.unwrapNodes(editor, { match: isType('quote'), split: true });
  else Transforms.wrapNodes(editor, { type: 'quote', children: [] }, { match: (n) => isType('paragraph')(n) || isList(n) });
}

export function activeLink(editor: Editor): LinkElement | null {
  const [entry] = Editor.nodes(editor, { match: isType('link') });
  const node = entry?.[0];
  return Element.isElement(node) && node.type === 'link' ? node : null;
}

/** What a person types as a link's address, as one a mail may carry: a bare domain gets https, an address mailto. */
export function linkAddress(typed: string): string {
  const t = typed.trim();
  if (t === '') return '';
  if (/^[^\s@/:]+@[^\s@/:]+\.[^\s@/:]+$/.test(t)) return composeHref(`mailto:${t}`);
  if (!/^[a-zA-Z][a-zA-Z0-9+.-]*:/.test(t)) return composeHref(`https://${t}`);
  return composeHref(t);
}

/** Links the selection (or inserts the address as its own words); false when the address is not one a mail may carry. */
export function setLink(editor: Editor, typed: string): boolean {
  const url = linkAddress(typed);
  if (!url) return false;
  if (activeLink(editor)) Transforms.unwrapNodes(editor, { match: isType('link') });
  const { selection } = editor;
  if (!selection || Range.isCollapsed(selection)) {
    const words = url.replace(/^mailto:/, '');
    Transforms.insertNodes(editor, { type: 'link', url, children: [{ text: words }] });
  } else {
    Transforms.wrapNodes(editor, { type: 'link', url, children: [] }, { split: true });
    Transforms.collapse(editor, { edge: 'end' });
  }
  return true;
}

/** The selection as the page shows it: Slate takes the browser's selection over a moment later, so a shortcut right after Shift+arrows reads the page's own. */
export function liveSelection(editor: Editor): BaseSelection {
  const dom = typeof window === 'undefined' ? null : window.getSelection();
  try {
    if (dom && dom.rangeCount > 0 && dom.anchorNode && ReactEditor.hasDOMNode(editor, dom.anchorNode)) {
      const range = ReactEditor.toSlateRange(editor, dom, { exactMatch: false, suppressThrow: true });
      if (range) return range;
    }
  } catch {
    // The editor is not on the page (yet): its own selection is all there is.
  }
  return editor.selection;
}

/** Makes the editor's selection the page's: for a button pressed right after the selection moved by keys, before Slate has caught up. */
export function syncSelection(editor: Editor): void {
  const live = liveSelection(editor);
  if (live && !(editor.selection && Range.equals(live, editor.selection))) Transforms.select(editor, live);
}

export function removeLink(editor: Editor): void {
  Transforms.unwrapNodes(editor, { match: isType('link') });
}

/** The lowest block around a collapsed selection. */
function blockAbove(editor: Editor): NodeEntry<Element> | undefined {
  const { selection } = editor;
  if (!selection || !Range.isCollapsed(selection)) return undefined;
  return Editor.above(editor, { match: (n) => Element.isElement(n) && Editor.isBlock(editor, n) });
}

/** Leaves a list item or a quoted line: a nested item steps out one level, an item becomes a line, a quoted line moves out of its quote. True when it did. */
function leave(editor: Editor, node: Element, path: Path): boolean {
  if (node.type === 'list-item') {
    if (depthOf(node) > 0) {
      Transforms.setNodes(editor, { depth: depthOf(node) - 1 }, { at: path });
      return true;
    }
    Editor.withoutNormalizing(editor, () => {
      Transforms.unwrapNodes(editor, { at: path, match: isList, split: true });
      Transforms.setNodes(editor, { type: 'paragraph' }, { match: isType('list-item') });
    });
    return true;
  }
  if (node.type === 'paragraph' && path.length > 1 && isType('quote')(Node.parent(editor, path))) {
    Transforms.liftNodes(editor, { at: path });
    return true;
  }
  return false;
}

const STARTS: Record<string, BlockKind> = { '-': 'bulleted-list', '*': 'bulleted-list', '1.': 'numbered-list', '1)': 'numbered-list', '>': 'quote', '##': 'heading' };

/** Gives the editor the compose set's behaviour. */
/** Inserts rich text (a saved reply's HTML) where the cursor is, or at the end when there is none, read through the compose set as a paste is. */
export function insertRich(editor: Editor, html: string): void {
  if (!editor.selection) Transforms.select(editor, Editor.end(editor, []));
  Transforms.insertFragment(editor, nodesOfHtml(html));
}

/** What the editor does with the files a paste or a drop brings (the compose view makes pictures of the pictures and attachments of the rest); none when the editor has no draft to hold them. */
const sinks = new WeakMap<Editor, (files: File[]) => void>();

/** Sets (or, with null, takes away) what an editor does with the files a paste or a drop brings. */
export function setFileSink(editor: Editor, sink: ((files: File[]) => void) | null): void {
  if (sink) sinks.set(editor, sink);
  else sinks.delete(editor);
}

export function withRich<T extends Editor & ReactEditor>(editor: T): T {
  const { isInline, isVoid, insertData, insertBreak, deleteBackward, insertText, normalizeNode } = editor;

  editor.isInline = (el) => el.type === 'link' || isInline(el);
  editor.isVoid = (el) => el.type === 'image' || el.type === 'rule' || isVoid(el);

  editor.insertData = (data) => {
    const html = data.getData('text/html');
    const text = data.getData('text/plain');
    const brought = Array.from(data.files ?? []);
    // A screenshot or a dropped file brings files and no words; a picture copied from a page brings HTML that is only the picture. Words win when there are some.
    if (brought.length > 0 && sinks.has(editor) && bodyOf(nodesOfHtml(html).filter(isBlock)).text.trim() === '' && text.trim() === '') sinks.get(editor)?.(brought);
    else if (html.trim() !== '') Transforms.insertFragment(editor, nodesOfHtml(html));
    else if (text !== '') Transforms.insertFragment(editor, nodesOfText(text));
    else insertData(data);
  };

  editor.insertBreak = () => {
    const entry = blockAbove(editor);
    if (entry && Editor.isEmpty(editor, entry[0]) && leave(editor, entry[0], entry[1])) return;
    const { selection } = editor;
    if (entry && entry[0].type === 'heading' && selection) {
      // An empty heading is a line again; after the end of one, the next line is a paragraph.
      if (Editor.isEmpty(editor, entry[0])) Transforms.setNodes(editor, { type: 'paragraph' }, { at: entry[1] });
      else if (Point.equals(selection.anchor, Editor.end(editor, entry[1]))) Transforms.insertNodes(editor, { type: 'paragraph', children: [{ text: '' }] }, { at: Path.next(entry[1]), select: true });
      else insertBreak();
      return;
    }
    insertBreak();
  };

  editor.deleteBackward = (unit) => {
    const entry = blockAbove(editor);
    const { selection } = editor;
    if (entry && selection && Point.equals(selection.anchor, Editor.start(editor, entry[1]))) {
      const [node, path] = entry;
      // A list item always becomes a line; a quoted line leaves its quote only when it is the quote's first.
      if ((node.type === 'list-item' || path[path.length - 1] === 0) && leave(editor, node, path)) return;
    }
    deleteBackward(unit);
  };

  editor.insertText = (text) => {
    const entry = blockAbove(editor);
    const { selection } = editor;
    if (text === ' ' && entry && selection && entry[0].type === 'paragraph') {
      const range = { anchor: Editor.start(editor, entry[1]), focus: selection.anchor };
      const kind = STARTS[Editor.string(editor, range)];
      if (kind) {
        Transforms.delete(editor, { at: range });
        if (kind === 'quote') toggleQuote(editor);
        else if (kind === 'heading') toggleHeading(editor);
        else toggleList(editor, kind);
        return;
      }
    }
    insertText(text);
  };

  editor.normalizeNode = (entry) => {
    const [node, path] = entry;
    if (path.length === 0 && keepLineAfterPicture(editor)) return;
    if (Element.isElement(node) && node.type === 'list-item' && !isList(Node.parent(editor, path))) {
      Transforms.setNodes(editor, { type: 'paragraph' }, { at: path });
      return;
    }
    if (Element.isElement(node) && node.type !== 'list-item' && 'depth' in node) {
      Transforms.unsetNodes(editor, 'depth', { at: path });
      return;
    }
    if (isList(node)) {
      let before = -1;
      for (const [child, at] of Node.children(editor, path)) {
        if (Element.isElement(child) && child.type !== 'list-item') {
          if (child.type === 'paragraph' || child.type === 'heading') Transforms.setNodes(editor, { type: 'list-item' }, { at });
          else Transforms.unwrapNodes(editor, { at });
          return;
        }
        if (Element.isElement(child) && child.type === 'list-item') {
          // An item is at most one level deeper than the one before it, and the first is not nested.
          const allowed = Math.min(before + 1, MAX_LIST_LEVELS - 1);
          if (depthOf(child) > allowed) {
            if (allowed === 0) Transforms.unsetNodes(editor, 'depth', { at });
            else Transforms.setNodes(editor, { depth: allowed }, { at });
            return;
          }
          before = depthOf(child);
        }
      }
    }
    normalizeNode(entry);
  };

  return editor;
}

/** Tab and Shift+Tab inside a list move the item in and out; anywhere else (or when the item cannot move) they are left to the page, so focus is never trapped. True when the key was used. */
export function listTab(editor: Editor, event: { key: string; shiftKey: boolean; metaKey: boolean; ctrlKey: boolean; altKey: boolean }): boolean {
  if (event.key !== 'Tab' || event.metaKey || event.ctrlKey || event.altKey) return false;
  return indentItems(editor, event.shiftKey ? -1 : 1);
}

/** The shortcuts the toolbar shows. True when the key was one. */
export function formatKey(editor: Editor, event: { key: string; code: string; metaKey: boolean; ctrlKey: boolean; shiftKey: boolean; altKey: boolean }, openLink: () => void): boolean {
  if (!(event.metaKey || event.ctrlKey) || event.altKey) return false;
  const key = event.key.toLowerCase();
  if (key === 'z') {
    if (event.shiftKey) redo(editor);
    else undo(editor);
    return true;
  }
  if (key === 'y' && !event.shiftKey && !event.metaKey) {
    redo(editor);
    return true;
  }
  const letter = !event.shiftKey ? ['b', 'i', 'u', 'k'].includes(key) : key === 'x';
  const symbol = event.shiftKey ? ['Digit7', 'Digit8', 'Digit9'].includes(event.code) : ['BracketLeft', 'BracketRight', 'Backslash'].includes(event.code);
  if (!letter && !symbol) return false;
  const live = liveSelection(editor);
  if (live && !(editor.selection && Range.equals(live, editor.selection))) Transforms.select(editor, live);
  if (event.shiftKey) {
    if (key === 'x') toggleMark(editor, 'strike');
    else if (event.code === 'Digit8') toggleList(editor, 'bulleted-list');
    else if (event.code === 'Digit7') toggleList(editor, 'numbered-list');
    else toggleQuote(editor);
  } else if (symbol) {
    if (event.code === 'Backslash') clearFormatting(editor);
    else if (selectedItems(editor).length === 0) return false;
    else indentItems(editor, event.code === 'BracketRight' ? 1 : -1);
  } else if (key === 'b') toggleMark(editor, 'bold');
  else if (key === 'i') toggleMark(editor, 'italic');
  else if (key === 'u') toggleMark(editor, 'underline');
  else openLink();
  return true;
}

export const isBlock = (n: unknown): n is RichBlock => typeof n === 'object' && n !== null && 'type' in n && (n.type === 'paragraph' || n.type === 'heading' || n.type === 'bulleted-list' || n.type === 'numbered-list' || n.type === 'quote' || n.type === 'image' || n.type === 'rule');

/**
 * Types a few dozen characters into an editor that is not on screen, so the code a key goes through (Slate's transforms, the normaliser, the HTML out) has been run before the first key of a mail: the first keys of a mail otherwise cost two or three times the later ones, on a phone more than 100 ms each. The idle preloader calls it once the compose chunk is in. No DOM, no draft, no store: nothing it does is seen, and a failure is swallowed.
 */
export function warmEditor(): void {
  try {
    const editor = withRich(withHistory(withReact(createEditor())));
    editor.children = nodesOfBody({ text: '', html: '' });
    Transforms.select(editor, Editor.start(editor, []));
    for (let i = 0; i < 40; i++) {
      Editor.insertText(editor, i % 7 === 6 ? ' ' : 'a');
      bodyOf(editor.children.filter(isBlock));
    }
  } catch {
    // Warming is a courtesy.
  }
}
