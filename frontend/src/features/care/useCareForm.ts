/**
 * @file useCareForm.ts
 * @description Opens the care plan's forms (Add care, Away days, a place): the payload goes in the care form store, and the plan's form host shows it as a dialog (a sheet on a phone). Settings has no side panel, so the forms never live in the address.
 * Used by: Add care's button, the plan page and its cards.
 */
import { useCallback } from 'react';
import { useCareFormStore, type CareForm } from '@/stores/careFormStore';

export function useOpenCareForm(): (form: CareForm) => void {
  return useCallback((form) => useCareFormStore.getState().open(form), []);
}
