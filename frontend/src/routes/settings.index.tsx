/**
 * @file settings.index.tsx
 * @description The `/settings` route: the first page on a wide screen, the list of pages on a phone.
 */
import { createFileRoute } from '@tanstack/react-router';
import { SettingsHomeView } from '@/shell/SettingsRoute';

export const Route = createFileRoute('/settings/')({
  component: SettingsHomeView,
  loader: () => {
    void import('@/sync/warm').then((m) => m.warmSettings());
  },
});
