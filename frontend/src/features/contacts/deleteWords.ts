/**
 * @file deleteWords.ts
 * @description The words of the question before a card is deleted, the same in the row menu and on the open card: the title names the card ("Delete Sam Visser?"), the message says what goes and, for a home, that its people keep their own cards (the server deletes a home without its members), and the button says what it deletes ("Delete card", "Delete home").
 * Used by: useContactMenus and CardDetail.
 */
import type { Card } from '@/api/davTypes';

export function deleteQuestion(card: Pick<Card, 'kind' | 'name'>): { title: string; message: string; confirmLabel: string } {
  const home = card.kind === 'group';
  return {
    title: `Delete ${card.name.full}?`,
    message: home ? 'The home goes from the address book and from every phone that syncs it. Its people keep their own cards.' : 'The card goes from the address book and from every phone that syncs it.',
    confirmLabel: home ? 'Delete home' : 'Delete card',
  };
}
