/**
 * @file WorkEmpty.tsx
 * @description The one quiet line of the Work view when the week has nothing in it: what Work shows and where that comes from. With a work calendar connected it names it ("Nothing from Outlook this week. Work shows your work calendars and your own meetings and calls, without the family's things."); without one it says so and points to Settings, Work ICS feed. It is a line above the grid, not a picture, so the week stays where it is.
 * Used by: the calendar page.
 */
import { AppLink } from '@frameer/shell/AppLink';
import type { CalCollection } from '@/api/davTypes';
import { workEmptyWords } from '@/lib/workEmptyWords';

export function WorkEmpty({ collections, period }: { collections: readonly CalCollection[]; period: string }) {
  const { text, connect } = workEmptyWords(collections, period);
  return (
    <p data-testid="work-empty" className="flex flex-wrap items-baseline gap-x-1.5 border-t border-[var(--line)] px-[22px] py-2 text-[13px] text-[var(--ink-2)]">
      <span>{text}</span>
      <AppLink href="/settings/work-feed" className="font-medium text-[var(--ink)] underline decoration-[var(--line-2)] underline-offset-2 outline-none hover:decoration-[var(--ink)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]">
        {connect ? 'Connect one' : 'Work calendars'}
      </AppLink>
    </p>
  );
}
