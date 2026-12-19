/**
 * @file yardSignIn.ts
 * @description Harbour's binding of Frameer's "Continue with Yard" flow (`createYardSignIn`, `@frameer/auth`) to its sessionStorage key, and Harbour's own words for a failed sign-in (`yardFailureMessage`).
 * Used by: LoginForm (start) and YardCallbackPage (callback).
 */
import { ClientResponseError } from 'pocketbase';
import { createYardSignIn } from '@frameer/auth';
import { requestErrorMessage } from '@/api/requestError';

export const yardFlow = createYardSignIn({ key: 'harbour-yard-signin' });
export const { startYardSignIn } = yardFlow;

/** Why a sign-in with Yard failed. The 403 of a person without access carries words written for them ("You don't have access to Harbour. Ask your Yard admin."), which Harbour's general rule would hide. */
export function yardFailureMessage(error: unknown): string {
  if (error instanceof ClientResponseError && error.status === 403 && typeof error.response.message === 'string' && error.response.message.trim() !== '') return error.response.message.trim();
  return requestErrorMessage(error, 'Sign-in with Yard failed');
}
