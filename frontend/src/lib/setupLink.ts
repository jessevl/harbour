/**
 * @file setupLink.ts
 * @description The one-time setup secret of the link the server printed at start (`/#setup=...`). The router rewrites the address while it starts, so the fragment is read when this module loads (main.tsx imports it first) and kept until the setup screen takes it. It rides in the fragment so no access log or referrer sees it.
 * Used by: main.tsx, features/onboarding/SetupScreen.tsx.
 */
const FRAGMENT = /[#&]setup=([^&]*)/;

function fromAddress(): string {
  if (typeof window === 'undefined') return '';
  const found = FRAGMENT.exec(window.location.hash);
  if (!found) return '';
  window.history.replaceState(null, '', window.location.pathname + window.location.search);
  try {
    return decodeURIComponent(found[1] ?? '');
  } catch {
    return '';
  }
}

let captured = fromAddress();

/** The secret from the link (kept for the page's life), or '' when the page was opened without one. */
export function takeSetupSecret(): string {
  if (captured === '') captured = fromAddress();
  return captured;
}
