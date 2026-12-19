/**
 * @file useDnd.ts
 * @description Native HTML5 drag and drop for Harbour: `dragSourceProps` makes an element draggable with a typed payload (a Harbour MIME type and `text/plain`), and `useDropTarget` makes one accept it. A target says what a payload would do there (its hint, or why it is refused) or that it is not for it; the hint pill at the window's foot shows it, the target carries `data-dropping` (and `data-refused`), and the source dims to 40 %. A drop on a refused target does nothing. Touch has no drag: the long-press menu and the keyboard ways do the same.
 *
 * It carries one typed payload and offers a hover callback for the rail's Calendar button, whose month unfolds after 400 ms.
 * Used by: the drag sources and drop targets of mail, contacts, meals and the rail.
 */
import { useRef, type DragEvent } from 'react';
import { useDragStore } from '@/stores/dragStore';
import { payloadMime, payloadText, type DragPayload } from './payload';

export interface DragSourceProps {
  draggable: boolean;
  onDragStart: (event: DragEvent<HTMLElement>) => void;
  onDragEnd: (event: DragEvent<HTMLElement>) => void;
}

/** Touch has no drag (a long press opens the menu instead); a mouse or a pen drags. Without matchMedia (tests) it drags. */
function finePointer(): boolean {
  return typeof window.matchMedia !== 'function' || window.matchMedia('(pointer: fine)').matches;
}

/** Props for the element that is picked up. The dim waits a tick so the drag image is not dimmed. */
export function dragSourceProps(payload: DragPayload): DragSourceProps {
  return {
    draggable: finePointer(),
    onDragStart: (event) => {
      // A drag that starts inside a field (selecting text) is not the row's.
      event.stopPropagation();
      const el = event.currentTarget;
      event.dataTransfer.effectAllowed = 'move';
      event.dataTransfer.setData(payloadMime(payload), JSON.stringify(payload));
      event.dataTransfer.setData('text/plain', payloadText(payload));
      useDragStore.getState().start(payload);
      setTimeout(() => {
        el.dataset.dragSource = 'true';
      }, 0);
    },
    onDragEnd: (event) => {
      delete event.currentTarget.dataset.dragSource;
      useDragStore.getState().end();
    },
  };
}

/** What a target says about the payload in flight: null when it is not for this target, else the words and whether it is refused. */
export type DropVerdict = { hint: string; refused: boolean } | null;

export interface DropSpec {
  /** Unique among the targets on screen. */
  id: string;
  verdict: (payload: DragPayload) => DropVerdict;
  onDrop: (payload: DragPayload, event: DragEvent<HTMLElement>) => void;
  /** Called while an accepted payload hovers (`true`) and when it leaves or drops (`false`). */
  onHover?: (hovering: boolean, payload: DragPayload) => void;
}

export interface DropTargetProps {
  onDragEnter: (event: DragEvent<HTMLElement>) => void;
  onDragOver: (event: DragEvent<HTMLElement>) => void;
  onDragLeave: (event: DragEvent<HTMLElement>) => void;
  onDrop: (event: DragEvent<HTMLElement>) => void;
  'data-dropping'?: 'true';
  'data-refused'?: 'true';
}

/** Whether the pointer has left the target: a `dragleave` also fires when it moves onto a child, so the box is compared. */
function hasLeft(event: DragEvent<HTMLElement>): boolean {
  const rect = event.currentTarget.getBoundingClientRect();
  const { clientX: x, clientY: y } = event;
  return x <= rect.left || x >= rect.right || y <= rect.top || y >= rect.bottom;
}

export function useDropTarget(spec: DropSpec): DropTargetProps {
  const dropping = useDragStore((s) => s.target?.id === spec.id);
  const refused = useDragStore((s) => s.target?.id === spec.id && s.target.refused);
  const hovering = useRef(false);

  const hover = (on: boolean, payload: DragPayload) => {
    if (hovering.current === on) return;
    hovering.current = on;
    spec.onHover?.(on, payload);
  };

  const over = (event: DragEvent<HTMLElement>) => {
    const payload = useDragStore.getState().payload;
    if (!payload) return;
    const verdict = spec.verdict(payload);
    if (!verdict) return;
    event.preventDefault();
    event.stopPropagation();
    event.dataTransfer.dropEffect = verdict.refused ? 'none' : 'move';
    useDragStore.getState().setTarget({ id: spec.id, hint: verdict.hint, refused: verdict.refused });
    if (!verdict.refused) hover(true, payload);
  };

  const leave = (event: DragEvent<HTMLElement>) => {
    if (!hasLeft(event)) return;
    const store = useDragStore.getState();
    if (store.payload) hover(false, store.payload);
    if (store.target?.id === spec.id) store.setTarget(null);
  };

  const drop = (event: DragEvent<HTMLElement>) => {
    const store = useDragStore.getState();
    const payload = store.payload;
    if (!payload) return;
    const verdict = spec.verdict(payload);
    if (!verdict) return;
    event.preventDefault();
    event.stopPropagation();
    hover(false, payload);
    store.end();
    if (!verdict.refused) spec.onDrop(payload, event);
  };

  return {
    onDragEnter: over,
    onDragOver: over,
    onDragLeave: leave,
    onDrop: drop,
    ...(dropping ? { 'data-dropping': 'true' as const } : {}),
    ...(dropping && refused ? { 'data-refused': 'true' as const } : {}),
  };
}
