/**
 * @file InlineCompose.test.tsx
 * @description Escape on an inline reply folds it when its text is saved, and asks first when the last text could not be saved.
 */
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { useConfirmStore } from '@frameer/stores/confirmStore';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { Draft } from '@/api/composeTypes';
import { useComposeStore } from '@/stores/composeStore';
import { useComposeWindowStore } from '@/stores/composeWindowStore';
import { ReplyFoot } from './InlineCompose';

vi.mock('./ComposeBody', () => ({
  ComposeBody: ({ onEscape }: { onEscape?: () => void }) => (
    <button type="button" onClick={onEscape}>
      Escape
    </button>
  ),
}));
vi.mock('./replyStart', () => ({ useStartDraft: () => vi.fn() }));

const draft = { id: 'd1', thread: 't1' } as unknown as Draft;
const saveNow = vi.fn();

beforeEach(() => {
  saveNow.mockReset();
  useConfirmStore.setState({ isOpen: false });
  useComposeWindowStore.setState({ inline: { thread: 't1', draft: 'd1' } });
  useComposeStore.setState({ draft, status: 'ready', open: () => Promise.resolve(), close: () => Promise.resolve(), saveNow });
});

describe('the inline reply', () => {
  it('folds on Escape when the text is saved', async () => {
    saveNow.mockResolvedValue(true);
    render(<ReplyFoot thread="t1" reply="Wil" all="" />);
    fireEvent.click(screen.getByRole('button', { name: 'Escape' }));
    await waitFor(() => expect(useComposeWindowStore.getState().inline).toBeNull());
    expect(useConfirmStore.getState().isOpen).toBe(false);
  });

  it('asks on Escape when the last text could not be saved, and keeps the reply until the person agrees', async () => {
    saveNow.mockResolvedValue(false);
    render(<ReplyFoot thread="t1" reply="Wil" all="" />);
    fireEvent.click(screen.getByRole('button', { name: 'Escape' }));
    await waitFor(() => expect(useConfirmStore.getState().isOpen).toBe(true));
    expect(useComposeWindowStore.getState().inline).not.toBeNull();
    useConfirmStore.getState().cancel();
    await waitFor(() => expect(useConfirmStore.getState().isOpen).toBe(false));
    expect(useComposeWindowStore.getState().inline).not.toBeNull();

    fireEvent.click(screen.getByRole('button', { name: 'Escape' }));
    await waitFor(() => expect(useConfirmStore.getState().isOpen).toBe(true));
    useConfirmStore.getState().confirm();
    await waitFor(() => expect(useComposeWindowStore.getState().inline).toBeNull());
  });
});
