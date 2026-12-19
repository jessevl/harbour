/**
 * @file SectionEmpty.tsx
 * @description What a section or a settings page shows when it has nothing for this person: Frameer's EmptyState with Harbour's clay picture of the section and one honest line.
 *
 * The clay picture replaces Frameer's own through its EmptyPictures slot; it loads lazily (src/pictures), so the entry chunk stays small.
 * Used by: the Mail layout and the settings route.
 */
import type { ReactNode } from 'react';
import { EmptyPictures, EmptyState } from '@frameer/components';
import { SectionPicture, type PictureSection } from '@/pictures';

export function SectionEmpty({ section, title, children, action, testId }: { section: PictureSection; title: string; children: ReactNode; action?: ReactNode; testId?: string }) {
  return (
    <div className="flex min-h-full flex-col items-center justify-center px-6 py-10" data-testid={testId ?? `empty-${section}`}>
      <EmptyPictures picture={(_kind, size) => <SectionPicture section={section} size={size === 'compact' ? 64 : size === 'panel' ? 92 : 120} />}>
        <EmptyState kind="folder" title={title} action={action}>
          {children}
        </EmptyState>
      </EmptyPictures>
    </div>
  );
}
