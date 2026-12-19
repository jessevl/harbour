/**
 * @file InstallHint.tsx
 * @description A dismissible line on iOS Safari: "Add Harbour to your Home Screen to get notifications." It names the steps (Share, then Add to Home Screen) and goes once the app runs from the Home Screen. Not now keeps it away for two weeks.
 *
 * Used by: PWAHost.
 */
import { useState } from 'react';
import { DISMISSED_KEY, shouldShowInstallHint, type InstallFacts } from './installState';

function readFacts(): InstallFacts {
  const iosStandalone = 'standalone' in navigator && navigator.standalone === true;
  return {
    userAgent: navigator.userAgent,
    platform: navigator.platform,
    maxTouchPoints: navigator.maxTouchPoints,
    standalone: window.matchMedia('(display-mode: standalone)').matches || iosStandalone,
  };
}

function readDismissed(): string | null {
  try {
    return localStorage.getItem(DISMISSED_KEY);
  } catch {
    return null; // Storage is blocked: the hint may reappear, which is harmless.
  }
}

export function InstallHint() {
  const [show, setShow] = useState(() => shouldShowInstallHint(readFacts(), readDismissed(), Date.now()));
  if (!show) return null;
  const dismiss = () => {
    setShow(false);
    try {
      localStorage.setItem(DISMISSED_KEY, new Date().toISOString());
    } catch {
      // Blocked storage: dismissed for this visit only.
    }
  };
  return (
    <section aria-label="Install Harbour" data-testid="install-hint" className="fixed inset-x-3.5 bottom-[110px] z-[150] flex items-start gap-3 rounded-[var(--radius-list)] border border-[var(--line-2)] bg-[var(--paper)] p-4 shadow-[var(--shadow-float)]">
      <div className="min-w-0 flex-1">
        <h2 className="text-sm font-semibold text-[var(--ink)]">Add Harbour to your Home Screen to get notifications</h2>
        <p className="mt-0.5 text-xs text-[var(--ink-2)]">Tap Share in the browser toolbar, then Add to Home Screen.</p>
      </div>
      <button type="button" onClick={dismiss} className="min-h-11 flex-shrink-0 rounded-full px-4 text-sm font-medium text-[var(--ink-2)] hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] focus-visible:outline-none">
        Not now
      </button>
    </section>
  );
}
