/**
 * @file CareFormFrame.tsx
 * @description The two hosts of Care's forms (Add care, Swap, sick, Ask, Away days, a place, and Meals' move): the side panel on desktop (wide, the heading in the docked bar with a Back arrow, the form in the panel's one scroll) and a dialog, a bottom sheet on a phone. `host="panel"` is for the calendar, which owns the panel; Settings › Care plan uses the dialog, since Settings has no panel. A phone always gets the sheet. The caller keeps the panel's other content unmounted while a form shows, since two `PanelContent`s would fight over the heading.
 * Used by: the care forms and MoveMealForm.
 */
import type { ReactNode } from 'react';
import { AdaptiveDialog } from '@frameer/components';
import { useIsMobile } from '@frameer/shell/useShellMode';
import { PanelContent } from '@frameer/shell/parts';

export type FormHost = 'panel' | 'dialog';

interface Props {
  title: string;
  /** The dialog's width on desktop; the panel has its own. */
  size?: 'sm' | 'lg' | '4xl';
  host?: FormHost;
  /** Leaves the form: the Back arrow of the panel, and the dialog's close. */
  onClose: () => void;
  children: ReactNode;
}

export function CareFormFrame({ title, size = 'sm', host = 'dialog', onClose, children }: Props) {
  const isMobile = useIsMobile();
  if (host === 'panel' && !isMobile) {
    return (
      <PanelContent title={title} onBack={onClose} wide>
        <div className="px-5 py-4">{children}</div>
      </PanelContent>
    );
  }
  return (
    <AdaptiveDialog onClose={onClose} title={title} size={size}>
      {children}
    </AdaptiveDialog>
  );
}
