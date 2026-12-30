/**
 * @file rowHover.ts
 * @description Which row the mouse is on, also when the list moves under a mouse that lies still. A browser sends pointer events for a row that slides under the pointer late or not at all until the mouse moves, so after an archive from a row's hover button the next row would sit under the pointer without its buttons. The last place of the mouse is kept, and `followPointer` looks again which row (`data-thread`) is there: when a row is taken off the screen (lib/leaving) and when the list draws another order. Only for a mouse (or a pen that hovers): a finger leaves no pointer behind.
 * Used by: ThreadRow, ThreadList, lib/leaving.
 */
import { useSyncExternalStore } from 'react';

let at: { x: number; y: number } | null = null;
let hovered: string | null = null;
let watching = false;
const listeners = new Set<() => void>();

function hover(thread: string | null): void {
  if (thread === hovered) return;
  hovered = thread;
  for (const tell of [...listeners]) tell();
}

const place = (event: PointerEvent): void => {
  at = event.pointerType === 'touch' ? null : { x: event.clientX, y: event.clientY };
};

/** The mouse is gone from the page: nothing is under it. */
const away = (event: PointerEvent): void => {
  if (event.relatedTarget !== null) return;
  at = null;
  hover(null);
};

function subscribe(listener: () => void): () => void {
  if (!watching) {
    watching = true;
    window.addEventListener('pointermove', place, { passive: true, capture: true });
    window.addEventListener('pointerdown', place, { passive: true, capture: true });
    document.addEventListener('pointerout', away, { passive: true });
  }
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
    if (listeners.size > 0) return;
    watching = false;
    window.removeEventListener('pointermove', place, { capture: true });
    window.removeEventListener('pointerdown', place, { capture: true });
    document.removeEventListener('pointerout', away);
    at = null;
    hovered = null;
  };
}

/** Whether the mouse is on the row of this thread. */
export function useRowHovered(thread: string): boolean {
  return useSyncExternalStore(subscribe, () => hovered === thread);
}

/** The pointer came onto a row. */
export function enterRow(thread: string): void {
  hover(thread);
}

/** The pointer left a row; one that is already on another row stays there. */
export function leaveRow(thread: string): void {
  if (hovered === thread) hover(null);
}

/** The list moved: the row now under the mouse is the hovered one. Nothing when there is no mouse on the page. */
export function followPointer(): void {
  if (!at || typeof document.elementFromPoint !== 'function') return;
  hover(document.elementFromPoint(at.x, at.y)?.closest('[data-thread]')?.getAttribute('data-thread') ?? null);
}
