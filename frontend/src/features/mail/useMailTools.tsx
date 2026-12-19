/**
 * @file useMailTools.tsx
 * @description The docked bar's tools: the buttons of MailBar for the open thread, registered while a thread is open and none otherwise (a selection has its own floating pill).
 * Used by: the mail page.
 */
import { useMemo } from 'react';
import type { ThreadRow } from '@/api/mailTypes';
import type { Place } from '@/lib/mailSelection';
import { type StageTool } from '@frameer/shell/parts';
import { ThreadButtons } from './MailBar';

export function useMailTools(thread: ThreadRow | null, place: Place): StageTool[] {
  return useMemo(() => (thread ? [{ id: 'mail-thread', label: 'Thread', line: 'mail', onClick: () => undefined, node: <ThreadButtons thread={thread} place={place} /> }] : []), [thread, place]);
}
