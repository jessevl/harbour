/**
 * @file useCanMoveHome.ts
 * @description Whether "Move to Home mailbox" is offered for a thread, read from the person's accounts (canMoveHome holds the rule).
 * Used by: MailBar, MoveMenu, the thread row menu and the phone's thread bar.
 */
import type { ThreadRow } from '@/api/mailTypes';
import { useMailAccountsStore } from '@/stores/mailAccountsStore';
import { canMoveHome } from './mailSelect';

export function useCanMoveHome(row: Pick<ThreadRow, 'home' | 'folders'>): boolean {
  const accounts = useMailAccountsStore((s) => s.accounts);
  return canMoveHome(row, accounts);
}
