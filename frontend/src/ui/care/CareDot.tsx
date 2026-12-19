/**
 * @file CareDot.tsx
 * @description A kind of care as a small rounded square: its drawing on its hue (the kinds are in shared/care-kinds.json; hue and icon come from src/generated/careKinds.ts). The drawing and the word tell the kinds apart, not the hue alone.
 * Used by: the care blocks, the legend, the plan's place and helper cards and the Family pane.
 */
import { LineIcon } from '@frameer/icons/LineIcon';
import type { CareKindId } from '@/generated/careKinds';
import { kindIcon, kindStyle } from './careKind';

export function CareDot({ kind, size = 28 }: { kind: CareKindId; size?: number }) {
  return (
    <span aria-hidden="true" className="inline-grid flex-shrink-0 place-items-center" style={{ ...kindStyle(kind), width: size, height: size, borderRadius: Math.round(size * 0.32) }}>
      <LineIcon name={kindIcon(kind)} size={Math.round(size * 0.62)} inherit />
    </span>
  );
}
