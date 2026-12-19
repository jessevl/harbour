/**
 * @file composeChunks.ts
 * @description The compose window and the compose body as chunks that are drawn at once when they are already loaded (lib/readyChunk): the idle preloader fetches both, so the first new mail opens with nothing left to wait for.
 * Used by: ComposeWindow, ComposeWindowBody and the idle preloader (which also warms the editor).
 */
import { readyChunk } from '@/lib/readyChunk';

export const composeWindowChunk = readyChunk(() => import('./ComposeWindowBody').then((m) => m.ComposeWindowBody));
export const composeBodyChunk = readyChunk(() => import('./ComposeBody').then((m) => m.ComposeBody));

/** Runs the editor's code once on an editor nobody sees, so the first keys of a mail are not the slowest (see warmEditor). */
export const warmComposeEditor = () => import('@/ui/rich/richEditor').then((m) => m.warmEditor());
