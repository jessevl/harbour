/**
 * @file settings.$section.tsx
 * @description The `/settings/$section` route: one page of Settings on the stage.
 */
import { createFileRoute } from '@tanstack/react-router';
import { SettingsSectionView } from '@/shell/SettingsRoute';

export const Route = createFileRoute('/settings/$section')({
  loader: () => {
    void import('@/sync/warm').then((m) => m.warmSettings());
  },
  component: function SettingsSection() {
    const { section } = Route.useParams();
    return <SettingsSectionView section={section} />;
  },
});
