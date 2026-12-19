/**
 * @file index.ts
 * @description The light entry to Harbour's clay pictures: `SectionPicture` shows Frameer's `PictureBox`, sized and empty, until the chunk with the clay kit has loaded and the browser is idle (AfterIdle: the canvas's first measure forces a layout, which must not land in the frame of a click), then the picture. Nothing here imports the clay kit, so the entry chunk stays as it is. Decorative (hidden from assistive technology) unless it is given a label.
 * Used by: the section empty states, the sign-in screen and the settings pages.
 */
import { createElement, type ReactElement } from 'react';
import { lazyPicture, PictureBox } from '@frameer/clay/PictureBox';
import { AfterIdle } from './AfterIdle';
import type { PictureSection } from './scenes';

export type { PictureSection };

interface SectionPictureProps {
  section: PictureSection;
  /** The picture's box in CSS pixels (square). */
  size?: number;
  /** The box's width when it is wider than it is tall (the seed's street); the height stays `size`. */
  width?: number;
  /** Said to assistive technology; without it the picture is decoration. */
  label?: string;
}

const Canvas = lazyPicture(() => import('./LazyPictures'), 'SectionPictureCanvas');

export function SectionPicture({ section, size = 160, width, label }: SectionPictureProps): ReactElement {
  return createElement(PictureBox, { label, ...{ 'data-picture': section }, className: 'block', style: { width: width ?? size, height: size } }, createElement(AfterIdle, null, createElement(Canvas, { section })));
}
