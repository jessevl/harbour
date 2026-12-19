/**
 * @file StatusLine.tsx
 * @description The status line at the foot of the calendar: "23 events · 6 of 7 dinners planned", counted on the device for the window and the People toggles (status.ts), and, when a drop-off or pick-up has nobody, "1 pick-up without a person" as a button that goes to it. Frameer's `StageStatus` draws it (a polite live region, so a change is heard); this file holds only the words.
 * Used by: the calendar page and the phone's Calendar tab.
 */
import { StageStatus, StageStatusButton } from '@frameer/shell/parts';
import type { WindowStatus } from '@/api/davTypes';
import { statusParts } from './status';

interface Props {
  status: WindowStatus;
  /** The open drop-offs and pick-ups in words, and what a press does (open the first). */
  open?: { text: string; onGo: () => void } | null;
  className?: string;
}

export function StatusLine({ status, open, className }: Props) {
  const parts = statusParts(status);
  return (
    <StageStatus
      testId="status-line"
      className={className}
      parts={[
        ...parts,
        open ? (
          <StageStatusButton key="open" onClick={open.onGo} data-testid="status-open-handoffs" className="max-md:inline-flex max-md:min-h-11 max-md:items-center">
            {open.text}
          </StageStatusButton>
        ) : null,
      ]}
    />
  );
}
