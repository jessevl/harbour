/**
 * @file usePreview.ts
 * @description Add care's live preview as a hook: the rules (as a JSON key, so a change of content and not of identity asks again) go to the server 200 ms after the last change; an older answer never replaces a newer one. `pending` is true from a change until its answer, and nothing is shown while the choices are not enough to preview.
 * Used by: Add care.
 */
import { useEffect, useState } from 'react';
import { previewRules } from '@/api/careApi';
import type { PreviewAnswer, RuleDraft } from '@/api/careTypes';
import { debounced } from '@/lib/addCare';
import { requestErrorMessage } from '@/stores/authStore';

interface Answer {
  key: string;
  preview: PreviewAnswer | null;
  failure: string;
}

export interface PreviewState {
  preview: PreviewAnswer | null;
  failure: string;
  pending: boolean;
}

const NONE: PreviewState = { preview: null, failure: '', pending: false };

export function usePreview(rulesKey: string, ready: boolean, replacing?: { series: string; fromDate: string }): PreviewState {
  const [answer, setAnswer] = useState<Answer>({ key: '', preview: null, failure: '' });
  const series = replacing?.series ?? '';
  const fromDate = replacing?.fromDate ?? '';
  const key = `${replacing?.series ?? ''}@${replacing?.fromDate ?? ''}|${rulesKey}`;

  useEffect(() => {
    if (!ready) return;
    let live = true;
    const wait = debounced(() => {
      const rules = JSON.parse(rulesKey) as RuleDraft[];
      void previewRules(rules, series ? { series, fromDate } : undefined)
        .then((preview) => live && setAnswer({ key, preview, failure: '' }))
        .catch((failure: unknown) => live && setAnswer({ key, preview: null, failure: requestErrorMessage(failure, 'The preview could not be made.', { fields: { rules: 'Choose at least one morning or afternoon.', place: 'Choose a place for this care.', times: 'The start must be before the end.' } }) }));
    });
    wait.call();
    return () => {
      live = false;
      wait.cancel();
    };
  }, [key, rulesKey, ready, series, fromDate]);

  if (!ready) return NONE;
  // While a newer question is on its way the last answer stays on show (dimmed by aria-busy), so the preview never blinks.
  return { preview: answer.preview, failure: answer.failure, pending: answer.key !== key };
}
