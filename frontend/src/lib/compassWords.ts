/**
 * @file compassWords.ts
 * @description The words of Settings › Compass: each AI feature's name, the status in one value ("Qwen3.5-4B on
 * the CPU", "Loading models", "Not answering", "Not set up"), what a Test found in one line, and the line every adult
 * reads in their own settings when Compass is on for the household (householdWords).
 * Used by: features/settings/CompassSettings, features/settings/CompassHouseholdNote.
 */
import { COMPASS_FEATURES, type CompassFeature, type CompassStatus, type CompassTest } from '@/api/compassApi';

export const COMPASS_LABELS: Record<CompassFeature, string> = {
  gist: 'Thread gist',
  lines: 'What’s in Updates',
  replies: 'Quick replies',
  recipe: 'Recipes to meals',
};

/** The status row's value. */
export function compassValue(s: CompassStatus): string {
  if (!s.configured) return 'Not set up';
  if (!s.ready) return 'Not answering';
  if (s.loading) return 'Loading models';
  return `${s.model || 'Ready'} on the ${s.device === 'cuda' ? 'GPU' : 'CPU'}`;
}

/** What a Test found, in one line. */
export function testWords(t: CompassTest): string {
  if (!t.ok) return t.message || 'No answer';
  const label = (m: string) => (m in COMPASS_LABELS ? COMPASS_LABELS[m as CompassFeature] : m);
  const missing = t.missing.length > 0 ? ` · without ${t.missing.map(label).join(', ')}` : '';
  return `Connected · Compass ${t.version}${t.model ? ` · ${t.model}` : ''} on the ${t.device === 'cuda' ? 'GPU' : 'CPU'}${t.loading ? ' · still loading' : ''}${missing}`;
}

/** What each feature does, as the household line names it. */
const FOR_WHAT: Record<CompassFeature, string> = {
  gist: 'a gist of long threads',
  lines: 'a line per mail under Updates',
  replies: 'quick replies',
  recipe: 'recipes to add to meals',
};

/** What every adult reads in their own settings while Compass is on for the household: that it reads their mail on the household's server, for which features, and that the admins choose this for everyone (no per-person opt-out). Null when Compass is not set up or every feature is off. */
export function householdWords(s: CompassStatus): string | null {
  if (!s.configured) return null;
  const on = COMPASS_FEATURES.filter((f) => s.switches[f]).map((f) => FOR_WHAT[f]);
  if (on.length === 0) return null;
  const list = on.length === 1 ? on[0] : `${on.slice(0, -1).join(', ')} and ${on[on.length - 1]}`;
  return `Compass, the household’s own AI, reads mail here on your server for ${list}. Nothing goes to a cloud service. The admins choose this for the whole household.`;
}
