/**
 * @file SavedRepliesMenu.test.tsx
 * @description "Insert a saved reply" in the compose toolbar: the menu lists the person's own replies, then the Home mailbox's, opens from the keyboard (ArrowDown on its button) and from the mouse, and a choice inserts the reply's rich text where the cursor was; with none saved it says so; "Manage saved replies…" goes to the page. The toolbar of a saved reply's own editor has no such button.
 */
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { createEditor, Editor, Transforms, type Descendant } from 'slate';
import { withHistory } from 'slate-history';
import { Slate, withReact } from 'slate-react';
import { bodyOf } from '@/lib/richOut';
import type { RichBlock } from '@/lib/richText';
import { useSavedReplyStore } from '@/stores/savedReplyStore';
import { ComposeToolbar } from './ComposeToolbar';
import { withRich } from '@/ui/rich/richEditor';

vi.mock('@frameer/components', () => ({ ChromeIcon: () => null }));
const navigate = vi.hoisted(() => vi.fn());
vi.mock('@tanstack/react-router', () => ({ useNavigate: () => navigate }));
const api = vi.hoisted(() => ({ listSavedReplies: vi.fn() }));
vi.mock('@/api/mailSavedApi', () => api);

const reply = (id: string, name: string, html: string, text: string, shared = false) => ({ id, name, shared, body: { html, text }, updated: '' });

function mount(savedReplies = true): Editor {
  const editor = withRich(withHistory(withReact(createEditor())));
  const value: Descendant[] = [{ type: 'paragraph', children: [{ text: 'Hi Wil,' }] }];
  editor.children = value;
  Transforms.select(editor, Editor.end(editor, []));
  render(
    <Slate editor={editor} initialValue={value}>
      <ComposeToolbar linking={false} onLinking={vi.fn()} savedReplies={savedReplies} />
    </Slate>,
  );
  return editor;
}

const html = (editor: Editor): string => bodyOf(editor.children.filter((n): n is RichBlock => 'type' in n && n.type !== 'link' && n.type !== 'list-item')).html;

beforeEach(() => {
  vi.clearAllMocks();
  useSavedReplyStore.setState({ replies: [], loaded: false, failed: false });
});

describe('SavedRepliesMenu', () => {
  it('lists the person’s own and the shared ones, and inserts the chosen one with its formatting', async () => {
    api.listSavedReplies.mockResolvedValue([reply('s1', 'Our address', '<p>Dorpsstraat 1</p>', 'Dorpsstraat 1', true), reply('m1', 'Thanks', '<p><strong>Thanks!</strong></p>', 'Thanks!')]);
    const editor = mount();
    await waitFor(() => expect(useSavedReplyStore.getState().loaded).toBe(true));
    const button = screen.getByRole('button', { name: 'Insert a saved reply' });
    fireEvent.keyDown(button, { key: 'ArrowDown' });
    const menu = await screen.findByRole('menu', { name: 'Saved replies' });
    expect(within(menu).getAllByRole('menuitem').map((i) => i.textContent)).toEqual(['ThanksThanks!', 'Our addressDorpsstraat 1', 'Manage saved replies…']);
    expect(within(menu).getByRole('group', { name: 'Home mailbox' })).toBeInTheDocument();
    fireEvent.click(within(menu).getByRole('menuitem', { name: /Thanks/ }));
    expect(screen.queryByRole('menu')).toBeNull();
    expect(html(editor)).toContain('<strong>Thanks!</strong>');
    expect(html(editor)).toContain('Hi Wil,');
  });

  it('says when there are none, and goes to the page to write one', async () => {
    api.listSavedReplies.mockResolvedValue([]);
    mount();
    await waitFor(() => expect(useSavedReplyStore.getState().loaded).toBe(true));
    fireEvent.mouseDown(screen.getByRole('button', { name: 'Insert a saved reply' }));
    expect(await screen.findByText(/No saved replies yet/)).toBeInTheDocument();
    fireEvent.click(screen.getByRole('menuitem', { name: 'Manage saved replies…' }));
    expect(navigate).toHaveBeenCalledWith({ to: '/mail/replies' });
  });

  it('is not offered where a saved reply itself is written', () => {
    mount(false);
    expect(screen.queryByRole('button', { name: 'Insert a saved reply' })).toBeNull();
    expect(api.listSavedReplies).not.toHaveBeenCalled();
  });
});
