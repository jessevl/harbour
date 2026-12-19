/**
 * @file PWAHost.tsx
 * @description Starts the service worker and draws what it needs on screen: the update banner when a new version is waiting, and the iOS install hint. Rendered for a signed-in person only, so the sign-in screen stays quiet.
 * Used by: RootLayout.
 */
import { InstallHint } from './InstallHint';
import { UpdateBanner } from './UpdateBanner';
import { usePWA } from './usePWA';

export function PWAHost() {
  const { needsUpdate, applyUpdate } = usePWA();
  return (
    <>
      {needsUpdate ? <UpdateBanner onReload={() => void applyUpdate()} /> : null}
      <InstallHint />
    </>
  );
}
