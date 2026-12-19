/**
 * @file YardCallbackPage.tsx
 * @description `/suite/callback`: Frameer's `YardCallback` (`@frameer/auth`) with Harbour's sign-in, its signed-out frame and its words for a failed sign-in.
 * Used by: routes/suite.callback.tsx.
 */
import { YardCallback } from '@frameer/auth';
import { useAuthStore } from '@/stores/authStore';
import { useSuiteInfo } from '@/stores/suiteStore';
import { AuthShell } from './AuthShell';
import { yardFailureMessage, yardFlow } from './yardSignIn';

const signIn = (idToken: string, nonce: string) => useAuthStore.getState().loginWithYard(idToken, nonce);

export function YardCallbackPage() {
  const info = useSuiteInfo();
  return <YardCallback flow={yardFlow} signIn={signIn} yard={info} frame={AuthShell} errorMessage={yardFailureMessage} />;
}
