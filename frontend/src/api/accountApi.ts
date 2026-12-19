/**
 * @file accountApi.ts
 * @description The signed-in person's own account: changing the password and signing out everywhere.
 * Used by: the auth store (account settings).
 *
 * The users collection has no client update rule, so the change goes through the server's own route, which ends the
 * person's other sessions and answers with a fresh sign-in for this one (the token is stored).
 */
import { pb } from './client';
import { saveAuthResponse } from './setupApi';

/** Changes the password after checking the old one. Rejects with a 400 and a field error for a wrong old or a too short new one. */
export async function changePassword(oldPassword: string, password: string): Promise<void> {
  saveAuthResponse(await pb.send('/api/account/password', { method: 'POST', body: { oldPassword, password } }));
}

/** Ends every session of the signed-in person on every device, this one included (the server renews their token key). The caller clears the local session after it resolves. */
export async function signOutEverywhere(): Promise<void> {
  await pb.send('/api/account/sign-out-everywhere', { method: 'POST' });
}
