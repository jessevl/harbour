/**
 * @file SaveStatus.tsx
 * @description The footer of the event panel: Delete on the left (`--coral-ink`, the trash glyph as an icon button with its words in the tooltip) and Duplicate beside it, and on the right the quiet state of the automatic save: Frameer's `SaveIndicator` (the check variant): a pulsing dot and "Saving…" while a change waits or is written, a check and "Saved" (or "Saved on this device" while offline) once it is. There is no Save button; the panel saves as it is edited. "Could not save" offers Try again. While Delete asks whether to tell the guests, the footer holds that question instead.
 *
 * Used by: the event panel.
 */
import type { ReactNode } from 'react';
import { LineIcon } from '@frameer/icons/LineIcon';
import { SaveIndicator } from '@frameer/components/ui/SaveIndicator';
import type { SaveStatus } from './useEventDraft';

interface Props {
  status: SaveStatus;
  /** The browser is offline: a write is kept on this device and sent later. */
  offline: boolean;
  /** Why nothing is written, in words. */
  problem: string | null;
  /** Writes the waiting change at once (Try again after a failure). */
  onSave: () => void;
  /** Delete's words ("Delete event", "Delete this event" for one of a series) and what it does. */
  deleteLabel: string;
  onDelete: () => void;
  /** Copies the event; left out for one that cannot be copied (the care plan's). */
  onDuplicate?: () => void;
  /** Shown in place of the footer's row while Delete asks a question (tell the guests?). */
  asking?: ReactNode;
}

const FOCUS = 'outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]';

export function SaveFooter({ status, offline, problem, onSave, deleteLabel, onDelete, onDuplicate, asking }: Props) {
  return (
    <div className="sticky bottom-0 z-10 mt-auto flex flex-shrink-0 items-center gap-2 border-t border-[var(--line)] bg-[var(--paper)] px-4 py-3.5" data-testid="panel-footer">
      {asking ?? (
        <>
          {/* Icon buttons: their words sit in the tooltip and the label, so the footer never wraps at the panel's width. */}
          <button type="button" onClick={onDelete} aria-label={deleteLabel} title={deleteLabel} className={`flex h-11 w-11 flex-shrink-0 items-center justify-center rounded-full text-[var(--coral-ink)] hover:bg-[var(--hover)] ${FOCUS}`}>
            <LineIcon name="trash" size={18} inherit />
          </button>
          {onDuplicate ? (
            <button type="button" onClick={onDuplicate} aria-label="Duplicate" title="Duplicate" className={`flex h-11 w-11 flex-shrink-0 items-center justify-center rounded-full text-[var(--ink)] hover:bg-[var(--hover)] ${FOCUS}`}>
              <LineIcon name="copy" size={18} inherit />
            </button>
          ) : null}
          <span className="flex-1" />
          <SaveIndicator status={status} idle="saved" variant="check" labels={{ saving: 'Saving…', saved: offline ? 'Saved on this device' : 'Saved' }} problem={problem} />
          {status === 'failed' ? (
            <button type="button" onClick={onSave} className={`h-9 rounded-full px-3 text-[13px] font-medium text-[var(--ink)] hover:bg-[var(--hover)] ${FOCUS}`}>
              Try again
            </button>
          ) : null}
        </>
      )}
    </div>
  );
}
