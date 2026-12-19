/**
 * @file HarbourMark.tsx
 * @description The Harbour mark: the harbour wall as a ring open to the right (so also a C for calendar) with the boat inside, on a round card (Frameer's suiteMark). From 48 px it is the glass card; smaller (the rail, the phone's bar) the flat white card with a coral edge, whatever the variant. Inside a link or button that is hovered or focused the boat sails to the opening; with `syncing` it does on its own (Frameer's styles/suite-mark.css, off with reduced motion). Decorative unless it has a label.
 * Used by: the rail, the phone bar, the sign-in screen and the share frame.
 */
import { useId, useMemo } from 'react';
import { suiteMarkSvg, suiteVariantForSize } from '../../frameer/src/icons/suiteMark';

export function HarbourMark({ size = 40, label, syncing = false }: { size?: number; variant?: 'rail' | 'flat'; label?: string; syncing?: boolean }) {
  const prefix = `hm${useId().replace(/[^a-zA-Z0-9]/g, '')}`;
  const svg = useMemo(() => suiteMarkSvg('harbour', suiteVariantForSize(size), prefix, { size, label: label ?? '' }), [prefix, size, label]);
  return <span className="harbour-mark" data-syncing={syncing ? 'true' : undefined} style={{ width: size, height: size }} dangerouslySetInnerHTML={{ __html: svg }} />;
}
