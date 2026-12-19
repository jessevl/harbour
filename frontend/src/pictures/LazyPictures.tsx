/**
 * @file LazyPictures.tsx
 * @description The chunk that holds the clay pictures: the section picture as a canvas on Frameer's clay kit, fitted to its box by its own outline (`clay/fit`) and still by default. It exports the component by name so index.ts can load it lazily and the clay kit stays out of the entry chunk. The box around it is Frameer's `PictureBox` (index.ts).
 * Used by: index.ts (SectionPicture).
 */
import { useCallback } from 'react';
import { Clay } from '@frameer/clay/clay';
import { ClayCanvas, type ClayDraw } from '@frameer/clay/ClayCanvas';
import { fitTo, outlineOf, type Outline } from '@frameer/clay/fit';
import { SCENES, type PictureSection } from './scenes';

/** Share of each side left clear around the object. */
const PAD = 0.08;

const outlines = new Map<PictureSection, Outline>();

export function SectionPictureCanvas({ section }: { section: PictureSection }) {
  const draw = useCallback<ClayDraw>(
    (ctx, f) => {
      const scene = SCENES[section];
      let outline = outlines.get(section);
      if (!outline) {
        outline = outlineOf(scene, f.pal);
        outlines.set(section, outline);
      }
      const { ox, oy, s } = fitTo(outline, f.w, f.h, PAD);
      scene(new Clay(ctx, ox, oy, s, f.pal));
    },
    [section],
  );
  return (
    <ClayCanvas draw={draw} />
  );
}
