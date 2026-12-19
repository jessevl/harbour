/**
 * @file ComposeToolbar.test.tsx
 * @description The compose toolbar and the editor's behaviour on a Slate editor of the compose set: the groups in order with Undo and Redo first; Bold, Italic, Underline, Strikethrough, the heading, the lists and Quote act on the selection and show whether they are on; Indent only inside a list, and lists nest four levels; Clear formatting; Link opens the form, links the selection and refuses an unsafe address; the shortcuts (Cmd or Ctrl with B, I, U, K, Z, Shift+Z, Shift+X, [, ], \ and with Shift 7, 8, 9; Tab only inside a list); "- " and "## " at the start of a line, Enter on an empty item leaves its list one level at a time; a paste of HTML keeps the set and drops the rest, a paste of text reads its lists.
 */
import { act, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { createEditor, Editor, Transforms, type Descendant } from 'slate';
import { withHistory } from 'slate-history';
import { ReactEditor, Slate, withReact } from 'slate-react';
import { bodyOf } from '@/lib/richOut';
import type { RichBlock } from '@/lib/richText';
import { ComposeToolbar } from './ComposeToolbar';
import { formatKey, listTab, withRich } from '@/ui/rich/richEditor';

vi.mock('@frameer/components', () => ({ ChromeIcon: () => null }));

const blocks = (editor: Editor): RichBlock[] => editor.children.filter((n): n is RichBlock => 'type' in n && n.type !== 'link' && n.type !== 'list-item');
const html = (editor: Editor): string => bodyOf(blocks(editor)).html;

function editorWith(value: Descendant[]): Editor {
  const editor = withRich(withHistory(withReact(createEditor())));
  editor.children = value;
  Editor.normalize(editor, { force: true });
  return editor;
}

const para = (text: string): Descendant => ({ type: 'paragraph', children: [{ text }] });

function mount(editor: Editor, linking = false, onLinking = vi.fn()) {
  render(
    <Slate editor={editor} initialValue={editor.children}>
      <ComposeToolbar linking={linking} onLinking={onLinking} />
    </Slate>,
  );
  return onLinking;
}

/** Selects the words in the first line. */
function selectWords(editor: Editor, from: number, to: number, path = [0, 0]): void {
  Transforms.select(editor, { anchor: { path, offset: from }, focus: { path, offset: to } });
}

describe('ComposeToolbar above the keyboard', () => {
  const setViewport = (height: number) => {
    Object.defineProperty(window, 'visualViewport', { configurable: true, value: Object.assign(new EventTarget(), { height, offsetTop: 0 }) });
    Object.defineProperty(window, 'innerHeight', { configurable: true, value: 800 });
  };

  it('is docked at the top of the keyboard while the text has focus and a keyboard is up', () => {
    setViewport(500);
    vi.spyOn(ReactEditor, 'isFocused').mockReturnValue(true);
    mount(editorWith([para('Hello')]));
    const dock = screen.getByTestId('compose-toolbar-dock');
    expect(dock).toHaveAttribute('data-docked', 'true');
    expect(dock).toHaveStyle({ bottom: '300px' });
    vi.restoreAllMocks();
  });

  it('stays in the page with no keyboard', () => {
    setViewport(800);
    vi.spyOn(ReactEditor, 'isFocused').mockReturnValue(true);
    mount(editorWith([para('Hello')]));
    expect(screen.getByTestId('compose-toolbar-dock')).toHaveAttribute('data-docked', 'false');
    vi.restoreAllMocks();
  });
});

describe('ComposeToolbar', () => {
  it('has a labelled button for each kind of formatting', () => {
    mount(editorWith([para('Hello')]));
    const bar = screen.getByRole('toolbar', { name: 'Formatting' });
    const names = Array.from(bar.querySelectorAll('button')).map((b) => b.getAttribute('aria-label'));
    expect(names).toEqual(['Undo', 'Redo', 'Bold', 'Italic', 'Underline', 'Strikethrough', 'Text colour and highlight', 'Text size and alignment', 'Heading', 'Bulleted list', 'Numbered list', 'Indent less', 'Indent more', 'Quote', 'Link', 'Horizontal line', 'Clear formatting']);
    expect(bar.querySelectorAll('[aria-hidden="true"].w-px')).toHaveLength(6);
    expect(screen.getByRole('button', { name: 'Strikethrough' })).toHaveAttribute('title', expect.stringContaining('Shift+X)'));
  });

  it('makes the selection bold and italic, and says so', async () => {
    const editor = editorWith([para('Hello world')]);
    mount(editor);
    act(() => selectWords(editor, 6, 11));
    fireEvent.mouseDown(screen.getByRole('button', { name: 'Bold' }));
    fireEvent.mouseDown(screen.getByRole('button', { name: 'Italic' }));
    expect(html(editor)).toBe('<p>Hello <strong><em>world</em></strong></p>');
    await waitFor(() => expect(screen.getByRole('button', { name: 'Bold' })).toHaveAttribute('aria-pressed', 'true'));
    fireEvent.mouseDown(screen.getByRole('button', { name: 'Bold' }));
    expect(html(editor)).toBe('<p>Hello <em>world</em></p>');
  });

  it('turns lines into a bulleted list, a numbered list and a quote, and back', async () => {
    const editor = editorWith([para('Bread'), para('Milk')]);
    mount(editor);
    act(() => Transforms.select(editor, { anchor: { path: [0, 0], offset: 0 }, focus: { path: [1, 0], offset: 4 } }));
    fireEvent.mouseDown(screen.getByRole('button', { name: 'Bulleted list' }));
    expect(html(editor)).toBe('<ul><li>Bread</li><li>Milk</li></ul>');
    await waitFor(() => expect(screen.getByRole('button', { name: 'Bulleted list' })).toHaveAttribute('aria-pressed', 'true'));
    fireEvent.mouseDown(screen.getByRole('button', { name: 'Numbered list' }));
    expect(html(editor)).toBe('<ol><li>Bread</li><li>Milk</li></ol>');
    fireEvent.mouseDown(screen.getByRole('button', { name: 'Numbered list' }));
    expect(html(editor)).toBe('<p>Bread</p><p>Milk</p>');
    fireEvent.mouseDown(screen.getByRole('button', { name: 'Quote' }));
    expect(html(editor)).toBe('<blockquote><p>Bread</p><p>Milk</p></blockquote>');
    fireEvent.mouseDown(screen.getByRole('button', { name: 'Quote' }));
    expect(html(editor)).toBe('<p>Bread</p><p>Milk</p>');
  });

  it('opens the link form, links the selection, and refuses an address a mail may not carry', () => {
    const editor = editorWith([para('See the plan')]);
    const onLinking = mount(editor);
    fireEvent.mouseDown(screen.getByRole('button', { name: 'Link' }));
    expect(onLinking).toHaveBeenCalledWith(true);

    const linking = editorWith([para('See the plan')]);
    act(() => selectWords(linking, 4, 12));
    const closed = vi.fn();
    render(
      <Slate editor={linking} initialValue={linking.children}>
        <ComposeToolbar linking onLinking={closed} />
      </Slate>,
    );
    const input = screen.getAllByLabelText('Link to').at(-1);
    if (!input) throw new Error('no link field');
    fireEvent.change(input, { target: { value: 'javascript:alert(1)' } });
    fireEvent.click(screen.getAllByRole('button', { name: 'Add link' }).at(-1) ?? input);
    expect(screen.getByRole('alert')).toHaveTextContent('not a web or mail address');
    expect(html(linking)).toBe('<p>See the plan</p>');
    fireEvent.change(input, { target: { value: 'example.org/plan' } });
    fireEvent.click(screen.getAllByRole('button', { name: 'Add link' }).at(-1) ?? input);
    expect(html(linking)).toBe('<p>See <a href="https://example.org/plan">the plan</a></p>');
    expect(closed).toHaveBeenCalledWith(false);
  });
});

describe('the editor', () => {
  const key = (k: string, extra: Partial<{ code: string; shiftKey: boolean; metaKey: boolean }> = {}) => ({ key: k, code: extra.code ?? '', metaKey: extra.metaKey ?? false, ctrlKey: !extra.metaKey, shiftKey: extra.shiftKey ?? false, altKey: false });

  it('knows the shortcuts', () => {
    const editor = editorWith([para('Hello world')]);
    selectWords(editor, 0, 5);
    const openLink = vi.fn();
    expect(formatKey(editor, key('b'), openLink)).toBe(true);
    expect(formatKey(editor, key('i', { metaKey: true }), openLink)).toBe(true);
    expect(html(editor)).toBe('<p><strong><em>Hello</em></strong> world</p>');
    expect(formatKey(editor, key('k'), openLink)).toBe(true);
    expect(openLink).toHaveBeenCalled();
    expect(formatKey(editor, key('*', { code: 'Digit8', shiftKey: true }), openLink)).toBe(true);
    expect(html(editor)).toContain('<ul><li>');
    expect(formatKey(editor, key('&', { code: 'Digit7', shiftKey: true }), openLink)).toBe(true);
    expect(html(editor)).toContain('<ol><li>');
    expect(formatKey(editor, key('(', { code: 'Digit9', shiftKey: true }), openLink)).toBe(true);
    expect(html(editor)).toContain('<blockquote><ol>');
    expect(formatKey(editor, { ...key('b'), ctrlKey: false }, openLink)).toBe(false);
  });

  it('starts a list from "- " and leaves it with Enter on an empty item', () => {
    const editor = editorWith([para('')]);
    Transforms.select(editor, Editor.start(editor, []));
    editor.insertText('-');
    editor.insertText(' ');
    editor.insertText('Bread');
    editor.insertBreak();
    expect(html(editor)).toBe('<ul><li>Bread</li><li><br></li></ul>');
    editor.insertBreak();
    editor.insertText('Thanks');
    expect(html(editor)).toBe('<ul><li>Bread</li></ul><p>Thanks</p>');
  });

  it('reads a paste through the compose set', () => {
    const editor = editorWith([para('')]);
    Transforms.select(editor, Editor.start(editor, []));
    const data = (types: Record<string, string>) => ({ getData: (t: string) => types[t] ?? '' }) as unknown as DataTransfer;
    editor.insertData(data({ 'text/html': '<p style="color:red">A <b>bold</b> <a href="javascript:x()">trap</a><script>steal()</script></p><ul><li>one</li></ul>', 'text/plain': 'ignored' }));
    // The colour stays (it is part of the compose set); the script and the unsafe link do not.
    expect(html(editor)).toBe('<p><span style="color:#ff0000">A </span><strong><span style="color:#ff0000">bold</span></strong><span style="color:#ff0000"> trap</span></p><ul><li>one</li></ul>');

    const plain = editorWith([para('')]);
    Transforms.select(plain, Editor.start(plain, []));
    plain.insertData(data({ 'text/plain': 'Bring:\n- boots\n- a coat' }));
    expect(html(plain)).toBe('<p>Bring:</p><ul><li>boots</li><li>a coat</li></ul>');
  });
});

describe('the formats', () => {
  const key = (k: string, extra: Partial<{ code: string; shiftKey: boolean; metaKey: boolean }> = {}) => ({ key: k, code: extra.code ?? '', metaKey: extra.metaKey ?? false, ctrlKey: !extra.metaKey, shiftKey: extra.shiftKey ?? false, altKey: false });
  const tab = (shiftKey = false) => ({ key: 'Tab', shiftKey, metaKey: false, ctrlKey: false, altKey: false });
  const none = vi.fn();
  /** Lets Slate flush its change, so the next edit is a step of its own in the history. */
  const flush = () => act(async () => {});

  it('underlines and strikes through the selection, and says so', async () => {
    const editor = editorWith([para('Hello world')]);
    mount(editor);
    act(() => selectWords(editor, 6, 11));
    fireEvent.mouseDown(screen.getByRole('button', { name: 'Underline' }));
    fireEvent.mouseDown(screen.getByRole('button', { name: 'Strikethrough' }));
    expect(html(editor)).toBe('<p>Hello <u><s>world</s></u></p>');
    await waitFor(() => expect(screen.getByRole('button', { name: 'Underline' })).toHaveAttribute('aria-pressed', 'true'));
    expect(screen.getByRole('button', { name: 'Strikethrough' })).toHaveAttribute('aria-pressed', 'true');
    expect(bodyOf(blocks(editor)).text).toBe('Hello world');
  });

  it('makes the heading from the button and from "## ", and the line after it is a paragraph', async () => {
    const editor = editorWith([para('Plans')]);
    mount(editor);
    act(() => selectWords(editor, 0, 0));
    fireEvent.mouseDown(screen.getByRole('button', { name: 'Heading' }));
    expect(html(editor)).toBe('<h3>Plans</h3>');
    await waitFor(() => expect(screen.getByRole('button', { name: 'Heading' })).toHaveAttribute('aria-pressed', 'true'));
    Transforms.select(editor, Editor.end(editor, []));
    editor.insertBreak();
    editor.insertText('Body');
    expect(html(editor)).toBe('<h3>Plans</h3><p>Body</p>');

    const typed = editorWith([para('')]);
    Transforms.select(typed, Editor.start(typed, []));
    for (const ch of ['#', '#', ' ']) typed.insertText(ch);
    typed.insertText('Title');
    expect(html(typed)).toBe('<h3>Title</h3>');
  });

  it('leaves Tab to the page outside a list, and the first item of a list cannot move', () => {
    const editor = editorWith([para('Hello')]);
    selectWords(editor, 0, 0);
    expect(listTab(editor, tab())).toBe(false);
    formatKey(editor, key('*', { code: 'Digit8', shiftKey: true }), none);
    expect(html(editor)).toBe('<ul><li>Hello</li></ul>');
    expect(listTab(editor, tab())).toBe(false);
    expect(listTab(editor, tab(true))).toBe(false);
    expect(listTab(editor, { ...tab(), ctrlKey: true })).toBe(false);
  });

  it('nests a list four levels, one level under the item before, and steps back out with Shift+Tab and Enter', () => {
    const editor = editorWith([{ type: 'bulleted-list', children: ['a', 'b', 'c', 'd', 'e'].map((text) => ({ type: 'list-item', children: [{ text }] })) }]);
    const at = (i: number) => Transforms.select(editor, Editor.start(editor, [0, i]));
    for (const i of [1, 2, 3, 4]) {
      at(i);
      for (let n = 0; n < 6 && listTab(editor, tab()); n++);
    }
    expect(html(editor)).toBe('<ul><li>a<ul><li>b<ul><li>c<ul><li>d</li><li>e</li></ul></li></ul></li></ul></li></ul>');
    at(4);
    expect(listTab(editor, tab(true))).toBe(true);
    expect(html(editor)).toBe('<ul><li>a<ul><li>b<ul><li>c<ul><li>d</li></ul></li><li>e</li></ul></li></ul></li></ul>');
    // Enter on an empty nested item steps out a level at a time, and on an empty top item it leaves the list.
    Transforms.select(editor, Editor.end(editor, [0, 4]));
    for (let n = 0; n < 4; n++) editor.insertBreak();
    expect(html(editor).endsWith('</ul><p><br></p>')).toBe(true);
    expect(html(editor)).toContain('<li>e</li></ul></li></ul></li></ul><p><br></p>');
  });

  it('keeps a nested list of the other kind through the editor', () => {
    const nodes = [
      { type: 'numbered-list' as const, children: [{ type: 'list-item' as const, children: [{ text: 'One' }] }, { type: 'list-item' as const, depth: 1, list: 'bulleted-list' as const, children: [{ text: 'x' }] }] },
    ];
    expect(bodyOf(nodes)).toEqual({ html: '<ol><li>One<ul><li>x</li></ul></li></ol>', text: '1. One\n  - x' });
  });

  it('disables Indent outside a list, and Undo and Redo until there is something to undo', async () => {
    const editor = editorWith([para('Hello')]);
    mount(editor);
    for (const name of ['Indent more', 'Indent less', 'Undo', 'Redo']) expect(screen.getByRole('button', { name })).toBeDisabled();
    act(() => selectWords(editor, 0, 5));
    fireEvent.mouseDown(screen.getByRole('button', { name: 'Bold' }));
    await waitFor(() => expect(screen.getByRole('button', { name: 'Undo' })).toBeEnabled());
    fireEvent.mouseDown(screen.getByRole('button', { name: 'Undo' }));
    expect(html(editor)).toBe('<p>Hello</p>');
    await waitFor(() => expect(screen.getByRole('button', { name: 'Redo' })).toBeEnabled());
    fireEvent.mouseDown(screen.getByRole('button', { name: 'Redo' }));
    expect(html(editor)).toBe('<p><strong>Hello</strong></p>');
  });

  it('knows the shortcuts of the new formats', async () => {
    const editor = editorWith([para('Hello world')]);
    selectWords(editor, 0, 5);
    expect(formatKey(editor, key('u'), none)).toBe(true);
    expect(formatKey(editor, key('X', { shiftKey: true }), none)).toBe(true);
    expect(html(editor)).toBe('<p><u><s>Hello</s></u> world</p>');
    await flush();
    expect(formatKey(editor, key('\\', { code: 'Backslash' }), none)).toBe(true);
    expect(html(editor)).toBe('<p>Hello world</p>');
    await flush();
    expect(formatKey(editor, key('z'), none)).toBe(true);
    expect(html(editor)).toBe('<p><u><s>Hello</s></u> world</p>');
    expect(formatKey(editor, key('Z', { shiftKey: true }), none)).toBe(true);
    expect(html(editor)).toBe('<p>Hello world</p>');
    // Brackets are left to the page outside a list, and a key without Cmd or Ctrl is not a shortcut.
    expect(formatKey(editor, key(']', { code: 'BracketRight' }), none)).toBe(false);
    expect(formatKey(editor, { ...key('x', { shiftKey: true }), ctrlKey: false }, none)).toBe(false);
  });

  it('clears marks, links and the heading, and keeps the words', () => {
    const editor = editorWith([{ type: 'heading', children: [{ text: 'Big ', bold: true }, { type: 'link', url: 'https://example.org/', children: [{ text: 'plan', underline: true }] }, { text: '' }] }]);
    expect(html(editor)).toBe('<h3><strong>Big </strong><a href="https://example.org/"><u>plan</u></a></h3>');
    mount(editor);
    act(() => Transforms.select(editor, { anchor: Editor.start(editor, []), focus: Editor.end(editor, []) }));
    fireEvent.mouseDown(screen.getByRole('button', { name: 'Clear formatting' }));
    expect(html(editor)).toBe('<p>Big plan</p>');
  });
});

describe('ComposeToolbar in a narrow row (a phone, the inline reply)', () => {
  it('is one row without dividers: the common tools, saved replies and "More formatting" for the rest', async () => {
    vi.stubGlobal('ResizeObserver', class { observe() { /* the first read below is enough */ } disconnect() { /* nothing watched */ } });
    vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockReturnValue(356);
    const editor = editorWith([para('Hello')]);
    render(
      <Slate editor={editor} initialValue={editor.children}>
        <ComposeToolbar linking={false} onLinking={vi.fn()} savedReplies />
      </Slate>,
    );
    const bar = await screen.findByTestId('compose-toolbar');
    await waitFor(() => expect(bar).toHaveAttribute('data-narrow', 'true'));
    expect(bar.className).not.toContain('flex-wrap');
    expect(bar.querySelectorAll('span.w-px')).toHaveLength(0);
    for (const name of ['Bold', 'Italic', 'Bulleted list', 'Link', 'More formatting']) expect(screen.getByRole('button', { name })).toBeInTheDocument();
    for (const name of ['Undo', 'Underline', 'Insert picture', 'Quote']) expect(screen.queryByRole('button', { name })).toBeNull();
    // At most five tools and one More button on the row; colour and size are in More.
    expect(within(bar).getAllByRole('button')).toHaveLength(6);
    expect(screen.queryByRole('button', { name: 'Text colour and highlight' })).toBeNull();
    fireEvent.mouseDown(screen.getByRole('button', { name: 'More formatting' }));
    expect(await screen.findByRole('button', { name: 'Text colour and highlight' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Text size and alignment' })).toBeInTheDocument();
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });
});
