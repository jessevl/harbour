/**
 * @file dropAttach.ts
 * @description Files dropped anywhere on a mail being written, or on the open thread, become its attachments: `filesDropProps` is what a surface spreads on its element (the drag is accepted while it carries files, and a drop the editor did not take already attaches), and `attachWhenOpen` waits for the draft to be open in the compose store and then attaches.
 * Used by: the compose body (every variant), the open thread.
 */
import type { DragEvent } from 'react';
import { useComposeStore } from '@/stores/composeStore';

const carriesFiles = (event: DragEvent): boolean => [...(event.dataTransfer?.types ?? [])].includes('Files');

/** Props for an element that takes files: `onFiles` gets the dropped files (never the ones a text editor inside it already took). */
export function filesDropProps(onFiles: (files: File[]) => void): { onDragOver: (event: DragEvent) => void; onDrop: (event: DragEvent) => void } {
  return {
    onDragOver: (event) => {
      if (carriesFiles(event)) event.preventDefault();
    },
    onDrop: (event) => {
      if (event.defaultPrevented || !carriesFiles(event)) return;
      event.preventDefault();
      const files = [...event.dataTransfer.files];
      if (files.length > 0) onFiles(files);
    },
  };
}

/** Attaches the files to the draft in the compose store once it is open (waits up to five seconds). */
export function attachWhenOpen(files: File[]): void {
  const ready = () => {
    const s = useComposeStore.getState();
    return s.draft !== null && s.status === 'ready';
  };
  if (ready()) {
    void useComposeStore.getState().attach(files);
    return;
  }
  const stop = useComposeStore.subscribe(() => {
    if (!ready()) return;
    clearTimeout(timer);
    stop();
    void useComposeStore.getState().attach(files);
  });
  const timer = setTimeout(stop, 5000);
}
