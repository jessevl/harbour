/**
 * @file PersonAvatar.tsx
 * @description A person's round avatar: their initial on their hue (fill and ink), drawn by Frameer's Avatar at any pixel size and ringed in the hue's stroke. Never coral. Decorative when the name stands beside it; give `label` where the avatar is the only mention.
 * `data-avatar` (set by Frameer's Avatar) lets the visual specs paint avatars in one neutral fill (e2e/visual-mask.css).
 * Used by: the rail, the account menu, the people lists, the invitation screen and Today.
 */
import { Avatar } from '@frameer/components/ui/Avatar';
import type { Hue } from '@/api';
import { hueVar } from '@/lib/hue';

export function PersonAvatar({ initial, hue, size = 32, label }: { initial: string; hue: Hue; size?: number; label?: string }) {
  return (
    <span className="relative inline-flex flex-shrink-0 rounded-full" style={{ width: size, height: size, fontSize: Math.round(size * 0.42) }}>
      {/* Frameer shows the name as a tooltip: the label when there is one, else the initial. */}
      <Avatar name={label ?? initial} initials={initial} hue={hue} {...(label ? { label } : {})} className="!h-full !w-full !text-[length:inherit] leading-none" />
      <span aria-hidden="true" className="pointer-events-none absolute inset-0 rounded-full" style={{ boxShadow: `inset 0 0 0 1.5px ${hueVar(hue, 'stroke')}` }} />
    </span>
  );
}
