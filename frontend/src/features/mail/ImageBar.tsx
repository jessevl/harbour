/**
 * @file ImageBar.tsx
 * @description The one quiet line over a message about what Harbour held back (lib/mailSelect `noticeLine`): "Pictures off · 1 tracker blocked · Show", with Show (or Hide) as a button that allows the sender's pictures or takes them away again. On a phone the button is a 44 px target both ways, though it reads as a word in the line: "Show" alone is about 40 px wide.
 * Used by: MessageBody.
 */
import type { NoticeLine } from '@/lib/mailSelect';

export function ImageBar({ notice, onAllow }: { notice: NoticeLine; onAllow: (address: string, images: boolean) => void }) {
  const { action } = notice;
  return (
    <p data-testid="image-bar" className="text-[12.5px] text-[var(--ink-2)]">
      {notice.text}
      {action ? (
        <>
          {' · '}
          <button
            type="button"
            aria-label={action.label}
            onClick={() => onAllow(action.address, action.allow)}
            className="inline-flex items-center rounded-full px-1 font-semibold text-[var(--ink)] underline outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] max-md:-my-3 max-md:min-h-11 max-md:min-w-11 max-md:justify-center"
          >
            {action.text}
          </button>
        </>
      ) : null}
    </p>
  );
}
