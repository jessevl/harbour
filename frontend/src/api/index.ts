/**
 * @file index.ts
 * @description The API layer's public surface: the PocketBase client and the typed calls to Harbour's endpoints. Stores and features import from here, never from pocketbase directly.
 * Used by: stores, features.
 */
export { isAuthenticated, isNotFoundError, onAuthChange, onAuthError, onRequestFailure, pb, setKeepSignedIn } from './client';
export { getConfig, postSetup, type AppConfig } from './setupApi';
export { createInvitation, createPerson, getHousehold, patchHousehold, patchPerson, removePerson, subscribeHousehold, type NewPerson, type PersonPatch } from './householdApi';
export { changePassword, signOutEverywhere } from './accountApi';
export { endThisSession } from './sessionsApi';
export { acceptClaim, acceptInvitation, getClaim, getInvitation, type ClaimInfo, type InvitationInfo } from './invitationsApi';
export { HUES, type Hue, type Household, type Person, type PersonRole, type QuickActionChoice, type Role } from './types';
