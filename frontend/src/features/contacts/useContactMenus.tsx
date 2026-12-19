/**
 * @file useContactMenus.tsx
 * @description Gives the contacts list its row menus: `menuFor(card)` is contactMenu's list wired to opening the card, writing to it (Harbour's compose, or a mailto link for someone without mail in Harbour: useWriteTo), the clipboard (with a toast saying what was copied), the folder move and the delete, which asks first with the same words as the card's own Delete and clears the open card when it was that one. The question is Frameer's `requestConfirm`, whose title ("Delete Sam Visser?") the root layout's dialog shows as its heading and its name.
 * Used by: the contacts list.
 */
import { useCallback } from 'react';
import { toastSuccess, type ContextMenuItem } from '@frameer/components';
import { useConfirmStore } from '@frameer/stores/confirmStore';
import type { ContactBook } from '@/api/contactsTypes';
import type { Card } from '@/api/davTypes';
import { queueCardDelete, queueMoveToFolder } from '@/sync/dav/contactsOperations';
import { telHref } from '@/lib/contactLinks';
import { recipientsOf } from '@/lib/contactRecipients';
import { contactMenu } from './contactMenu';
import { deleteQuestion } from './deleteWords';
import { useWriteTo } from './useWriteTo';

interface Inputs {
  books: readonly ContactBook[];
  /** Every card by id: a home's Write goes to its members. */
  byId: ReadonlyMap<string, Card>;
  onOpen: (id: string) => void;
  /** A card that is open was deleted: the page closes it. */
  onGone: (id: string) => void;
}

export function useContactMenus({ books, byId, onOpen, onGone }: Inputs): { menuFor: (card: Card) => ContextMenuItem[] } {
  const writeTo = useWriteTo();
  const menuFor = useCallback(
    (card: Card) => {
      const book = books.find((b) => b.id === card.book);
      return contactMenu(card, {
        folders: book?.folders ?? [],
        writable: book !== undefined && !book.readOnly,
        to: recipientsOf(card, byId),
        actions: {
          open: () => onOpen(card.id),
          write: (to) => void writeTo(to),
          call: (number) => {
            window.location.href = telHref(number);
          },
          copy: (text, what) => {
            void navigator.clipboard.writeText(text).then(() => toastSuccess(`${what} is copied`));
          },
          move: (folder) => void queueMoveToFolder(card, folder),
          remove: () =>
            useConfirmStore.getState().requestConfirm({
              ...deleteQuestion(card),
              variant: 'danger',
              onConfirm: () => {
                void queueCardDelete(card);
                onGone(card.id);
              },
            }),
        },
      });
    },
    [books, byId, onOpen, onGone, writeTo],
  );
  return { menuFor };
}
