/**
 * @file ListEnd.tsx
 * @description The end of a list: the small mailbox and a plain line that the box, the chip or the folder is done ("That’s everything in your Inbox"), with no counts and no badges.
 * Used by: the thread list.
 */
import { listEnd } from '@/lib/mailSelect';
import { SectionPicture } from '@/pictures';

export function ListEnd({ where, empty }: { where: Parameters<typeof listEnd>[0]; empty: boolean }) {
  const words = listEnd(where, empty);
  return (
    <div className="flex flex-col items-center gap-1.5 px-5 pb-2 pt-5 text-center" data-testid="list-end">
      <SectionPicture section="mail" size={96} />
      <p className="text-[15px] font-[650] text-[var(--ink)]">{words.title}</p>
      <p className="max-w-[300px] text-[13px] leading-[1.5] text-[var(--ink-2)]">{words.detail}</p>
    </div>
  );
}
