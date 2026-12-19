/**
 * @file deleteWords.test.tsx
 * @description The question before a card is deleted names it on screen: in the dialog the root layout mounts (Frameer's ConfirmModal with its title shown) the title "Delete The Benali home?" is the visible heading and the dialog's name, and a home's message says its people keep their cards.
 */
import { act, render, screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { ConfirmModal } from '@frameer/components';
import { useConfirmStore } from '@frameer/stores/confirmStore';
import { deleteQuestion } from './deleteWords';

describe('deleteQuestion', () => {
  it('names the card and says what goes', () => {
    expect(deleteQuestion({ kind: 'individual', name: { full: 'Sam Visser' } })).toEqual({ title: 'Delete Sam Visser?', message: 'The card goes from the address book and from every phone that syncs it.', confirmLabel: 'Delete card' });
    expect(deleteQuestion({ kind: 'group', name: { full: 'The Benali home' } })).toMatchObject({ confirmLabel: 'Delete home', message: expect.stringContaining('Its people keep their own cards.') });
  });

  it('shows the name as the heading and the name of the dialog', () => {
    render(<ConfirmModal showTitle />);
    act(() => useConfirmStore.getState().requestConfirm({ ...deleteQuestion({ kind: 'group', name: { full: 'The Benali home' } }), variant: 'danger', onConfirm: () => undefined }));
    expect(screen.getByRole('heading', { name: 'Delete The Benali home?' })).toBeVisible();
    expect(screen.getByRole('dialog', { name: 'Delete The Benali home?' })).toBeInTheDocument();
    act(() => useConfirmStore.getState().cancel());
  });
});
