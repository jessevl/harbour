/**
 * @file icons.tsx
 * @description Harbour's chrome icons: the glyphs Frameer's `ChromeIcon` draws in the line style (sign out, side panel, back, close, copy, check, and the compose toolbar's numbered list, redo, heading, indent and clear formatting) are Frameer's `chromeGlyphs`, given to its provider once, so the shell, the settings pages and the compose toolbar draw them with `<ChromeIcon name="...">` and no icon library. The section icons are Frameer's LineIcon with Harbour's names registered.
 * Used by: the browser entry (main.tsx).
 */
import type { ReactNode } from 'react';
import { ChromeIconsProvider } from '@frameer/components/ui/ChromeIcons';
import { chromeGlyphs } from '@frameer/icons/chromeGlyphs';

export function HarbourChromeIcons({ children }: { children: ReactNode }) {
  return <ChromeIconsProvider icons={chromeGlyphs}>{children}</ChromeIconsProvider>;
}
