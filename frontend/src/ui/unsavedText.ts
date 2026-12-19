/**
 * @file unsavedText.ts
 * @description Typed text not saved yet asks before the page is left: Frameer's settings kit hook (`createUnsavedText`) bound to Harbour's navigation blocker; `key` names the field.
 * Used by: the Settings pages and their row editors.
 */
import { createUnsavedText } from '@frameer/settings';
import { useNavigationBlockerStore } from '@frameer/stores';

export const useUnsavedText = createUnsavedText(() => useNavigationBlockerStore.getState());
