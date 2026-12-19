/**
 * @file QuietEmpty.tsx
 * @description The empty state of a page or a list that sits inside a screen (Drafts, Scheduled, a search with no hits, a contact list, a settings list): Frameer's `EmptyState` with the clay picture of the section, one title and one sentence, in `full` size for a page and `compact` for a column or card. `SectionEmpty` is the same for a whole stage that has nothing at all.
 * Used by: the mail pages, the contact list, the duplicates page and the settings lists.
 */
import type { ReactNode } from 'react';
import { EmptyPictures, EmptyState } from '@frameer/components';
import { SectionPicture, type PictureSection } from '@/pictures';

interface QuietEmptyProps {
  section: PictureSection;
  title?: string;
  children: ReactNode;
  action?: ReactNode;
  size?: 'full' | 'compact';
  testId?: string;
}

export function QuietEmpty({ section, title, children, action, size = 'compact', testId }: QuietEmptyProps) {
  return (
    <EmptyPictures picture={(_kind, px) => <SectionPicture section={section} size={px === 'compact' ? 64 : px === 'panel' ? 92 : 120} />}>
      <EmptyState kind="folder" size={size} title={title} action={action} testId={testId}>
        {children}
      </EmptyState>
    </EmptyPictures>
  );
}
