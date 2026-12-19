/**
 * @file askToBlock.ts
 * @description Block sender, asked first: Frameer's confirm dialog (the one the root layout mounts) says who is blocked and what happens ("Block Zoe Zee?": their new mail goes to Spam, this conversation moves there now, and how to unblock), and Block hands the thread to the mail store, which moves it with Undo.
 * Used by: the thread's menus (useThreadMenu: the row's right-click menu and the phone's More sheet; MailBar's More).
 */
import { useConfirmStore } from '@frameer/stores/confirmStore';
import type { ThreadRow } from '@/api/mailTypes';
import { blockQuestion, blockTarget } from '@/lib/mailBlock';
import { useMailStore } from '@/stores/mailStore';

export function askToBlock(row: Pick<ThreadRow, 'id' | 'participants'>): void {
  const target = blockTarget(row);
  if (!target) return;
  useConfirmStore.getState().requestConfirm({
    ...blockQuestion(target),
    variant: 'danger',
    onConfirm: () => void useMailStore.getState().block(row.id, target),
  });
}
