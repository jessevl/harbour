/**
 * @file stageKey.ts
 * @description The key of the stage's error boundary: the path, except that a mail list and its threads (and one box and another, one folder and another) share a key (`/mail/inbox/<thread>` and `/mail/sent` are `/mail/box`). A new key remounts the whole page, which for the list means fifty rows, their checkboxes, the search field and the scroll position on every thread opened with j/k, a tap or an archive, and on every switch of box; the list and the thread are one page (MailPage) that follows the box, the folder and the thread id in the path.
 * Used by: the app shell (StageContent).
 */
import { BOXES } from '@/api/mailTypes';

export function stageKey(pathname: string): string {
  const folder = /^\/mail\/folders\/[^/]+(\/[^/]+)?$/.exec(pathname);
  if (folder) return '/mail/folders';
  const box = /^\/mail\/([^/]+)(\/[^/]+)?$/.exec(pathname);
  if (box?.[1] && BOXES.some((b) => b === box[1])) return '/mail/box';
  return pathname;
}
