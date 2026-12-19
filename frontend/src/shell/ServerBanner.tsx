/**
 * @file ServerBanner.tsx
 * @description The thin banner across the top of the stage while Harbour's own server does not answer and the network is up, or while a phone is offline. It takes its own space, so it covers no content, and it goes when the server answers again. A dropped browser network shows it on a phone only, with its own words ("Offline · changes are kept"); on a desktop that stays quiet.
 * Used by: the app shell's stage.
 */
import { useServerBannerText } from './useServerBanner';

export function ServerBanner() {
  const text = useServerBannerText();
  return (
    <div role="status" data-testid="server-banner" className="flex-shrink-0 border-b border-[var(--line)] bg-[var(--paper-2)] px-4 py-2 text-center text-[13px] leading-snug text-[var(--ink-2)]">
      {text}
    </div>
  );
}
