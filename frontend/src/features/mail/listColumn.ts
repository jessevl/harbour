/**
 * @file listColumn.ts
 * @description The width of the list column beside a thread (440 px, growing with a wide window to 560), one value for the Inbox and folders and for Search, so the column does not jump when the person goes from one to the other. Once the person drags the divider (on the mail page) the column keeps that width on this device instead (ui/paneWidths).
 * Used by: MailPage and SearchResults.
 */
import type { CSSProperties } from 'react';
import { usePaneWidth } from '@/ui/paneWidths';

const LIST_COLUMN = 'w-[440px] min-[1280px]:w-[clamp(440px,36vw,560px)]';
/** The column's default width before it is drawn (the divider's value until the column has been measured). */
export const LIST_DEFAULT = 440;

/** The column's classes and style: the default's fluid width, or the width the person dragged it to. */
export function useListColumn(): { className: string; style: CSSProperties | undefined } {
  const stored = usePaneWidth('mailList');
  return stored === null ? { className: LIST_COLUMN, style: undefined } : { className: '', style: { width: stored } };
}
