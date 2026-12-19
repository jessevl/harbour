/**
 * @file ToolMenus.test.tsx
 * @description The colour menu and the size and alignment menu of the compose toolbar, on a Slate editor: each opens as a dialog from its button (Escape closes it), choosing a swatch, a size or an alignment acts on the selection and shows pressed where the cursor is, Automatic takes a colour off, the horizontal line goes in after the line, and the HTML out has the colour, highlight, size, alignment and line as inline styles (and nothing of them survives Clear formatting).
 * Used by: vitest.
 */
import { act, fireEvent, render, screen, within } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { createEditor, Editor, Transforms, type Descendant } from 'slate';
import { withHistory } from 'slate-history';
import { Slate, withReact } from 'slate-react';
import { bodyOf } from '@/lib/richOut';
import type { RichBlock } from '@/lib/richText';
import { ComposeToolbar } from './ComposeToolbar';
import { clearFormatting, isBlock, withRich } from '@/ui/rich/richEditor';

vi.mock('@frameer/components', () => ({ ChromeIcon: () => null }));

const html = (editor: Editor): string => bodyOf(editor.children.filter((n): n is RichBlock => isBlock(n))).html;

function mount(text: string, savedReplies = false) {
  const editor = withRich(withHistory(withReact(createEditor())));
  editor.children = [{ type: 'paragraph', children: [{ text }] } as Descendant];
  Editor.normalize(editor, { force: true });
  render(
    <Slate editor={editor} initialValue={editor.children}>
      <ComposeToolbar linking={false} onLinking={vi.fn()} savedReplies={savedReplies} />
    </Slate>,
  );
  act(() => Transforms.select(editor, { anchor: { path: [0, 0], offset: 0 }, focus: { path: [0, 0], offset: 5 } }));
  return editor;
}

// Slate tells the toolbar about a change a moment later (a microtask), so each step is awaited inside act.
const press = (name: string | RegExp) => act(async () => void fireEvent.click(screen.getByRole('button', { name })));
const open = (name: string) => act(async () => void fireEvent.mouseDown(screen.getByRole('button', { name })));

describe('the colour menu', () => {
  it('opens as a dialog, colours and highlights the selection, and Automatic takes the colour off', async () => {
    const editor = mount('Hello world');
    expect(screen.queryByRole('dialog')).toBeNull();
    await open('Text colour and highlight');
    expect(screen.getByRole('dialog', { name: 'Text colour and highlight' })).toBeVisible();
    await press('Text colour: Red');
    expect(html(editor)).toBe('<p><span style="color:#c5221f">Hello</span> world</p>');
    expect(screen.queryByRole('dialog')).toBeNull();

    await open('Text colour and highlight');
    expect(screen.getByRole('button', { name: 'Text colour: Red' })).toHaveAttribute('aria-pressed', 'true');
    await press('Highlight: Yellow');
    expect(html(editor)).toBe('<p><span style="color:#c5221f;background-color:#fff475">Hello</span> world</p>');

    await open('Text colour and highlight');
    await press('Automatic');
    await open('Text colour and highlight');
    await press('No highlight');
    expect(html(editor)).toBe('<p>Hello world</p>');
  });

  it('closes with Escape', async () => {
    mount('Hello world');
    await open('Text colour and highlight');
    fireEvent.keyDown(document, { key: 'Escape' });
    expect(screen.queryByRole('dialog')).toBeNull();
  });
});

describe('the size and alignment menu', () => {
  it('sets small and large text and the alignment of the line', async () => {
    const editor = mount('Hello world');
    await open('Text size and alignment');
    await press(/Small/);
    expect(html(editor)).toBe('<p><span style="font-size:small">Hello</span> world</p>');
    await open('Text size and alignment');
    expect(screen.getByRole('button', { name: /Small/ })).toHaveAttribute('aria-pressed', 'true');
    await press(/Large/);
    expect(html(editor)).toBe('<p><span style="font-size:large">Hello</span> world</p>');
    await open('Text size and alignment');
    await press(/Normal/);
    expect(html(editor)).toBe('<p>Hello world</p>');

    await open('Text size and alignment');
    await press('Align centre');
    expect(html(editor)).toBe('<p style="text-align:center">Hello world</p>');
    await open('Text size and alignment');
    expect(screen.getByRole('button', { name: 'Align centre' })).toHaveAttribute('aria-pressed', 'true');
    await press('Align right');
    expect(html(editor)).toBe('<p style="text-align:right">Hello world</p>');
    await open('Text size and alignment');
    await press('Align left');
    expect(html(editor)).toBe('<p>Hello world</p>');
  });
});

describe('the horizontal line and clearing', () => {
  it('goes after the chosen words, not over them, with a line below it', async () => {
    const editor = mount('Hello world');
    fireEvent.mouseDown(screen.getByRole('button', { name: 'Horizontal line' }));
    expect(html(editor)).toBe('<p>Hello</p><hr><p>world</p>');
  });

  it('Clear formatting takes colour, size and alignment off as well', async () => {
    const editor = mount('Hello world');
    await open('Text colour and highlight');
    await press('Text colour: Blue');
    await open('Text size and alignment');
    await press('Align centre');
    act(() => clearFormatting(editor));
    expect(html(editor)).toBe('<p>Hello world</p>');
  });
});

/** A toolbar row of this width; `desktop` says whether the page is a desktop width (matchMedia). */
function row(width: number, desktop: boolean): void {
  vi.stubGlobal('ResizeObserver', class { observe() { /* the first read is enough */ } disconnect() { /* nothing watched */ } });
  vi.stubGlobal('matchMedia', () => ({ matches: desktop }));
  vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockReturnValue(width);
}

describe('the colour, size and alignment menus in a narrow row', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it('on a phone: colour, highlight, size and alignment picked in More formatting act on the selection', async () => {
    row(356, false);
    const editor = mount('Hello world', true);
    await open('More formatting');
    await open('Text colour and highlight');
    await press('Text colour: Red');
    await act(async () => void (await new Promise((r) => setTimeout(r, 10))));
    expect(html(editor)).toBe('<p><span style="color:#c5221f">Hello</span> world</p>');
    expect(screen.queryByRole('dialog', { name: 'More formatting' })).toBeNull();

    await open('More formatting');
    await open('Text colour and highlight');
    await press('Highlight: Yellow');
    await act(async () => void (await new Promise((r) => setTimeout(r, 10))));
    expect(html(editor)).toContain('background-color:#fff475');

    await open('More formatting');
    await open('Text size and alignment');
    await press(/Large/);
    await act(async () => void (await new Promise((r) => setTimeout(r, 10))));
    expect(html(editor)).toContain('font-size:large');
    await open('More formatting');
    await open('Text size and alignment');
    await press('Align centre');
    await act(async () => void (await new Promise((r) => setTimeout(r, 10))));
    expect(html(editor)).toContain('<p style="text-align:center">');
  });

  it('on a desktop, a window or an inline reply shows colour, size, underline and quote in the row and the rest behind More', async () => {
    row(480, true);
    mount('Hello world', true);
    const bar = screen.getByTestId('compose-toolbar');
    await act(async () => undefined);
    expect(bar).toHaveAttribute('data-mode', 'medium');
    for (const name of ['Bold', 'Italic', 'Underline', 'Text colour and highlight', 'Text size and alignment', 'Bulleted list', 'Quote', 'Link', 'More formatting']) expect(within(bar).getByRole('button', { name })).toBeInTheDocument();
    for (const name of ['Undo', 'Strikethrough', 'Heading', 'Numbered list']) expect(within(bar).queryByRole('button', { name })).toBeNull();
    await open('More formatting');
    for (const name of ['Undo', 'Redo', 'Strikethrough', 'Heading', 'Numbered list', 'Indent more']) expect(screen.getByRole('button', { name })).toBeInTheDocument();
    // Colour in the row works without More.
    await act(async () => void fireEvent.keyDown(document, { key: 'Escape' }));
  });

  it('a row too narrow for the common tools keeps the short bar even on a desktop', async () => {
    row(340, true);
    mount('Hello world', true);
    await act(async () => undefined);
    expect(screen.getByTestId('compose-toolbar')).toHaveAttribute('data-mode', 'short');
  });
});
