/**
 * @file paletteChunk.ts
 * @description The command palette as a chunk that is drawn at once when it is already loaded (lib/readyChunk): the idle preloader fetches it and what it searches, so the first Ctrl+K has nothing left to wait for.
 * Used by: AppShell and useIdlePreload.
 */
import { readyChunk } from '@/lib/readyChunk';

export const paletteChunk = readyChunk(() => import('./CommandPalette').then((m) => m.CommandPalette));
