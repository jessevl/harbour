/**
 * @file careKind.ts
 * @description How a kind of care looks: its colours (the hue's fill and ink) and its line drawing. Hue and icon come from src/generated/careKinds.ts, from shared/care-kinds.json; the drawing and the word tell the kinds apart, not the hue alone.
 * Used by: the care dots, tags and blocks and the plan.
 */
import type { LineName } from '@frameer/icons/LineIcon';
import { CARE_KIND_BY_ID, type CareKindId } from '@/generated/careKinds';
import { hueVar } from '@/lib/hue';

/** The kind's colours as inline style: its hue's fill and ink. */
export function kindStyle(kind: CareKindId): { background: string; color: string } {
  const hue = CARE_KIND_BY_ID[kind].hue;
  return { background: hueVar(hue, 'fill'), color: hueVar(hue, 'ink') };
}

/** The kind's line drawing. The generated list names icons as plain strings; each is registered with the line kit (harbourIcons). */
export function kindIcon(kind: CareKindId): LineName {
  return CARE_KIND_BY_ID[kind].icon as LineName;
}
