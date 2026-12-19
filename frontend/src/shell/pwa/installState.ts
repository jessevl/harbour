/**
 * @file installState.ts
 * @description Whether to show the iOS "Add Harbour to your Home Screen" hint, and how long "Not now" keeps it away (two weeks). On iOS, web push works only for an app added to the Home Screen, so the hint shows in Safari (any iOS browser is WebKit) while the app is not running installed. Chromium offers its own install prompt in the browser's menu, so it gets no hint.
 *
 * Used by: InstallHint.
 */

export const DISMISSED_KEY = 'harbour-install-hint-dismissed';
const DISMISSED_DAYS = 14;

/** The facts about the browser the decision needs, read once by the component. */
export interface InstallFacts {
  userAgent: string;
  platform: string;
  maxTouchPoints: number;
  /** Running from the Home Screen (display-mode standalone, or Safari's `navigator.standalone`). */
  standalone: boolean;
}

/** An iPhone, an iPad or an iPad that calls itself a Mac. */
export function isIos(facts: InstallFacts): boolean {
  return /iPad|iPhone|iPod/.test(facts.userAgent) || (facts.platform === 'MacIntel' && facts.maxTouchPoints > 1);
}

/** True when the hint should show: on iOS, not installed, not dismissed within the last two weeks. */
export function shouldShowInstallHint(facts: InstallFacts, dismissedAt: string | null, now: number): boolean {
  if (!isIos(facts) || facts.standalone) return false;
  if (dismissedAt) {
    const days = (now - new Date(dismissedAt).getTime()) / 86_400_000;
    if (days >= 0 && days < DISMISSED_DAYS) return false;
  }
  return true;
}
